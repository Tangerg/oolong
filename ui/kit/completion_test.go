package kit_test

import (
	"context"
	"image"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/kit"
)

// between is a one-line editor at a rectangle of a page of tildes.
func between(editor *base.Editor, at image.Rectangle) scene.Element {
	return scene.NewGroup(scene.GroupConfig{
		Element: scene.ElementConfig{Paint: func(frame scene.Frame) {
			width, height := frame.Size()
			for y := range height {
				for x := range width {
					frame.Text(x, y, "~", grid.Style{})
				}
			}
		}},
		Items:  []scene.Item{{Element: editor.Element()}},
		Layout: func(scene.Space, []scene.Item) []image.Rectangle { return []image.Rectangle{at} },
	}).Element()
}

// offering completes what follows "@" with one of names.
func offering(editor *base.Editor, names ...string) base.CompletionConfig {
	candidates := make([]base.Candidate, len(names))
	for i, name := range names {
		candidates[i] = base.Candidate{Text: name}
	}
	return base.CompletionConfig{
		Editor:       editor,
		CurrentToken: func() (base.Token, bool) { return editor.TokenAtCursor(base.Trigger{Prefix: "@"}) },
		Source:       func(_ context.Context, _ base.Token, deliver func([]base.Candidate)) { deliver(candidates) },
	}
}

func TestACompletionOpensBesideItsEditor(t *testing.T) {
	hints := []keymap.Action{base.Accept}
	for _, tc := range []struct {
		name  string
		at    image.Rectangle
		size  image.Point
		hints []keymap.Action
		want  []string
	}{
		{"below it", image.Rect(2, 1, 9, 2), image.Pt(20, 8), hints, []string{
			"~~~~~~~~~~~~~~~~~~~~",
			"~~@~~~~~~~~~~~~~~~~~",
			"~~╭─names──────╮~~~~",
			"~~│.one........│~~~~",
			"~~│.two........│~~~~",
			"~~│.tab accept.│~~~~",
			"~~╰────────────╯~~~~",
			"~~~~~~~~~~~~~~~~~~~~",
		}},
		{"above it, at the bottom", image.Rect(2, 6, 9, 7), image.Pt(20, 7), hints, []string{
			"~~~~~~~~~~~~~~~~~~~~",
			"~~╭─names──────╮~~~~",
			"~~│.one........│~~~~",
			"~~│.two........│~~~~",
			"~~│.tab accept.│~~~~",
			"~~╰────────────╯~~~~",
			"~~@~~~~~~~~~~~~~~~~~",
		}},
		{"below it as long as it fits there", image.Rect(0, 5, 9, 6), image.Pt(16, 10), nil, []string{
			"~~~~~~~~~~~~~~~~",
			"~~~~~~~~~~~~~~~~",
			"~~~~~~~~~~~~~~~~",
			"~~~~~~~~~~~~~~~~",
			"~~~~~~~~~~~~~~~~",
			"@~~~~~~~~~~~~~~~",
			"╭─names──────╮~~",
			"│.one........│~~",
			"│.two........│~~",
			"╰────────────╯~~",
		}},
		{"below it with little room, a row before the hints", image.Rect(0, 1, 9, 2), image.Pt(16, 5), hints, []string{
			"~~~~~~~~~~~~~~~~",
			"@~~~~~~~~~~~~~~~",
			"╭─names──────╮~~",
			"│.one........│~~",
			"╰────────────╯~~",
		}},
		{"above it with little room", image.Rect(9, 3, 16, 4), image.Pt(18, 6), hints, []string{
			"~~~~╭─names──────╮",
			"~~~~│.one........│",
			"~~~~╰────────────╯",
			"~~~~~~~~~@~~~~~~~~",
			"~~~~~~~~~~~~~~~~~~",
			"~~~~~~~~~~~~~~~~~~",
		}},
		{"no wider than the page", image.Rect(1, 0, 8, 1), image.Pt(9, 6), hints, []string{
			"~@~~~~~~~",
			"╭─names─╮",
			"│.one...│",
			"│.two...│",
			"│.......│",
			"╰───────╯",
		}},
		{"not without its editor in sight", image.Rect(0, 9, 9, 10), image.Pt(9, 2), hints, []string{
			"~~~~~~~~~", "~~~~~~~~~",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			editor := base.NewEditor(base.EditorConfig{SingleLine: true})
			completion := kit.NewCompletion(kit.CompletionConfig{
				Behavior: offering(editor, "one", "two"), Scope: kit.Dark(kit.Unicode()).Scope(),
				Content: between(editor, tc.at), Title: "names", MinColumns: 14, Hints: tc.hints,
			})
			s := scenetest.For(t).Mount(completion)
			editor.SetText("@")
			gridtest.RequireRows(t, gridtest.Paint(tc.size.X, tc.size.Y, s.Draw), tc.want)

			editor.SetText("")
			for y, row := range gridtest.Paint(tc.size.X, tc.size.Y, s.Draw) {
				if row != strings.Repeat("~", tc.size.X) {
					t.Fatalf("a closed popup leaves row %d as %q", y, row)
				}
			}
		})
	}
}

