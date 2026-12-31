// Package cmd is Alex's command line and terminal interface.
package cmd

import (
	"bufio"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/openapi/openapi-alex/config"
	"github.com/openapi/openapi-alex/ledger"
	"github.com/openapi/openapi-alex/openapi"
	"golang.org/x/term"
)

// version is set by the release build (-ldflags "-X …/cmd.version=1.2.3").
var version = "0.1.0-dev"

// stage is shown with the version everywhere.
const stage = "beta"

const author = "models, tokens and costs by openapi.com"

type runOptions struct {
	env    openapi.Env
	model  string
	cap    float64
	resume bool
	cwd    string
	prompt string
}

const usageText = `Alex (beta): the coding agent of Openapi, on the models of the Openapi AI API

Usage:
  alex [flags] [prompt]        the terminal interface, optionally with a first prompt
  alex login [flags]           connect your Openapi account
      --email <email>          default: OPENAPI_USERNAME
      --budget <EUR>           the most the token can ever spend
      --ttl <days>             lifetime of the token (default 30)
  alex logout                  forget the token (and revoke it, with a key in the environment)
  alex status                  account, wallet, included calls, token
  alex models                  the models, with their prices
  alex usage [--days N] [--json|--csv]
                               what Alex was charged on this machine (default 30 days)
  alex env                     the environment card given to the model

Flags:
  --model <id>        model for this session (default: the last one chosen)
  --max-credit <EUR>  the most one request may cost, for this session (default 2)
  --continue          go on with this directory's last conversation
  --cwd <dir>         working directory
  --sandbox           use Openapi's sandbox: sample answers, nothing is charged
  -h, --help          show this help
  -v, --version       print the version

Environment:
  OPENAPI_TOKEN, OPENAPI_SANDBOX_TOKEN    a token to use without signing in
  OPENAPI_USERNAME, OPENAPI_KEY           email and API key: login without questions,
  (OPENAPI_SANDBOX_KEY for the sandbox)   live wallet and included calls

Inside Alex: /help
`

// Run is Alex's entry point.
func Run() error {
	args := os.Args[1:]
	if len(args) > 0 {
		run := map[string]func(openapi.Env, []string) error{
			"login": runLogin, "logout": runLogout, "status": runStatus, "models": runModels, "usage": runUsage, "env": runEnv,
		}[args[0]]
		if run != nil {
			env, rest := openapi.Production, []string(nil)
			for _, a := range args[1:] {
				switch a {
				case "--sandbox":
					env = openapi.Sandbox
				case "-h", "--help":
					fmt.Print(usageText)
					return nil
				default:
					rest = append(rest, a)
				}
			}
			return run(env, rest)
		}
	}

	opts := runOptions{env: openapi.Production}
	var words []string
	for i := 0; i < len(args); i++ {
		value := func() (string, error) {
			i++
			if i >= len(args) {
				return "", fmt.Errorf("%s needs a value", args[i-1])
			}
			return args[i], nil
		}
		var err error
		switch a := args[i]; a {
		case "--sandbox":
			opts.env = openapi.Sandbox
		case "--continue":
			opts.resume = true
		case "--model":
			if opts.model, err = value(); err == nil && !openapi.KnownModel(opts.model) {
				err = fmt.Errorf("Openapi has no model %q: see alex models", opts.model)
			}
		case "--max-credit":
			var v string
			if v, err = value(); err == nil {
				opts.cap, err = parseEuro(v)
			}
		case "--cwd":
			opts.cwd, err = value()
		case "-h", "--help":
			fmt.Print(usageText)
			return nil
		case "-v", "--version":
			fmt.Println("alex " + version + " " + stage)
			return nil
		default:
			if strings.HasPrefix(a, "-") {
				return fmt.Errorf("unknown flag: %s (alex --help)", a)
			}
			words = append(words, a)
		}
		if err != nil {
			return err
		}
	}
	opts.prompt = strings.Join(words, " ")
	if opts.cwd != "" {
		if err := os.Chdir(opts.cwd); err != nil {
			return fmt.Errorf("--cwd: %w", err)
		}
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return fmt.Errorf("alex needs a terminal")
	}
	return runTUI(opts)
}

