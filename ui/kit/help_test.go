package kit_test

import (
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestHelpMeasuresOnlyBoundHints(t *testing.T) {
	keys := &keymap.Map{}
	keys.Bind("send", input.Chord{Code: input.Enter})
	for _, test := range []struct {
		name string
		help kit.Help
		rows int
	}{
		{name: "zero value"},
		{name: "missing map", help: kit.Help{Show: []keymap.Action{"send"}}},
		{name: "no requested hints", help: kit.Help{Keys: keys}},
		{name: "unbound hints", help: kit.Help{Keys: keys, Show: []keymap.Action{"unknown"}}},
		{name: "bound hint", help: kit.Help{Keys: keys, Show: []keymap.Action{"send"}}, rows: 1},
		{name: "mixed hints", help: kit.Help{Keys: keys, Show: []keymap.Action{"unknown", "send"}}, rows: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, width := range []int{0, 1, 40} {
				if got := test.help.HeightForWidth(width); got != test.rows {
					t.Fatalf("HeightForWidth(%d) = %d, want %d", width, got, test.rows)
				}
			}
		})
	}
}

func TestHelpTracksItsBindingOwner(t *testing.T) {
	keys := &keymap.Map{}
	help := kit.Help{Keys: keys, Show: []keymap.Action{"send"}}
	if got := help.HeightForWidth(40); got != 0 {
		t.Fatalf("unbound height = %d, want 0", got)
	}
	enter := input.Chord{Code: input.Enter}
	keys.Bind("send", enter)
	if got := help.HeightForWidth(40); got != 1 {
		t.Fatalf("bound height = %d, want 1", got)
	}
	if !keys.Unbind(enter) {
		t.Fatal("binding was not removed")
	}
	if got := help.HeightForWidth(40); got != 0 {
		t.Fatalf("removed binding height = %d, want 0", got)
	}
}

func TestHelpShowsWhatFitsAndDropsTheRest(t *testing.T) {
	keys := &keymap.Map{}
	keys.Bind("send", input.Chord{Code: input.Enter})
	keys.Bind("quit", input.Ctrl.Rune('c'))
	keys.Bind("tasks", input.Ctrl.Rune('g'))
	help := kit.Help{Keys: keys, Show: []keymap.Action{"send", "quit", "tasks"}}
	if got := help.HeightForWidth(40); got != 1 {
		t.Fatalf("Help.HeightForWidth = %d, want its one display row", got)
	}
	full := gridtest.Paint(40, 1, func(v grid.View) { help.Draw(v) })
	for _, want := range []string{"enter send", "ctrl+c quit", "ctrl+g tasks"} {
		if !strings.Contains(full[0], want) {
			t.Fatalf("row = %q, want %q in it", full[0], want)
		}
	}
	// Half a hint is not a hint, so the ones that do not fit are dropped whole and
	// the order decides which survive.
	narrow := gridtest.Paint(14, 1, func(v grid.View) { help.Draw(v) })
	if !strings.Contains(narrow[0], "enter send") {
		t.Fatalf("row = %q, want the first hint kept", narrow[0])
	}
	if strings.Contains(narrow[0], "ctrl+g") {
		t.Fatalf("row = %q, want the hints that did not fit dropped", narrow[0])
	}
}

func TestHelpTakesAKeyFromTheFirstSourceThatBindsTheAction(t *testing.T) {
	first, second := &keymap.Map{}, &keymap.Map{}
	first.Bind("send", input.Chord{Code: input.Enter})
	second.Bind("send", input.Ctrl.Rune('s'))
	second.Bind("quit", input.Ctrl.Rune('q'))
	help := kit.Help{Keys: kit.KeySources{first, second}, Show: []keymap.Action{"quit", "send", "unknown"}}
	if got := gridtest.Paint(24, 1, help.Draw)[0]; got != "ctrl+q quit  enter send." {
		t.Fatalf("row = %q, want both sources and the first one's key for send", got)
	}
}

func TestHelpSkipsAnActionNobodyCanPress(t *testing.T) {
	// A hint for a key that is not bound is a hint that is wrong. There is no flag for
	// hiding one either: an action that works and that nobody needs told about is
	// simply not listed.
	keys := &keymap.Map{}
	keys.Bind("send", input.Chord{Code: input.Enter})
	help := kit.Help{Keys: keys, Show: []keymap.Action{"send", "secret"}}
	rows := gridtest.Paint(40, 1, func(v grid.View) { help.Draw(v) })
	if strings.Contains(rows[0], "secret") {
		t.Fatalf("row = %q, want the unbound action left out", rows[0])
	}
	if !strings.Contains(rows[0], "enter send") {
		t.Fatalf("row = %q, want the bound one shown", rows[0])
	}
}

func TestContextualHintsAndStatusMeasurement(t *testing.T) {
	var hints kit.Hints
	hints.Add("", "unbound")
	hints.Add("F2", "open")
	hints.Add("F3", "remove")
	got := gridtest.Paint(10, 1, hints.Draw)
	if got[0] != "F2 open..." {
		t.Fatal(got)
	}
	status := kit.Status{Label: "开", Elapsed: "2s"}
	v := grid.NewSurface(status.Width(), 1).View()
	status.Draw(v)
	if status.Width() != 5 || gridtest.CellAt(v, 4, 0).Content() != "s" {
		t.Fatalf("status width=%d", status.Width())
	}
}
