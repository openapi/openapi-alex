package provider

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strings"
)

// The Chat API takes one text message and returns one text answer: it has no
// field for tools. They travel in the text, with the protocol of openapi-mod:
// the message carries the tool list, and <tool_call> blocks in the answer are
// turned back into calls.

const (
	callOpen   = "<tool_call>"
	callClose  = "</tool_call>"
	resultOpen = "<tool_result"
)

// stopMarkers end the visible text of an answer: a tool call, or a tool
// result the model starts to invent.
var stopMarkers = []string{callOpen, resultOpen}

const protocol = `# Tool use

This conversation runs through a text-only API, so native tool calls are not available. To use a tool, write a tool call block in your reply, exactly in this form:

<tool_call>
{"name": "TOOL_NAME", "input": {"param": "value"}}
</tool_call>

Rules:
- Put <tool_call> at the start of its own line. The block holds one valid JSON object with "name" and "input"; "input" must match the tool's input_schema. Escape JSON strings properly: newlines as \n, quotes as \", backslashes as \\.
- You may write a short sentence before your tool calls. To run independent tools together, write several <tool_call> blocks one after another: every reply is a paid request, so ask at once for what you already know you need.
- After your last </tool_call>, stop writing at once. Never guess or invent a result: it is sent back to you in the next message, inside <tool_result> blocks.
- Never write these tags for any other purpose, not even to quote or explain them.
- When you need no tool, answer in plain text.`

// jsonText is v as JSON, without escaping <, > and &. Map keys are sorted,
// so the same tools always give the same text (and a cacheable prefix).
func jsonText(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if enc.Encode(v) != nil {
		return "null"
	}
	return strings.TrimRight(b.String(), "\n")
}

func toolsText(defs []ToolDefinition) string {
	if len(defs) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("<tools>\n" + protocol + "\n\n## Available tools (one JSON object per line)\n\n")
	for _, d := range defs {
		b.WriteString(jsonText(struct {
			Name        string         `json:"name"`
			Description string         `json:"description"`
			InputSchema map[string]any `json:"input_schema"`
		}{d.Name, d.Description, d.Parameters}) + "\n")
	}
	b.WriteString("</tools>")
	return b.String()
}

// renderTurns writes messages as tagged text. all is the whole conversation,
// to name the tool each result belongs to.
func renderTurns(all, turns []Message) string {
	names := map[string]string{}
	for _, m := range all {
		for _, tc := range m.ToolCalls {
			names[tc.ID] = tc.Name
		}
	}
	var parts []string
	for _, m := range turns {
		switch m.Role {
		case "system": // in the prefix
		case "tool":
			name := names[m.ToolCallID]
			if name == "" {
				name = "unknown"
			}
			parts = append(parts, "<tool_result name=\""+name+"\">\n"+m.Content+"\n</tool_result>")
		case "assistant":
			body := []string{}
			if m.Content != "" {
				body = append(body, m.Content)
			}
			for _, tc := range m.ToolCalls {
				input := json.RawMessage(tc.Arguments)
				if !json.Valid(input) {
					input = json.RawMessage(jsonText(tc.Arguments))
				}
				body = append(body, callOpen+"\n"+jsonText(struct {
					Name  string          `json:"name"`
					Input json.RawMessage `json:"input"`
				}{tc.Name, input})+"\n"+callClose)
			}
			parts = append(parts, "<assistant>\n"+strings.Join(body, "\n\n")+"\n</assistant>")
		default:
			parts = append(parts, "<user>\n"+m.Content+"\n</user>")
		}
	}
	return strings.Join(parts, "\n\n")
}

func closing(hasTools bool) string {
	s := "Write the next assistant reply now: only its content, without the <assistant> tag."
	if hasTools {
		s += " Use the tool protocol when you need a tool."
	}
	return s
}