func envOAuth(env openapi.Env, creds *config.Credentials) *openapi.OAuthClient {
	a := &account{env: env}
	a.set(creds, nil)
	return a.oauth
}

func runLogin(env openapi.Env, args []string) error {
	r := loginRequest{env: env, ttl: defaultTTL}
	envEmail, envKey := config.KeyFromEnv(env)
	r.email = envEmail
	for i := 0; i < len(args); i++ {
		if i+1 >= len(args) {
			return fmt.Errorf("unknown or incomplete option: %s", args[i])
		}
		var err error
		switch args[i] {
		case "--email":
			r.email = args[i+1]
		case "--budget":
			r.budget, err = parseEuro(args[i+1])
		case "--ttl":
			var days int
			if days, err = strconv.Atoi(args[i+1]); err != nil || days < 1 || days > 365 {
				err = fmt.Errorf("--ttl takes a number of days from 1 to 365")
			}
			r.ttl = time.Duration(days) * 24 * time.Hour
		default:
			err = fmt.Errorf("unknown option: %s", args[i])
		}
		if err != nil {
			return err
		}
		i++
	}
	fd := int(os.Stdin.Fd())
	if r.email == "" {
		if !term.IsTerminal(fd) {
			return fmt.Errorf("set OPENAPI_USERNAME or pass --email")
		}
		fmt.Print("Openapi email: ")
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil {
			return err
		}
		r.email = strings.TrimSpace(line)
	}
	if strings.EqualFold(r.email, envEmail) {
		r.key = envKey
	}
	if r.key == "" {
		if !term.IsTerminal(fd) {
			return fmt.Errorf("no API key in the environment for %s", r.email)
		}
		fmt.Printf("API key of %s (not shown; used to create a token, not saved): ", r.email)
		key, err := term.ReadPassword(fd)
		fmt.Println()
		if err != nil {
			return err
		}
		r.key = strings.TrimSpace(string(key))
	}
	if r.email == "" || r.key == "" {
		return fmt.Errorf("email and API key are needed: find them on console.openapi.com")
	}
	creds, _, err := signIn(context.Background(), r)
	if err != nil {
		return err
	}
	fmt.Printf("Signed in as %s (%s), token %s.\n", creds.Email, env, expiryText(creds))
	return printAccount(env, creds)
}

func printAccount(env openapi.Env, creds *config.Credentials) error {
	a := newAccount(env, creds, ledger.Open(config.LedgerPath()))
	if err := a.refresh(context.Background()); err != nil && err != errNoKey {
		fmt.Printf("Could not read the account: %v\n", err)
	}
	a.report(os.Stdout)
	return nil
}

func noArgs(args []string) error {
	if len(args) > 0 {
		return fmt.Errorf("unexpected argument: %s", args[0])
	}
	return nil
}

func runLogout(env openapi.Env, args []string) error {
	if err := noArgs(args); err != nil {
		return err
	}
	var oauth *openapi.OAuthClient
	if c := config.LoadCredentials(env); c != nil {
		oauth = envOAuth(env, c)
	}
	msg, err := signOut(context.Background(), env, oauth)
	if err == nil {
		fmt.Println(msg)
	}
	return err
}

func runStatus(env openapi.Env, args []string) error {
	if err := noArgs(args); err != nil {
		return err
	}
	c := config.LoadCredentials(env)
	if c == nil {
		return fmt.Errorf("not signed in to %s: alex login", env)
	}
	who := c.Email
	if c.Source != "" {
		who = "from " + c.Source
	}
	fmt.Printf("Openapi %s · %s · token %s, %s\n", env, who, maskToken(c.Token), expiryText(c))
	return printAccount(env, c)
}

func runModels(env openapi.Env, args []string) error {
	if err := noArgs(args); err != nil {
		return err
	}
	var prices map[string]openapi.Price
	c := config.LoadCredentials(env)
	if c == nil {
		c = &config.Credentials{}
	}
	if oauth := envOAuth(env, c); oauth != nil {
		var err error
		if prices, _, err = oauth.ChatPrices(context.Background()); err != nil {
			fmt.Fprintf(os.Stderr, "Could not read the prices: %v\n", err)
		}
	}
	if len(prices) == 0 && c.Account != nil {
		prices = c.Account.Prices
	}
	cfg := config.Load()
	writeModels(os.Stdout, firstNonEmpty(cfg.Model, openapi.DefaultModel), prices)
	return nil
}