func TestAThemeChangeReachesAnOpenCompletion(t *testing.T) {
	scenes := scenetest.For(t)
	draw := func(scope *kit.ThemeScope) (*grid.Surface, func()) {
		editor := base.NewEditor(base.EditorConfig{SingleLine: true})
		s := scenes.Mount(kit.NewCompletion(kit.CompletionConfig{
			Behavior: offering(editor, "one"), Scope: scope, Hints: []keymap.Action{base.Accept},
			Content: between(editor, image.Rect(0, 0, 16, 1)), Title: "names", MinColumns: 14,
		}))
		editor.SetText("@")
		surface := grid.NewSurface(16, 5)
		s.Draw(surface.View())
		return surface, func() { s.Draw(surface.View()) }
	}
	// A branch of the theme resolves to a copy, which only a live skin renews.
	muted := grid.Style{Attr: grid.Italic}
	branch := kit.ThemeOverride{Muted: &muted}
	owner := kit.NewThemeOwner(kit.Dark(kit.Unicode()))
	got, redraw := draw(owner.Scope().With(branch))
	light := kit.Light(kit.ASCII())
	want, _ := draw(light.Scope().With(branch))
	owner.Set(light)
	redraw()
	for y := range 5 {
		for x := range 16 {
			if a, b := gridtest.CellAt(got, x, y), gridtest.CellAt(want, x, y); a != b {
				t.Fatalf("at %d,%d the changed theme draws %+v, want %+v", x, y, a, b)
			}
		}
	}
}

func TestAnOpenCompletionIsAskedBeforeItsEditorWhichKeepsTheKeyboard(t *testing.T) {
	editor := base.NewEditor(base.EditorConfig{SingleLine: true})
	completion := kit.NewCompletion(kit.CompletionConfig{
		Behavior: offering(editor, "one", "two", "three"), Content: between(editor, image.Rect(0, 0, 16, 1)),
	})
	s := scenetest.For(t).Mount(completion)
	draw := func() { s.Draw(grid.NewSurface(16, 8).View()) }
	editor.SetText("@")
	draw()
	s.Handle(input.Key{Code: input.Down})
	if row, _ := completion.Controller().Current(); row.Text != "two" {
		t.Fatalf("the arrow left %q under the cursor", row.Text)
	}
	draw()
	at := image.Pt(3, 4)
	s.Handle(input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft, Pos: at})
	s.Handle(input.Mouse{Action: input.MouseUp, Button: input.ButtonLeft, Pos: at})
	draw()
	if row, open := completion.Controller().Current(); !open || row.Text != "three" || !editor.Element().Focused() {
		t.Fatalf("the click left %q under the cursor, open = %t", row.Text, open)
	}
	s.Handle(input.Key{Code: input.Tab})
	if editor.Text() != "@three" || completion.Controller().Open() {
		t.Fatalf("accepting left %q", editor.Text())
	}
}

func TestACompletionMeasuresAsWhatItCovers(t *testing.T) {
	editor := base.NewEditor(base.EditorConfig{SingleLine: true})
	completion := kit.NewCompletion(kit.CompletionConfig{Behavior: offering(editor, "one", "two"), Content: editor.Element()})
	scenetest.For(t).Mount(completion)
	editor.SetText("@")
	if rows := completion.Element().Measure(layout.Down, 20); !completion.Controller().Open() || rows != 1 {
		t.Fatalf("an open popup asks for %d rows, want those of its editor", rows)
	}
}

func TestACompletionNeedsAnEditorToStandBeside(t *testing.T) {
	defer func() {
		if got := recover(); got != "kit: a completion needs Behavior.Editor to stand beside" {
			t.Fatalf("panic = %v", got)
		}
	}()
	kit.NewCompletion(kit.CompletionConfig{Content: scene.NewElement(scene.ElementConfig{})})
}
