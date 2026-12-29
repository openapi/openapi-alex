package ledger

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestSumTotalsKnownAndUnknown(t *testing.T) {
	entries := []Entry{
		{Status: "ok", Input: 1000, Cached: 200, Output: 50, Cost: 0.25, CostKnown: true},
		{Status: "ok", Input: 500, Cached: 0, Output: 10, Cost: 0, CostKnown: true},
		{Status: "failed", Input: 300, Cached: 0, Output: 0, Cost: 0, CostKnown: true},
		{Status: "interrupted", Input: 700, Cached: 100, Output: 5, Cost: 0.125, CostKnown: true},
		{Status: "ok", Input: 20, Cached: 0, Output: 1, Cost: 0},
	}
	got := Sum(entries)
	want := Totals{Calls: 5, Free: 1, Failed: 1, Stopped: 1, Unknown: 1, Input: 2520, Cached: 300, Output: 66, Cost: 0.375, MaxInput: 1000}
	if got != want {
		t.Fatalf("Sum() = %+v, want %+v", got, want)
	}
}

func TestGroupByOrdersByCost(t *testing.T) {
	entries := []Entry{
		{Project: "/a", Cost: 0.10, CostKnown: true},
		{Project: "/b", Cost: 0.50, CostKnown: true},
		{Project: "/a", Cost: 0.20, CostKnown: true},
		{Project: "/c", Cost: 0.50, CostKnown: true},
		{Project: "/b", Cost: 0.10, CostKnown: true},
	}
	groups := GroupBy(entries, func(e Entry) string { return e.Project })
	if len(groups) != 3 {
		t.Fatalf("len(groups) = %d, want 3", len(groups))
	}
	wantKeys := []string{"/b", "/c", "/a"}
	wantCosts := []float64{0.60, 0.50, 0.30}
	wantCalls := []int{2, 1, 2}
	for i := range groups {
		if groups[i].Key != wantKeys[i] || groups[i].Calls != wantCalls[i] || groups[i].Cost < wantCosts[i]-0.0000001 || groups[i].Cost > wantCosts[i]+0.0000001 {
			t.Fatalf("group[%d] = %+v, want key=%s cost=%v calls=%d", i, groups[i], wantKeys[i], wantCosts[i], wantCalls[i])
		}
	}
}

func TestDayAndMonthAcrossMidnightAndDST(t *testing.T) {
	old := time.Local
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("timezone data not available")
	}
	time.Local = loc
	t.Cleanup(func() { time.Local = old })

	beforeMidnight := time.Date(2024, 3, 10, 23, 30, 0, 0, loc)
	afterMidnight := time.Date(2024, 3, 11, 0, 10, 0, 0, loc)
	if got, want := Day(beforeMidnight), time.Date(2024, 3, 10, 0, 0, 0, 0, loc); !got.Equal(want) {
		t.Fatalf("Day(before midnight) = %v, want %v", got, want)
	}
	if got, want := Day(afterMidnight), time.Date(2024, 3, 11, 0, 0, 0, 0, loc); !got.Equal(want) {
		t.Fatalf("Day(after midnight) = %v, want %v", got, want)
	}

	beforeDST := time.Date(2024, 3, 10, 1, 30, 0, 0, loc)  // spring forward happens this day
	afterDST := time.Date(2024, 3, 10, 3, 30, 0, 0, loc)
	if got, want := Day(beforeDST), time.Date(2024, 3, 10, 0, 0, 0, 0, loc); !got.Equal(want) {
		t.Fatalf("Day(before DST jump) = %v, want %v", got, want)
	}
	if got, want := Day(afterDST), time.Date(2024, 3, 10, 0, 0, 0, 0, loc); !got.Equal(want) {
		t.Fatalf("Day(after DST jump) = %v, want %v", got, want)
	}

	endOfMonth := time.Date(2024, 3, 31, 23, 59, 0, 0, loc)
	startOfNextMonth := time.Date(2024, 4, 1, 0, 1, 0, 0, loc)
	if got, want := Month(endOfMonth), time.Date(2024, 3, 1, 0, 0, 0, 0, loc); !got.Equal(want) {
		t.Fatalf("Month(end of month) = %v, want %v", got, want)
	}
	if got, want := Month(startOfNextMonth), time.Date(2024, 4, 1, 0, 0, 0, 0, loc); !got.Equal(want) {
		t.Fatalf("Month(start of next month) = %v, want %v", got, want)
	}
}

func TestAppendConcurrent(t *testing.T) {
	l := Open(filepath.Join(t.TempDir(), "usage.jsonl"))
	const n = 20
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := l.Append(Entry{Time: time.Unix(int64(i), 0), Env: "production", Run: "r", Status: "ok", CostKnown: true}); err != nil {
				t.Errorf("Append(%d): %v", i, err)
			}
		}(i)
	}
	wg.Wait()

	got, err := l.Read("production", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != n {
		t.Fatalf("Read() returned %d entries, want %d", len(got), n)
	}
}

func TestReadSkipsDamagedLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "usage.jsonl")
	good := Entry{Time: time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC), Env: "production", Status: "ok", Cost: 1, CostKnown: true}
	good2 := Entry{Time: time.Date(2024, 1, 2, 4, 0, 0, 0, time.UTC), Env: "production", Status: "ok", Cost: 2, CostKnown: true}
	l := Open(path)
	if err := l.Append(good); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("{not json\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := l.Append(good2); err != nil {
		t.Fatal(err)
	}

	got, err := l.Read("production", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("Read() returned %d entries, want 2", len(got))
	}
	if got[0].Cost != 1 || got[1].Cost != 2 {
		t.Fatalf("Read() costs = [%v %v], want [1 2]", got[0].Cost, got[1].Cost)
	}
}