// fullMessage opens a server session: system prompt, tools and conversation,
// the stable part first, so that the provider's cache can serve it.
func fullMessage(messages []Message, defs []ToolDefinition) string {
	var parts []string
	for _, m := range messages {
		if m.Role == "system" {
			parts = append(parts, "<system>\n"+m.Content+"\n</system>")
		}
	}
	if t := toolsText(defs); t != "" {
		parts = append(parts, t)
	}
	parts = append(parts, "<conversation>\n"+renderTurns(messages, messages)+"\n</conversation>", closing(len(defs) > 0))
	return strings.Join(parts, "\n\n")
}

// nextMessage continues a session that already holds messages[:from].
func nextMessage(messages []Message, from int, defs []ToolDefinition) string {
	return renderTurns(messages, messages[from:]) + "\n\n" + closing(len(defs) > 0)
}

// ---- reading the answer ----------------------------------------------------

var (
	callBody  = regexp.MustCompile(`^\s*(` + "```" + `(json)?\s*)?\{`)
	resultTag = regexp.MustCompile(`^ name="`)
)

// isRealMarker: a marker counts when it starts a line, or when what follows
// is the call itself. A tag quoted in a sentence is plain text.
func isRealMarker(text string, i int, marker string) bool {
	lineStart := strings.LastIndexByte(text[:i], '\n') + 1
	if strings.Trim(text[lineStart:i], " \t") == "" {
		return true
	}
	after := text[i+len(marker):]
	if marker == callOpen {
		return callBody.MatchString(after)
	}
	return resultTag.MatchString(after)
}

// findMarker is the position of the first real occurrence of marker, or -1.
func findMarker(text, marker string) int {
	for from := 0; ; {
		i := strings.Index(text[from:], marker)
		if i < 0 {
			return -1
		}
		i += from
		if isRealMarker(text, i, marker) {
			return i
		}
		from = i + 1
	}
}

func firstMarker(text string) int {
	best := -1
	for _, m := range stopMarkers {
		if i := findMarker(text, m); i >= 0 && (best < 0 || i < best) {
			best = i
		}
	}
	return best
}

// heldBack is how many bytes at the end of a streamed text must wait for the
// next piece: they may be the start of a marker.
func heldBack(text string) int {
	hold := 0
	trimmed := strings.TrimRight(text, " \t\r\n")
	for _, m := range stopMarkers {
		if strings.HasSuffix(trimmed, m) {
			hold = max(hold, len(text)-len(trimmed)+len(m))
		}
		for n := min(len(m)-1, len(text)); n > 0; n-- {
			if strings.HasSuffix(text, m[:n]) {
				hold = max(hold, n)
				break
			}
		}
		// A whole marker whose following bytes have not decided whether it
		// is real yet (<tool_result name= with the quote still to come, or
		// <tool_call> before its {) must wait too, or the streamed text
		// leaks a marker the whole-answer parse would have cut.
		if i := strings.LastIndex(text, m); i >= 0 && !isRealMarker(text, i, m) {
			after := text[i+len(m):]
			if undecidableAfter(m, after) {
				hold = max(hold, len(text)-i)
			}
		}
	}
	return hold
}

// undecidableAfter: after could still grow into what makes the marker real.
func undecidableAfter(marker, after string) bool {
	if marker == resultOpen {
		return strings.HasPrefix(` name="`, after)
	}
	// callOpen: whitespace, an optional ```json fence, then the { itself.
	trimmed := strings.TrimLeft(after, " \t\r\n")
	for _, prefix := range []string{"", "`", "``", "```", "```j", "```js", "```jso", "```json"} {
		if trimmed == prefix {
			return true
		}
	}
	if strings.HasPrefix(trimmed, "```") {
		rest := strings.TrimPrefix(trimmed, "```")
		rest = strings.TrimPrefix(rest, "json")
		return strings.Trim(rest, " \t\r\n") == ""
	}
	return false
}

// textFilter passes the visible text of a streamed answer on, and stops at
// the first tool call.
type textFilter struct {
	raw     string
	emitted int
	stopped bool
	emit    func(string)
}

func (f *textFilter) write(piece string) {
	f.raw += piece
	if f.stopped {
		return
	}
	end := firstMarker(f.raw)
	if end >= 0 {
		f.stopped = true
	} else {
		end = len(f.raw) - heldBack(f.raw)
	}
	// Trailing whitespace may precede a call: it waits too.
	f.upTo(len(strings.TrimRight(f.raw[:end], " \t\r\n")))
}

