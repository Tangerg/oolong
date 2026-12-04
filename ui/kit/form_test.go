package kit_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestFormComposesOneControllerWithThemeAndHelp(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	field := base.NewText(base.TextConfig{Label: "Name", Placeholder: "who?"})
	choice := base.NewSelect(base.SelectConfig[string]{Same: base.Equal[string], Label: "Model", Options: base.Options("fast", "good")})
	form := kit.NewForm(kit.FormConfig{Behavior: base.FormConfig{Fields: []base.Field{field, choice}, Title: "New session"}, Scope: kit.Dark().Scope(), Glyphs: kit.Unicode(), Hints: []keymap.Action{base.Submit, base.Cancel}})
	owner := form.Controller()
	if owner == nil || form.Controller() != owner {
		t.Fatal("appearance manufactured another controller")
	}
	drawn := strings.Join(paintWidget(scenes, 24, form.HeightForWidth(24), form), "\n")
	for _, want := range []string{"New session", "Name", "who?", "Model", "fast", "good", "enter submit", kit.Unicode().Taken} {
		if !strings.Contains(drawn, want) {
			t.Fatalf("missing %q in %q", want, drawn)
		}
	}
	if owner.Keys() != nil {
		t.Fatal("drawing hints materialized default behavior configuration")
	}
}

func TestFormAppearanceDoesNotMutateFieldsConfiguration(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	field := base.NewText(base.TextConfig{Initial: "answer", Placeholder: "original"})
	form := kit.NewForm(kit.FormConfig{Behavior: base.FormConfig{Fields: []base.Field{field}}, Scope: kit.Dark().Scope(), Glyphs: kit.Unicode()})
	revision := field.Revision()
	_ = paintWidget(scenes, 20, form.HeightForWidth(20), form)
	if field.Text() != "answer" || field.Placeholder() != "original" || field.Revision() != revision || field.Keys() != nil {
		t.Fatal("appearance changed owner configuration")
	}
}

func TestFormShowsValidationUsingThemeDangerStyle(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	theme := kit.Dark()
	field := base.NewText(base.TextConfig{Label: "Name", Check: func(string) error { return errors.New("required") }})
	form := kit.NewForm(kit.FormConfig{Behavior: base.FormConfig{Fields: []base.Field{field}}, Scope: theme.Scope()})
	_, _ = form.Controller().Submit()
	surface := grid.NewSurface(20, form.HeightForWidth(20))
	scenes.Mount(form).Draw(surface.View())
	if cell := cellAt(surface, 0, 2); cell.Style.FG != theme.Danger.FG {
		t.Fatalf("problem style=%+v want danger", cell.Style)
	}
}

func TestAFormCanBeAnsweredWithoutAScreen(t *testing.T) {
	name := base.NewText(base.TextConfig{Label: "Name", Check: func(s string) error {
		if s == "" {
			return errors.New("a name is needed")
		}
		return nil
	}})
	model := base.NewSelect(base.SelectConfig[string]{Label: "Model", Same: base.Equal[string], Options: base.Options("fast", "good")})
	sure := base.NewConfirm(base.ConfirmConfig{Label: "Sure?"})
	form := base.NewForm(base.FormConfig{Fields: []base.Field{name, model, sure}})
	var out strings.Builder
	result, err := newPrompter(t, kit.PrompterConfig{Input: strings.NewReader("\nada\ngo\ny\n"), Output: &out}).Ask(form)
	if err != nil || result.State != scene.Applied {
		t.Fatalf("result=%v err=%v", result, err)
	}
	choice, _ := model.Chosen()
	if name.Text() != "ada" || choice.Value != "good" || !sure.Answer() {
		t.Fatalf("collected %q %q %v", name.Text(), choice.Value, sure.Answer())
	}
	for _, want := range []string{"Model: 1) fast 2) good", "Sure? (yes/no)", "a name is needed"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("prompted %q, missing %q", out.String(), want)
		}
	}
}

func TestFormDisplaysCrossFieldValidationError(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	form := kit.NewForm(kit.FormConfig{Behavior: base.FormConfig{Fields: []base.Field{base.NewText(base.TextConfig{})}, Check: func() error { return errors.New("answers conflict") }}})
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

// Embedding the field contract leaves appearance with the component's element.
type elementField struct{ base.Field }

func TestFormPreservesACustomFieldsElementPainter(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)
	field := elementField{base.NewText(base.TextConfig{Initial: "default"})}
	field.Element().SetPaint(func(frame scene.Frame) { frame.Text(0, 0, "custom cells", grid.Style{}) })
	form := kit.NewForm(kit.FormConfig{Behavior: base.FormConfig{Fields: []base.Field{field}}, Scope: kit.Dark().Scope()})
	if rows := paintWidget(scenes, 20, form.HeightForWidth(20), form); !strings.Contains(strings.Join(rows, "\n"), "custom cells") {
		t.Fatalf("styled form lost the field's element painter: %q", rows)
	}
}
