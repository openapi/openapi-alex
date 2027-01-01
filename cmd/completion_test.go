package cmd

import (
	"strings"
	"testing"

	"github.com/openapi/openapi-alex/openapi"
)

func TestCompletion(t *testing.T) {
	for _, shell := range []string{"bash", "zsh", "fish"} {
		var b strings.Builder
		if err := writeCompletion(&b, shell); err != nil {
			t.Fatalf("%s: %v", shell, err)
		}
		script := b.String()
		for _, c := range completionCommands {
			if !strings.Contains(script, c) {
				t.Errorf("%s completion misses subcommand %q", shell, c)
			}
		}
		for _, f := range completionFlags {
			if !strings.Contains(script, strings.TrimPrefix(f, "--")) {
				t.Errorf("%s completion misses flag %q", shell, f)
			}
		}
		for _, m := range openapi.Models {
			if !strings.Contains(script, m) {
				t.Errorf("%s completion misses model %q", shell, m)
			}
		}
	}
	if err := writeCompletion(&strings.Builder{}, "powershell"); err == nil {
		t.Fatal("unknown shell should error")
	}
}
