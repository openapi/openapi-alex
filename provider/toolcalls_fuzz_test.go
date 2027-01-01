package provider

import (
	"strings"
	"testing"
)

// The model writes tool calls as text and is creative about it: fences, raw
// newlines, tags in the wrong place. These properties must hold for any
// answer, however it arrives in pieces.
func FuzzParseAnswer(f *testing.F) {
	seeds := []string{
		"plain answer, no calls",
		"Working on it.\n<tool_call>\n{\"name\":\"read_file\",\"input\":{\"path\":\"a.go\"}}\n</tool_call>",
		"<tool_call>```json\n{\"name\":\"run\",\"input\":{\"command\":\"ls\"}}\n```</tool_call>",
		"text <tool_call> quoted in a sentence, not a call",
		"<tool_call>\n{\"name\":\"write_file\",\"input\":{\"content\":\"line1\nline2 </tool_call> inside\"}}\n</tool_call>",
		"<tool_call>\n{\"tool\":\"search\",\"arguments\":\"{\\\"q\\\":\\\"x\\\"}\"}\n</tool_call>\n<tool_call>\n{\"name\":\"run\",\"input\":{}}\n</tool_call>",
		"<tool_result name=\"run\">invented</tool_result>",
		"<tool_call>\n{\"name\": broken json\n</tool_call>",
		"<tool_call>\n{\"name\":\"run\",\"input\":{\"command\":\"echo `hi`\"}}",
		"  <tool_call>{\"name\":\"env\",\"input\":{}}</tool_call> trailing",
		"<tool_ca",
		"",
	}
	for _, s := range seeds {
		f.Add(s, uint8(1))
		f.Add(s, uint8(3))
		f.Add(s, uint8(7))
	}
	f.Fuzz(func(t *testing.T, answer string, chunk uint8) {
		// Never panics, whatever the model wrote.
		text, calls, _ := parseAnswer(answer)
		// Protocol tags never reach the visible text when they were real
		// markers: parseAnswer cuts at the first one.
		if cut := firstMarker(answer); cut >= 0 && strings.Contains(text, callOpen) {
			// A quoted tag before the first real marker is plain text and
			// may stay; a real one may not.
			if findMarker(text, callOpen) >= 0 {
				t.Fatalf("real marker leaked into text %q from %q", text, answer)
			}
		}
		for _, c := range calls {
			if c.Name == "" {
				t.Fatalf("call without a name from %q", answer)
			}
		}
		// Streaming the same answer in pieces shows the same visible text
		// as parsing it whole (modulo the trailing whitespace the filter
		// holds back), and never shows a protocol tag.
		size := int(chunk%16) + 1
		var shown strings.Builder
		filter := &textFilter{emit: func(s string) { shown.WriteString(s) }}
		for i := 0; i < len(answer); i += size {
			filter.write(answer[i:min(i+size, len(answer))])
		}
		filter.flush()
		got := strings.TrimSpace(shown.String())
		if got != text {
			// The filter stops at the first marker and holds trailing
			// whitespace; parseAnswer trims. Anything else is a split bug.
			t.Fatalf("split changed the text: streamed %q, whole %q, answer %q (chunk %d)", got, text, answer, size)
		}
	})
}
