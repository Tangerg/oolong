package kit_test

import (
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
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
