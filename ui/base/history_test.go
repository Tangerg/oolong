package base_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
)

func BenchmarkHistoryAtCapacity(b *testing.B) {
	const limit = 1000
	lines := make([]string, limit+1)
	for i := range lines {
		lines[i] = "command " + strconv.Itoa(i)
	}
	history := base.NewHistory(base.HistoryConfig[string]{Clone: strings.Clone, Equal: base.Equal[string]})
	history.SetLimit(limit)
	for _, line := range lines[:limit] {
		history.Add(line)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		history.Add(lines[i%len(lines)])
	}
	if history.Len() != limit {
		b.Fatalf("history grew to %d entries", history.Len())
	}
}

func historyOf(lines ...string) *base.History[string] {
	h := base.NewHistory(base.HistoryConfig[string]{Clone: strings.Clone, Equal: base.Equal[string]})
	for _, line := range lines {
		h.Add(line)
	}
	return h
}

func TestHistoryWalksBackwardsAndForwards(t *testing.T) {
	h := historyOf("first", "second", "third")

	for _, want := range []string{"third", "second", "first"} {
		got, ok := h.Back("")
		if !ok || got != want {
			t.Fatalf("back gave %q (%v), want %q", got, ok, want)
		}
	}
	if _, ok := h.Back(""); ok {
		t.Error("stepping past the oldest entry reported something")
	}
	for _, want := range []string{"second", "third"} {
		got, ok := h.Forward()
		if !ok || got != want {
			t.Fatalf("forward gave %q (%v), want %q", got, ok, want)
		}
	}
}

func TestHistoryGivesTheDraftBack(t *testing.T) {
	h := historyOf("older")

	if got, _ := h.Back("half-typed"); got != "older" {
		t.Fatalf("back gave %q", got)
	}
	got, ok := h.Forward()
	if !ok || got != "half-typed" {
		t.Errorf("forward gave %q (%v), want the draft back", got, ok)
	}
	if h.Walking() {
		t.Error("still walking after coming back to the draft")
	}
	if _, ok := h.Forward(); ok {
		t.Error("forward past the draft reported something")
	}
}

func TestHistoryCancelGivesTheDraftBack(t *testing.T) {
	h := historyOf("older")
	h.Back("half-typed")
	got, ok := h.Cancel()
	if !ok || got != "half-typed" {
		t.Errorf("cancel gave %q (%v)", got, ok)
	}
	if _, ok := h.Cancel(); ok {
		t.Error("cancelling when not walking reported a draft")
	}
}

func TestSubmittingEndsTheWalk(t *testing.T) {
	h := historyOf("first", "second")
	h.Back("")
	h.Back("")
	h.Add("third")

	if h.Walking() {
		t.Error("still walking after a line was submitted")
	}
	if got, _ := h.Back(""); got != "third" {
		t.Errorf("the next step back gave %q, want the newest entry", got)
	}
}

func TestHistorySuppressesOnlyConsecutiveDuplicates(t *testing.T) {
	h := historyOf("same", "same", "other", "same")
	if got := h.Len(); got != 3 {
		t.Errorf("kept %d entries, want 3", got)
	}
	for i, want := range []string{"same", "other", "same"} {
		got, _ := h.At(h.Len() - i)
		if got != want {
			t.Errorf("entry %d from the start is %q, want %q", i, got, want)
		}
	}
}

func TestHistoryDropsTheOldest(t *testing.T) {
	h := base.NewHistory(base.HistoryConfig[string]{Limit: 3})
	for _, line := range []string{"a", "b", "c", "d", "e"} {
		h.Add(line)
	}
	if got := h.Len(); got != 3 {
		t.Fatalf("kept %d entries, want 3", got)
	}
	if got, _ := h.At(3); got != "c" {
		t.Errorf("the oldest kept entry is %q, want %q", got, "c")
	}
}

func TestShrinkingHistorySettlesAWalkPastTheRetainedRange(t *testing.T) {
	h := historyOf("a", "b", "c", "d")
	if got, _ := h.Back("draft"); got != "d" {
		t.Fatalf("first step = %q, want d", got)
	}
	if got, _ := h.Back(""); got != "c" {
		t.Fatalf("second step = %q, want c", got)
	}
	if got, _ := h.Back(""); got != "b" {
		t.Fatalf("third step = %q, want b", got)
	}

	h.SetLimit(2) // b was dropped; c and d remain.
	for _, want := range []string{"c", "d", "draft"} {
		got, ok := h.Forward()
		if !ok || got != want {
			t.Fatalf("forward after shrink = %q (%v), want %q", got, ok, want)
		}
	}
	if h.Walking() {
		t.Error("history is still walking after returning to the draft")
	}
}

func TestHistoryLimitHasOneValidatedConfigurationPath(t *testing.T) {
	var h base.History[string]
	if got := h.Limit(); got != base.DefaultHistoryLimit {
		t.Fatalf("zero history limit = %d, want %d", got, base.DefaultHistoryLimit)
	}
	h.SetLimit(3)
	if got := h.Limit(); got != 3 {
		t.Fatalf("configured history limit = %d, want 3", got)
	}
	h.SetLimit(0)
	if got := h.Limit(); got != base.DefaultHistoryLimit {
		t.Fatalf("restored history limit = %d, want %d", got, base.DefaultHistoryLimit)
	}

	defer func() {
		if recover() == nil {
			t.Fatal("SetLimit accepted a negative limit")
		}
	}()
	h.SetLimit(-1)
}

func TestHistoryAtOutOfRange(t *testing.T) {
	h := historyOf("only")
	for _, n := range []int{0, -1, 2} {
		if got, ok := h.At(n); ok {
			t.Errorf("At(%d) = %q", n, got)
		}
	}
}

func TestRecallPutsTheRecentFirst(t *testing.T) {
	h := historyOf("git status", "git commit", "make test", "git status --short")

	got := h.Recall("git", func(line string) string { return line })
	if len(got) != 3 {
		t.Fatalf("found %d entries, want 3: %+v", len(got), got)
	}
	if got[0].Entry != "git status --short" {
		t.Errorf("the first result is %q, want the most recent", got[0].Entry)
	}
	if got[0].Step != 1 {
		t.Errorf("its step is %d, want 1", got[0].Step)
	}
	entry, ok := h.At(got[1].Step)
	if !ok || entry != got[1].Entry {
		t.Errorf("step %d led to %q, want %q", got[1].Step, entry, got[1].Entry)
	}
	if len(got[0].At) == 0 {
		t.Error("nothing to underline in a match")
	}
}

func TestRecallStopsAtALimitReducedByTheProjection(t *testing.T) {
	h := historyOf("first", "second", "third")
	matches := h.Recall("t", func(s string) string {
		h.SetLimit(1)
		return s
	})
	if len(matches) != 1 || matches[0].Entry != "third" || matches[0].Step != 1 {
		t.Fatalf("matches after reducing the limit = %+v", matches)
	}
}

func TestRecallWithNoQueryIsEverythingNewestFirst(t *testing.T) {
	h := historyOf("a", "b", "c")
	got := h.Recall("", nil)
	if len(got) != 3 || got[0].Entry != "c" || got[2].Entry != "a" {
		t.Errorf("recall gave %+v", got)
	}
}

func TestWalkingIsNotDisturbedByWhatArrivesDuringIt(t *testing.T) {
	h := historyOf("first", "second")
	if got, _ := h.Back(""); got != "second" {
		t.Fatalf("back gave %q", got)
	}
	h.Add("third")
	if h.Walking() {
		t.Error("adding an entry left the walk in progress")
	}
}
