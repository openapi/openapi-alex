package cmd

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// Limits of the project summary in the system prompt: enough to orient the
// model, small enough to stay cheap: it is paid with every request.
const (
	summaryMaxFiles = 150
	summaryMaxBytes = 4000
	// AGENTS.md is paid with every request too: 8 KB of conventions is
	// plenty, and the user is told when the file is cut to fit.
	agentsMaxBytes = 8000
)

// systemPromptFor builds the system prompt for a workspace. The parts that
// change least come first (identity, environment), the project files last,
// so that a new file only breaks the cache at the end of the prefix.
func systemPromptFor(cwd string, env envCard) string {
	text := systemPromptBase(cwd, env)
	if agents, _, _ := loadAgentsMD(cwd); agents != "" {
		text += "\n\nProject instructions (AGENTS.md):\n" + agents
	}
	if summary := projectSummary(cwd, summaryMaxFiles, summaryMaxBytes); summary != "" {
		text += "\n\n" + summary
	}
	return text
}

// systemPromptBase is the identity, the working rules and the environment
// card: the stable start of every system prompt.
func systemPromptBase(cwd string, env envCard) string {
	return "You are Alex, a coding agent made by Openapi. You work on the user's own machine, from their terminal, on models served by the Openapi AI API.\n" +
		"Working directory: " + cwd + "\n" +
		"Use the tools to inspect and change files and to run shell commands. " +
		"Read only what you need, prefer small targeted changes, and keep answers short and concrete. " +
		// Every token and every request is paid by the user.
		"Shell commands already run in the working directory: never start them with cd to it. " +
		"Keep tests in files (for example under tests/) and run them, instead of retyping test programs inside commands. " +
		"Change existing files with edit_file rather than rewriting them." +
		"\n\n" + env.Text()
}

// projectSummary lists the project's files: tracked files in a git
// repository, otherwise a shallow walk that skips hidden and vendored
// directories. The list is sorted so the text is deterministic.
func projectSummary(dir string, maxFiles, maxBytes int) string {
	files := gitFiles(dir)
	if files == nil {
		files = walkFiles(dir, 3)
	}
	if len(files) == 0 {
		return ""
	}
	sort.Strings(files)

	var b strings.Builder
	shown := 0
	for _, f := range files {
		if shown >= maxFiles || b.Len()+len(f)+1 > maxBytes {
			break
		}
		b.WriteString(f)
		b.WriteByte('\n')
		shown++
	}
	header := fmt.Sprintf("Project files (%d", len(files))
	if shown < len(files) {
		header += fmt.Sprintf(", first %d shown", shown)
	}
	return header + "):\n" + strings.TrimRight(b.String(), "\n")
}

func gitFiles(dir string) []string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "ls-files")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var files []string
	for _, line := range strings.Split(string(out), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			files = append(files, line)
		}
	}
	return files
}

var skippedDirs = map[string]bool{"node_modules": true, "vendor": true, "dist": true, "build": true, "target": true, "__pycache__": true}

func walkFiles(dir string, maxDepth int) []string {
	var files []string
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(dir, path)
		if rel == "." {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if strings.HasPrefix(name, ".") || skippedDirs[name] || strings.Count(rel, string(filepath.Separator)) >= maxDepth {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasPrefix(name, ".") {
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	return files
}

// loadAgentsMD reads AGENTS.md from the project root, cut to agentsMaxBytes
// on a character boundary. It returns the text, how many bytes were loaded
// and whether the file was cut, so the user can be told. The prompt is
// cached per directory (systemPromptIn), so within a session the loaded
// text never changes and the provider cache keeps working.
func loadAgentsMD(dir string) (string, int, bool) {
	raw, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if err != nil {
		return "", 0, false
	}
	cut := len(raw) > agentsMaxBytes
	if cut {
		raw = raw[:agentsMaxBytes]
		for len(raw) > 0 && !utf8.Valid(raw) {
			raw = raw[:len(raw)-1]
		}
	}
	text := strings.TrimSpace(string(raw))
	if text == "" {
		return "", 0, cut
	}
	return text, len(text), cut
}

// agentsNote tells the user how much of AGENTS.md was loaded, or "" when
// there is none.
func agentsNote(dir string) string {
	_, loaded, cut := loadAgentsMD(dir)
	if loaded == 0 {
		return ""
	}
	note := fmt.Sprintf(" · AGENTS.md loaded (%d bytes", loaded)
	if cut {
		note += fmt.Sprintf(", cut at the %d-byte limit", agentsMaxBytes)
	}
	return note + ")"
}
