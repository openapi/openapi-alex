package cmd

import (
	"regexp"
	"strings"
	"testing"
)

// colourCode matches SGR colour parameters (foreground/background),
// not bold (1), dim (2), reverse (7) or reset (0).
var colourCode = regexp.MustCompile(`\033\[(?:3[0-9]|4[0-9]|9[0-9]|10[0-9]|38|48)[;m]`)

func TestNoColor(t *testing.T) {
	old := noColor
	defer func() { noColor = old }()

	noColor = true
	for _, lane := range []string{"task", "tool", "cost", "fail", "done", "path"} {
		if got := lanePaint(lane); got != "" {
			t.Errorf("lanePaint(%q) with NO_COLOR = %q, want no colour", lane, got)
		}
	}
	if got := lanePaint("user"); got != "\033[1m" {
		t.Errorf("lanePaint(user) with NO_COLOR = %q, want bold only", got)
	}
	if got := boldWhite(); got != "\033[1m" {
		t.Errorf("boldWhite() with NO_COLOR = %q, want bold only", got)
	}
	bar := (&TUI{}).statusBarText(80)
	if colourCode.MatchString(bar) {
		t.Errorf("status bar with NO_COLOR has a colour code: %q", bar)
	}
	if !strings.HasPrefix(bar, "\033[7m") {
		t.Errorf("status bar with NO_COLOR = %q, want reverse video", bar)
	}

	noColor = false
	if got := lanePaint("fail"); got != laneStyle["fail"] {
		t.Errorf("lanePaint(fail) without NO_COLOR = %q, want %q", got, laneStyle["fail"])
	}
	if got := boldWhite(); got != "\033[1;97m" {
		t.Errorf("boldWhite() without NO_COLOR = %q, want bold white", got)
	}
	if bar := (&TUI{}).statusBarText(80); !colourCode.MatchString(bar) {
		t.Errorf("status bar without NO_COLOR has no colour code: %q", bar)
	}
}
