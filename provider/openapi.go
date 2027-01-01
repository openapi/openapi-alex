package provider

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/openapi/openapi-alex/openapi"
)

// CallStatus is how a request ended.
type CallStatus string

const (
	CallOK          CallStatus = "ok"
	CallInterrupted CallStatus = "interrupted" // stopped by the user; charged all the same
	CallFailed      CallStatus = "failed"
)

// Call is the account of one request to Openapi, whatever its outcome. Every
// request that may cost money produces exactly one.
type Call struct {
	Model     string
	Status    CallStatus
	Usage     Usage // Usage.CostKnown is false when the charge is not known
	Truncated bool
	Reused    bool // only the new turns were sent, in an open session
	SentBytes int
	Seconds   float64
	Err       error
}

// Openapi is the provider for the Openapi AI Chat API.
//
// The server keeps a conversation as a session. While the conversation only
// grows, each call sends just the new turns to that session; when it changed
// otherwise, or the session expired, the whole conversation opens a new one.
type Openapi struct {
	client *openapi.ChatClient
	// OnCall receives the account of every request, from any goroutine. An
	// interrupted request reports when Openapi has finished it.
	OnCall func(Call)
	// RetryWait is the pause before each retry of a model that is
	// temporarily unavailable (478, never charged).
	RetryWait []time.Duration

	mu      sync.Mutex
	model   string
	cap     float64
	session string         // server session, "" for none
	held    int            // messages the session was given
	digest  [32]byte       // of those messages and the tools
	late    sync.WaitGroup // every running request
	lateN   atomic.Int32   // of which interrupted
}

func NewOpenapi(env openapi.Env, token, model string, maxCredit float64) *Openapi {
	return &Openapi{
		client:    &openapi.ChatClient{Env: env, Token: token},
		model:     model,
		cap:       maxCredit,
		RetryWait: []time.Duration{2 * time.Second, 6 * time.Second},
	}
}

func (p *Openapi) Name() string { return "Openapi" }

func (p *Openapi) ModelName() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.model
}

func (p *Openapi) SetModel(m string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.model = m
}

// Cap is the most one request may cost, in EUR.
func (p *Openapi) Cap() float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cap
}

func (p *Openapi) SetCap(eur float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.cap = eur
}

func (p *Openapi) ListModels(context.Context) ([]ModelInfo, error) {
	var out []ModelInfo
	for _, m := range openapi.Models {
		out = append(out, ModelInfo{ID: m})
	}
	return out, nil
}

func digest(messages []Message, defs []ToolDefinition) [32]byte {
	return sha256.Sum256([]byte(jsonText(messages) + "\x00" + jsonText(defs)))
}

// Late tells how many requests are still running after being interrupted.
func (p *Openapi) Late() int { return int(p.lateN.Load()) }

// EndSession deletes the server's copy of the conversation, best effort.
func (p *Openapi) EndSession(ctx context.Context) {
	p.mu.Lock()
	s := p.session
	p.session = ""
	p.mu.Unlock()
	if s != "" {
		_ = p.client.DeleteSession(ctx, s)
	}
}

// forgetSession makes the next call open a new session. The old one is
// deleted in the background, unless a request is still running in it: that
// request deletes it when it ends.
func (p *Openapi) forgetSession(running bool) {
	p.mu.Lock()
	s := p.session
	p.session = ""
	p.mu.Unlock()
	if s == "" || running {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = p.client.DeleteSession(ctx, s)
	}()
}

// WaitLate waits up to d for the accounts of interrupted requests; false
// means that some are still missing.
func (p *Openapi) WaitLate(d time.Duration) bool {
	done := make(chan struct{})
	go func() { p.late.Wait(); close(done) }()
	select {
	case <-done:
		return true
	case <-time.After(d):
		return false
	}
}

