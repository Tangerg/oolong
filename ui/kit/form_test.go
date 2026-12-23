package kit_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestFormComposesOneControllerWithThemeAndHelp(t *testing.T) {
	scenes := scenetest.For(t)

	form := kit.NewForm(kit.FormConfig{
		Behavior: base.FormConfig{Title: "New session", Fields: []*base.Field{
			base.NewField(base.FieldConfig{Label: "Name", Control: base.NewEditor(base.EditorConfig{Placeholder: "who?", SingleLine: true})}),
			base.NewField(base.FieldConfig{Label: "Model", Control: base.NewSelect(base.SelectConfig[string]{Items: base.Options("fast", "good")})}),
		}},
		Scope: kit.Dark(kit.Unicode()).Scope(),
		Hints: []keymap.Action{base.Submit, base.Cancel},
	})
	owner := form.Controller()
	if owner == nil || form.Controller() != owner {
		t.Fatal("appearance manufactured another controller")
	}
	drawn := strings.Join(scenes.Paint(24, form.HeightForWidth(24), form), "\n")
	for _, want := range []string{"New session", "Name", "who?", "Model", "fast", "good", "enter submit", kit.Unicode().Taken} {
		if !strings.Contains(drawn, want) {
			t.Fatalf("missing %q in %q", want, drawn)
		}
	}
	if owner.Bindings().Map() != nil {
		t.Fatal("drawing hints materialized default behavior configuration")
	}
}

func TestAFormSharesItsThemeWithTheFieldsThatHaveNone(t *testing.T) {
	scenes := scenetest.For(t)

	agreement := func() *base.Field {
		return base.NewField(base.FieldConfig{Control: yesOrNo(nil)})
	}
	plain, dressed := agreement(), agreement()
	kit.Dress(dressed, kit.Dark(kit.Unicode()).Scope())
	theme := kit.NewThemeOwner(kit.Dark(kit.ASCII()))
	form := kit.NewForm(kit.FormConfig{Behavior: base.FormConfig{Fields: []*base.Field{plain, dressed}}, Scope: theme.Scope()})
	gridtest.RequireRows(t, scenes.Paint(14, 2, form), []string{"-.yes..x.no...", "○.yes..●.no..."})

	theme.Set(kit.Dark(kit.Unicode()))
	gridtest.RequireRows(t, scenes.Paint(14, 2, form), []string{"○.yes..●.no...", "○.yes..●.no..."})
}

func TestFormShowsValidationUsingThemeDangerStyle(t *testing.T) {
	scenes := scenetest.For(t)

	theme := kit.Dark(kit.Glyphs{})
	field, _ := lineField("Name", "", func(string) error { return errors.New("required") })
	form := kit.NewForm(kit.FormConfig{Behavior: base.FormConfig{Fields: []*base.Field{field}}, Scope: theme.Scope()})
	_, _ = form.Controller().Submit()
	surface := grid.NewSurface(20, form.HeightForWidth(20))
	scenes.Mount(form).Draw(surface.View())
	if cell := gridtest.CellAt(surface, 0, 2); cell.Style.FG != theme.Danger.FG {
		t.Fatalf("problem style=%+v want danger", cell.Style)
	}
}

func TestFormDisplaysCrossFieldValidationError(t *testing.T) {
	scenes := scenetest.For(t)

	field, _ := lineField("", "", nil)
	form := kit.NewForm(kit.FormConfig{Behavior: base.FormConfig{Fields: []*base.Field{field}, Check: func() error { return errors.New("answers conflict") }}})
	controller := form.Controller()
	before := form.HeightForWidth(30)
	_, _ = controller.Submit()
	if form.HeightForWidth(30) != before+1 {
		t.Fatal("form error has no layout row")
	}
	root := scenes.Mount(form)
	rows := grid.Render(30, form.HeightForWidth(30), root.Draw)
	if !strings.Contains(strings.Join(rows, "\n"), "answers conflict") {
		t.Fatalf("error not drawn: %q", rows)
	}
}
