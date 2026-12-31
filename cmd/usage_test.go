package cmd

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
	"time"

	"github.com/openapi/openapi-alex/ledger"
	"github.com/openapi/openapi-alex/openapi"
)

func TestUsageCSV(t *testing.T) {
	entries := []ledger.Entry{
		{
			Time:    time.Date(2026, 12, 30, 10, 15, 0, 0, time.UTC),
			Project: "/home/user/project, one", Model: "claude-sonnet-5-5", Status: "ok",
			Input: 1200, Cached: 800, Output: 300, Cost: 0.0123, CostKnown: true,
		},
		{
			Time:    time.Date(2026, 12, 30, 11, 0, 0, 0, time.UTC),
			Project: "/home/user/other", Model: "gpt-6-luna", Status: "failed",
			Input: 50, Cached: 0, Output: 0, Cost: 0, CostKnown: false,
		},
	}
	var buf bytes.Buffer
	if err := writeUsageCSV(&buf, entries); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(buf.String())).ReadAll()
	if err != nil {
		t.Fatalf("csv does not parse: %v\n%s", err, buf.String())
	}
	want := [][]string{
		{"date", "project", "model", "status", "input", "cached", "output", "cost_eur", "cost_known"},
		{"2026-12-30T10:15:00Z", "/home/user/project, one", "claude-sonnet-5-5", "ok", "1200", "800", "300", "0.0123", "true"},
		{"2026-12-30T11:00:00Z", "/home/user/other", "gpt-6-luna", "failed", "50", "0", "0", "", "false"},
	}
	if len(rows) != len(want) {
		t.Fatalf("rows = %d, want %d:\n%s", len(rows), len(want), buf.String())
	}
	for i := range want {
		for j := range want[i] {
			if rows[i][j] != want[i][j] {
				t.Errorf("row %d col %d = %q, want %q", i, j, rows[i][j], want[i][j])
			}
		}
	}
}

func TestUsageCSVAndJSONConflict(t *testing.T) {
	err := runUsage(openapi.Production, []string{"--csv", "--json"})
	if err == nil || !strings.Contains(err.Error(), "--csv and --json") {
		t.Fatalf("err = %v, want a clear --csv/--json conflict error", err)
	}
}
