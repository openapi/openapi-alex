package cmd

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/openapi/openapi-alex/openapi"
)

// subcommands and flags offered by shell completion. Keep in step with Run
// and usageText; TestCompletion checks every subcommand is present.
var (
	completionCommands = []string{"login", "logout", "status", "models", "usage", "env", "completion"}
	completionFlags    = []string{
		"--model", "--max-credit", "--continue", "--cwd", "--sandbox",
		"--email", "--budget", "--ttl", "--days", "--json",
		"--help", "--version",
	}
)

func runCompletion(env openapi.Env, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: alex completion bash|zsh|fish")
	}
	return writeCompletion(os.Stdout, args[0])
}

// writeCompletion prints a completion script for bash, zsh or fish.
// Subcommands and flags come from the lists above; model ids come from
// openapi.Models, never a second list.
func writeCompletion(w io.Writer, shell string) error {
	commands := strings.Join(completionCommands, " ")
	flags := strings.Join(completionFlags, " ")
	models := strings.Join(openapi.Models, " ")
	switch shell {
	case "bash":
		fmt.Fprintf(w, `# bash completion for alex
_alex() {
    local cur prev
    cur="${COMP_WORDS[COMP_CWORD]}"
    prev="${COMP_WORDS[COMP_CWORD-1]}"
    if [[ "$prev" == "--model" ]]; then
        COMPREPLY=( $(compgen -W "%s" -- "$cur") )
        return
    fi
    if [[ "$COMP_CWORD" -eq 1 ]]; then
        COMPREPLY=( $(compgen -W "%s %s" -- "$cur") )
        return
    fi
    if [[ "${COMP_WORDS[1]}" == "completion" ]]; then
        COMPREPLY=( $(compgen -W "bash zsh fish" -- "$cur") )
        return
    fi
    COMPREPLY=( $(compgen -W "%s" -- "$cur") )
}
complete -F _alex alex
`, models, commands, flags, flags)
	case "zsh":
		fmt.Fprintf(w, `#compdef alex
_alex() {
    local -a commands flags models
    commands=(%s)
    flags=(%s)
    models=(%s)
    if [[ "${words[CURRENT-1]}" == "--model" ]]; then
        compadd -- $models
        return
    fi
    if (( CURRENT == 2 )); then
        compadd -- $commands $flags
        return
    fi
    if [[ "${words[2]}" == "completion" ]]; then
        compadd -- bash zsh fish
        return
    fi
    compadd -- $flags
}
_alex "$@"
`, commands, flags, models)
	case "fish":
		for _, c := range completionCommands {
			fmt.Fprintf(w, "complete -c alex -n __fish_use_subcommand -a %s\n", c)
		}
		fmt.Fprintln(w, "complete -c alex -n '__fish_seen_subcommand_from completion' -a 'bash zsh fish'")
		for _, f := range completionFlags {
			name := strings.TrimPrefix(f, "--")
			if f == "--model" {
				fmt.Fprintf(w, "complete -c alex -l %s -r -a '%s'\n", name, models)
			} else {
				fmt.Fprintf(w, "complete -c alex -l %s\n", name)
			}
		}
	default:
		return fmt.Errorf("unknown shell %q: use bash, zsh or fish", shell)
	}
	return nil
}