func (p *Openapi) Chat(ctx context.Context, messages []Message, defs []ToolDefinition, h StreamHandler) (Response, error) {
	p.mu.Lock()
	model, maxCredit, session, held := p.model, p.cap, p.session, p.held
	reuse := session != "" && len(messages) > held+1 && messages[held].Role == "assistant" &&
		digest(messages[:held], defs) == p.digest
	p.mu.Unlock()
	if !reuse {
		p.forgetSession(false)
		session = ""
	}

	req := openapi.ChatRequest{Model: model, MaxCredit: maxCredit}
	if reuse {
		req.Message = nextMessage(messages, held+1, defs)
	} else {
		req.Message = fullMessage(messages, defs)
	}

	for try := 0; ; try++ {
		resp, sess, err := p.request(ctx, session, req, h)
		var oe *openapi.Error
		if err != nil && ctx.Err() == nil && errors.As(err, &oe) {
			switch {
			// The session expired or is busy: nothing was charged, open a new
			// one with the whole conversation.
			case session != "" && (oe.Code == 455 || oe.Code == 456 || oe.Status == http.StatusNotFound):
				p.mu.Lock()
				p.session = ""
				p.mu.Unlock()
				session = ""
				req.Message = fullMessage(messages, defs)
				continue
			case oe.Code == 478 && try < len(p.RetryWait):
				select {
				case <-time.After(p.RetryWait[try]):
					continue
				case <-ctx.Done():
				}
			}
		}
		if err != nil {
			// The server may hold an answer the conversation does not have.
			p.forgetSession(ctx.Err() != nil)
			return resp, err
		}
		p.mu.Lock()
		p.session, p.held, p.digest = sess, len(messages), digest(messages, defs)
		p.mu.Unlock()
		return resp, err
	}
}

// request makes one request and accounts for it. When ctx is cancelled it
// returns at once, but the request goes on in the background: Openapi
// finishes and charges an answer even when the client hangs up, and only its
// end tells the cost.
func (p *Openapi) request(ctx context.Context, session string, req openapi.ChatRequest, h StreamHandler) (Response, string, error) {
	if err := ctx.Err(); err != nil {
		return Response{}, "", err
	}
	started := time.Now()
	var (
		mu       sync.Mutex // guards the fields below, and h after a cancel
		gone     bool       // the caller left before the end
		over     bool       // the request ended before the caller left
		first    float64
		finished = make(chan struct{})
		done     *openapi.ChatResponse
		err      error
	)
	filter := &textFilter{emit: h.OnContent}
	p.late.Add(1)
	go func() {
		defer p.late.Done()
		reqCtx, cancel := context.WithTimeout(context.Background(), openapi.RequestTimeout)
		defer cancel()
		d, e := p.client.Chat(reqCtx, session, req, func(piece string) {
			mu.Lock()
			defer mu.Unlock()
			if first == 0 {
				first = time.Since(started).Seconds()
			}
			if !gone {
				filter.write(piece)
			}
		})
		mu.Lock()
		done, err, over = d, e, true
		interrupted := gone
		if e == nil && !gone {
			if filter.raw == "" { // the server did not stream
				filter.write(d.Answer)
			}
			filter.flush() // what was held back turned out to be text
		}
		mu.Unlock()

		call := Call{Model: req.Model, Status: CallOK, Reused: session != "", SentBytes: len(req.Message), Seconds: time.Since(started).Seconds(), Err: e}
		if e != nil {
			call.Status = CallFailed
			var oe *openapi.Error
			call.Usage.CostKnown = errors.As(e, &oe) && oe.Charge == openapi.ChargeNone
		} else {
			call.Usage, call.Truncated = usageOf(d, first), d.Truncated
			if d.Model != "" {
				call.Model = d.Model
			}
		}
		if interrupted {
			if e == nil {
				call.Status = CallInterrupted
			}
			if d != nil && d.Session != "" {
				dctx, dcancel := context.WithTimeout(context.Background(), 10*time.Second)
				_ = p.client.DeleteSession(dctx, d.Session)
				dcancel()
			}
		}
		if p.OnCall != nil {
			p.OnCall(call)
		}
		if interrupted {
			p.lateN.Add(-1)
		}
		close(finished) // after the account: a finished answer is already priced
	}()

	select {
	case <-finished:
	case <-ctx.Done():
		mu.Lock()
		if !over {
			gone = true
			p.lateN.Add(1)
		}
		mu.Unlock()
		if gone { // only this goroutine writes it
			return Response{}, "", ctx.Err()
		}
		<-finished
	}
	if err != nil {
		return Response{}, "", err
	}
	answer := done.Answer
	if len(answer) < len(filter.raw) {
		answer = filter.raw
	}
	text, calls, bad := parseAnswer(answer)
	return Response{Content: text, ToolCalls: calls, BadCalls: bad, Truncated: done.Truncated, Usage: usageOf(done, first)}, done.Session, nil
}

func usageOf(d *openapi.ChatResponse, first float64) Usage {
	u := Usage{PromptTokens: d.Usage.InputTokens, CompletionTokens: d.Usage.OutputTokens, CachedTokens: d.Usage.CachedInputTokens, FirstToken: first}
	if d.Cost != nil {
		u.Cost, u.CostKnown = d.Cost.Total, true
	}
	return u
}