// flush emits what was held back at the end of the stream: it turned out
// to be text, not the start of a marker. A stopped filter stays stopped.
func (f *textFilter) flush() {
	if !f.stopped {
		f.upTo(len(strings.TrimRight(f.raw, " \t\r\n")))
	}
}

func (f *textFilter) upTo(end int) {
	if end > f.emitted && f.emit != nil {
		f.emit(f.raw[f.emitted:end])
		f.emitted = end
	}
}

// parseAnswer splits a whole answer into its visible text and its calls. bad
// counts the calls that could not be read.
func parseAnswer(answer string) (text string, calls []ToolCall, bad int) {
	cut := firstMarker(answer)
	if cut < 0 {
		return strings.TrimSpace(answer), nil, 0
	}
	text = strings.TrimSpace(answer[:cut])
	rest := answer[cut:]
	for {
		open := findMarker(rest, callOpen)
		// Everything after an invented result is invented too.
		if fake := findMarker(rest, resultOpen); fake >= 0 && (open < 0 || fake < open) {
			return text, calls, bad
		}
		if open < 0 {
			return text, calls, bad
		}
		rest = rest[open+len(callOpen):]
		call, used := parseCall(rest)
		if call == nil {
			bad++
		} else {
			calls = append(calls, *call)
		}
		rest = rest[used:]
	}
}

// parseCall reads the call at the start of s, and how much of s it takes. The
// JSON object is decoded first, so that a closing tag inside a string (a file
// being written) does not cut it.
func parseCall(s string) (*ToolCall, int) {
	start := strings.IndexByte(s, '{')
	end := strings.Index(s, callClose)
	if start >= 0 && (end < 0 || start < end) {
		dec := json.NewDecoder(strings.NewReader(s[start:]))
		var raw json.RawMessage
		if dec.Decode(&raw) == nil {
			used := start + int(dec.InputOffset())
			if i := strings.Index(s[used:], callClose); i >= 0 && strings.Trim(s[used:used+i], " \t\r\n`") == "" {
				used += i + len(callClose)
			}
			return callFrom(raw), used
		}
	}
	if end < 0 {
		return nil, len(s) // cut off in the middle
	}
	used := end + len(callClose)
	last := strings.LastIndexByte(s[:end], '}')
	if start < 0 || last < start {
		return nil, used
	}
	return callFrom([]byte(repairJSON(s[start : last+1]))), used
}

func callFrom(raw []byte) *ToolCall {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	var name string
	for _, k := range []string{"name", "tool", "tool_name"} {
		if json.Unmarshal(m[k], &name) == nil && name != "" {
			break
		}
	}
	if name == "" {
		return nil
	}
	args := "{}"
	for _, k := range []string{"input", "arguments", "parameters", "args"} {
		v, ok := m[k]
		if !ok {
			continue
		}
		var inner string
		if json.Unmarshal(v, &inner) == nil { // the object, written as a string
			v = json.RawMessage(inner)
		}
		var obj map[string]any
		if json.Unmarshal(v, &obj) == nil && obj != nil {
			args = string(v)
		}
		break
	}
	return &ToolCall{ID: newCallID(), Name: name, Arguments: args}
}

func newCallID() string {
	b := make([]byte, 9)
	_, _ = rand.Read(b)
	return "call_" + hex.EncodeToString(b)
}

// repairJSON escapes raw newlines and tabs inside strings, the most common
// slip of a model writing code into JSON.
func repairJSON(s string) string {
	var b strings.Builder
	inString, escaped := false, false
	for _, r := range s {
		if inString {
			switch {
			case escaped:
				escaped = false
			case r == '\\':
				escaped = true
			case r == '"':
				inString = false
			case r == '\n':
				b.WriteString(`\n`)
				continue
			case r == '\r':
				b.WriteString(`\r`)
				continue
			case r == '\t':
				b.WriteString(`\t`)
				continue
			}
		} else if r == '"' {
			inString = true
		}
		b.WriteRune(r)
	}
	return b.String()
}