func writeModels(w io.Writer, current string, prices map[string]openapi.Price) {
	if len(prices) > 0 {
		fmt.Fprintln(w, "Models, with the price of 1M tokens on your account:")
	} else {
		fmt.Fprintln(w, "Models (sign in with /login or alex login to see your prices):")
	}
	for _, m := range openapi.Models {
		mark := " "
		if m == current {
			mark = "*"
		}
		fmt.Fprintln(w, strings.TrimRight(fmt.Sprintf("%s %-22s %s", mark, m, priceText(prices[m])), " "))
	}
}

// runUsage reports the ledger.
func runUsage(env openapi.Env, args []string) error {
	days, asJSON, asCSV := 30, false, false
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--json":
			asJSON = true
		case args[i] == "--csv":
			asCSV = true
		case args[i] == "--days" && i+1 < len(args):
			i++
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 1 {
				return fmt.Errorf("--days takes a number of days")
			}
			days = n
		default:
			return fmt.Errorf("unknown or incomplete option: %s", args[i])
		}
	}
	if asJSON && asCSV {
		return fmt.Errorf("--csv and --json cannot be used together: pick one")
	}
	led := ledger.Open(config.LedgerPath())
	entries, err := led.Read(string(env), ledger.Day(time.Now()).AddDate(0, 0, 1-days))
	if err != nil {
		return err
	}
	byDay := ledger.GroupBy(entries, func(e ledger.Entry) string { return e.Time.Local().Format("2006-01-02") })
	byModel := ledger.GroupBy(entries, func(e ledger.Entry) string { return e.Model })
	byProject := ledger.GroupBy(entries, func(e ledger.Entry) string { return e.Project })
	total := ledger.Sum(entries)
	if asCSV {
		return writeUsageCSV(os.Stdout, entries)
	}
	if asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(map[string]any{"env": env, "days": days, "currency": "EUR", "total": total, "by_day": byDay, "by_model": byModel, "by_project": byProject})
	}
	if len(entries) == 0 {
		fmt.Printf("No request in the last %s (%s).\n", plural(days, "day"), env)
		return nil
	}
	fmt.Printf("Charged by Openapi to Alex on this machine, last %s (%s):\n", plural(days, "day"), env)
	writeTotals(os.Stdout, "total", total)
	for _, s := range []struct {
		title string
		rows  []ledger.Group
	}{{"By model", byModel}, {"By project", byProject}, {"By day", byDay}} {
		fmt.Println("\n" + s.title + ":")
		for _, g := range s.rows {
			writeTotals(os.Stdout, prettyPath(g.Key), g.Totals)
		}
	}
	if total.Unknown > 0 {
		fmt.Printf("\n\"+\": Openapi did not report the charge of %s; see console.openapi.com.\n", plural(total.Unknown, "request"))
	}
	fmt.Printf("\nLedger: %s\n", prettyPath(led.Path()))
	return nil
}

func runEnv(_ openapi.Env, args []string) error {
	if err := noArgs(args); err != nil {
		return err
	}
	fmt.Println(probeEnvironment().Text())
	return nil
}

// writeUsageCSV is `alex usage --csv`: one row per request, for a
// spreadsheet. A cost Openapi did not report is an empty cell, never 0.
func writeUsageCSV(w io.Writer, entries []ledger.Entry) error {
	cw := csv.NewWriter(w)
	if err := cw.Write([]string{"date", "project", "model", "status", "input", "cached", "output", "cost_eur", "cost_known"}); err != nil {
		return err
	}
	for _, e := range entries {
		cost := ""
		if e.CostKnown {
			cost = strconv.FormatFloat(e.Cost, 'f', -1, 64)
		}
		row := []string{
			e.Time.Format(time.RFC3339), e.Project, e.Model, e.Status,
			strconv.Itoa(e.Input), strconv.Itoa(e.Cached), strconv.Itoa(e.Output),
			cost, strconv.FormatBool(e.CostKnown),
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}
