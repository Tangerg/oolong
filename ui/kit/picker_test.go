package kit_test

import (
	"context"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestPickerKeepsEditingFocusAndResetsTheQueryHistory(t *testing.T) {
	var picked string
	p := kit.NewPicker(kit.PickerConfig[string]{List: base.ListConfig[string]{
		Items: []string{"red", "blue", "black"}, Text: func(v string) string { return v },
		Act: func(_ context.Context, v string, _ keymap.Action) (scene.ActionState, error) {
			picked = v
			return scene.Applied, nil
		},
	}})
	root := scenetest.For(t).Mount(p.Element())
	root.Draw(grid.NewSurface(20, 4).View())
	root.Handle(input.Key{Code: input.Character, Rune: 'b'})
	p.HandleKey(input.Key{Code: input.Down})
	root.Draw(grid.NewSurface(20, 4).View())
	root.Handle(input.Key{Code: input.Enter})
	got, ok := p.Current()
	if !ok || got != picked || got != "black" || p.List().Shown() != 2 || !p.Query().Element().Focused() {
		t.Fatalf("picked %q, current=%q, query=%q", picked, got, p.Query().Text())
	}
	p.Reset()
	p.Query().Undo()
	if !p.Query().Empty() || p.List().Shown() != 3 || p.List().Selected() != 0 {
		t.Fatal("old picker session resurfaced")
	}
}

func TestPickerSupersedesPendingSourcesEvenForRepeatedQueries(t *testing.T) {
	var replies []func(string, []string, error)
	canceled := 0
	pending := false
	p := kit.NewPicker(kit.PickerConfig[string]{
		List: base.ListConfig[string]{Text: func(s string) string { return s }},
		Source: func(q string, reply func(string, []string, error)) func() {
			if q == "sync" {
				reply("ed", []string{"blue", "red"}, nil)
				return nil
			}
			replies = append(replies, reply)
			return func() { canceled++; reply("", []string{"obsolete"}, nil) }
		},
		Status: func(wait bool, _ error) { pending = wait },
	})
	p.Reset()
	p.Query().Insert("a")
	p.Reset()
	if !pending || len(replies) != 3 || canceled != 2 || p.List().Shown() != 0 {
		t.Fatal("pending results were not superseded")
	}
	replies[0]("", []string{"old"}, nil)
	replies[2]("", []string{"new"}, nil)
	replies[2]("", []string{"again"}, nil)
	if v, _ := p.Current(); pending || v != "new" {
		t.Fatalf("unowned result: %q", v)
	}
	p.Query().Insert("sync")
	if v, _ := p.Current(); pending || v != "red" || p.List().Shown() != 1 {
		t.Fatal("synchronous lookup did not publish its pattern")
	}
	p.Reset()
	p.Stop()
	replies[3]("", []string{"late"}, nil)
	if _, ok := p.Current(); ok || canceled != 3 {
		t.Fatal("dismissed picker accepted stale data")
	}
}

func TestPickerHonorsActivationBinding(t *testing.T) {
	keys := base.DefaultListKeys()
	keys.Rebind(base.Activate, input.Keys{{Code: input.F2}})
	var activations int
	p := kit.NewPicker(kit.PickerConfig[string]{List: base.ListConfig[string]{
		Items: []string{"one"}, Keys: keys,
		Act: func(context.Context, string, keymap.Action) (scene.ActionState, error) {
			activations++
			return scene.Applied, nil
		},
	}})
	if p.HandleKey(input.Key{Code: input.Enter, Mods: input.Ctrl}) || !p.HandleKey(input.Key{Code: input.F2, Transition: input.Repeat}) || activations != 0 {
		t.Fatal("unexpected activation or routing")
	}
	if !p.HandleKey(input.Key{Code: input.F2}) || activations != 1 {
		t.Fatal("bound key did not activate")
	}
}

func TestChoiceFieldsUseTheirOwnMatchOffsets(t *testing.T) {
	r := base.DefaultCompletionRenderer{Marker: ">", Indicator: text.Of("+", grid.Style{})}
	c := base.Candidate{Label: "字", Detail: "blue", LabelMatches: []int{0}, DetailMatches: []int{1}}
	look := kit.Dark(kit.Glyphs{}).Look()
	view := grid.NewSurface(r.Width(c), 1).View()
	r.DrawRow(view, c, true, look)
	first := gridtest.CellAt(view, 3, 0)
	second := gridtest.CellAt(view, 8, 0)
	if r.Width(c) != 11 || first.Content() != "字" || second.Content() != "l" || first.Style != second.Style {
		t.Fatalf("inconsistent field highlights: %v %v", first, second)
	}
}
