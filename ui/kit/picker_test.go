package kit_test

import (
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestPickerKeepsEditingFocusAndResetsTheQueryHistory(t *testing.T) {
	var picked string
	p := kit.NewPicker(kit.PickerConfig[string]{Text: func(v string) string { return v }, Filter: base.FilterConfig[string]{Activate: func(_ int, v string) { picked = v }}})
	p.SetItems([]string{"red", "blue", "black"})
	root := scenetest.For(t).Mount(p.Element())
	root.Draw(grid.NewSurface(20, 4).View())
	root.Handle(input.Key{Code: input.Character, Rune: 'b'})
	p.HandleKey(input.Key{Code: input.Down})
	root.Handle(input.Key{Code: input.Enter})
	got, ok := p.Current()
	if !ok || got != picked || got != "black" || p.Filter().Matched() != 2 || !p.Query().Element().Focused() {
		t.Fatalf("picked %q, current=%q, query=%q", picked, got, p.Query().Text())
	}
	p.Reset()
	p.Query().Undo()
	if !p.Query().Empty() || p.Filter().Matched() != 3 || p.Filter().Selected() != 0 {
		t.Fatal("old picker session resurfaced")
	}
}

func TestPickerHonorsActivationBinding(t *testing.T) {
	keys := base.DefaultListKeys()
	keys.Rebind(base.Activate, input.Keys{{Code: input.F2}})
	var activations int
	p := kit.NewPicker(kit.PickerConfig[string]{Text: func(s string) string { return s }, Filter: base.FilterConfig[string]{Keys: keys, Activate: func(int, string) { activations++ }}})
	p.SetItems([]string{"one"})
	if p.HandleKey(input.Key{Code: input.Enter, Mods: input.Ctrl}) || !p.HandleKey(input.Key{Code: input.F2, Transition: input.Repeat}) || activations != 0 {
		t.Fatal("unexpected activation or routing")
	}
	if !p.HandleKey(input.Key{Code: input.F2}) || activations != 1 {
		t.Fatal("bound key did not activate")
	}
}

func TestChoiceFieldsShareMatchOffsets(t *testing.T) {
	r := base.DefaultCompletionRenderer{Marker: ">", Indicator: text.Of("+", grid.Style{})}
	c := base.Candidate{Label: "字", Detail: "blue", Matched: []int{0, 5}}
	look := kit.Dark().Look(kit.Glyphs{})
	view := grid.NewSurface(r.Width(c), 1).View()
	r.DrawRow(view, c, true, look)
	first := gridtest.CellAt(view, 3, 0)
	second := gridtest.CellAt(view, 8, 0)
	if r.Width(c) != 11 || first.Content() != "字" || second.Content() != "l" || first.Style != second.Style {
		t.Fatalf("inconsistent field highlights: %v %v", first, second)
	}
}
