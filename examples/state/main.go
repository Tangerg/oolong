// Command state shows answers that are stored when a form is submitted, and a value that a
// field and a button change at once.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/oolong/examples/internal/formnav"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

const maxGuardedRunes = 8

func main() {
	var values answers
	var local *base.Editor
	app := program.ScreenConfig{Build: func(runtime *program.Runtime) (scene.Element, error) {
		form, draft := fields(&values)
		local = draft
		return dress(runtime, form), nil
	}}
	if err := app.Run(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, "state:", err)
		os.Exit(1)
	}
	fmt.Printf("local=%q exact=%q normalized=%q guarded=%q\n", local.Text(), values.exact, values.normalized, values.guarded)
}

type answers struct{ exact, normalized, guarded string }

type stateForm struct {
	// notifications has the value. The field and the button only read it and ask for
	// another one.
	notifications *base.Value[bool]
	buttons       *scene.Group
	theme         *kit.ThemeOwner
	view          *kit.Form
	done          func()
}

func draft(placeholder string) *base.Editor {
	return base.NewEditor(base.EditorConfig{SingleLine: true, Placeholder: placeholder})
}

func fields(values *answers) (*stateForm, *base.Editor) {
	local, exact := draft("component state"), draft("owned document")
	normalized, guarded := draft("domain normalization"), draft("validation preserves the draft")
	guardedLengthHint := fmt.Sprintf("at most %d characters", maxGuardedRunes)
	form := &stateForm{theme: kit.NewThemeOwner(kit.Theme{}), notifications: base.NewValue(base.ValueConfig[bool]{})}
	questions := []*base.Field{
		base.NewField(base.FieldConfig{Label: "Local — the field owns this draft", Control: local}),
		base.NewField(base.FieldConfig{Label: "Exact — copied only on submission", Control: exact}),
		base.NewField(base.FieldConfig{Label: "Normalized — submission stores uppercase", Control: normalized}),
		base.NewField(base.FieldConfig{
			Label:   "Guarded — submit " + guardedLengthHint,
			Control: guarded,
			Check: func() error {
				if utf8.RuneCountInString(guarded.Text()) > maxGuardedRunes {
					return errors.New(guardedLengthHint)
				}
				return nil
			},
		}),
		base.NewField(base.FieldConfig{Label: "Live — application-owned notifications", Control: base.NewSelect(base.SelectConfig[bool]{
			Axis: layout.Across, Items: base.YesNo("on", "off"), Owner: form.notifications,
		})}),
	}
	form.view = kit.NewForm(kit.FormConfig{
		Behavior: base.FormConfig{
			Title:  "Who owns this text?",
			Gap:    1,
			Fields: questions,
			Keys:   base.DefaultFormKeys(),
			Submit: func(base.SubmissionID) (scene.ActionState, error) {
				*values = answers{exact: exact.Text(), normalized: strings.ToUpper(normalized.Text()), guarded: guarded.Text()}
				if form.done != nil {
					form.done()
				}
				return scene.Applied, nil
			},
		},
		Scope: form.theme.Scope(),
		Hints: []keymap.Action{base.FocusNext, base.Submit, base.Cancel},
	})
	accent := grid.Style{Attr: grid.Bold}
	buttonScope := form.theme.Scope().With(kit.ThemeOverride{Accent: &accent})
	form.buttons = scene.NewGroup(scene.GroupConfig{Axis: layout.Across, Gap: 2, Items: []scene.Item{
		{Element: silenceButton(form.notifications, buttonScope).Element(), Size: layout.Measured(0, 0)},
		{Element: paletteButton(form.theme, buttonScope).Element(), Size: layout.Measured(0, 0)},
	}})
	return form, local
}

func silenceButton(notifications *base.Value[bool], scope *kit.ThemeScope) *kit.Button {
	return kit.NewButton(kit.ButtonConfig{
		Behavior: base.ButtonConfig{
			Key:   "silence",
			Label: "Silence",
			Availability: func() scene.Availability {
				if !notifications.Get() {
					return scene.Unavailable("notifications are already off")
				}
				return scene.Availability{}
			},
			Activate: func(ctx context.Context) (scene.ActionResult[struct{}], error) {
				state, err := notifications.Request(ctx, false)
				return scene.ActionResult[struct{}]{State: state}, err
			},
		},
		Scope: scope,
	})
}

func paletteButton(theme *kit.ThemeOwner, scope *kit.ThemeScope) *kit.Button {
	return kit.NewButton(kit.ButtonConfig{
		Behavior: base.ButtonConfig{
			Key:   "switch-palette",
			Label: "Switch palette",
			Activate: func(context.Context) (scene.ActionResult[struct{}], error) {
				current := theme.Scope().Snapshot().Theme
				next := kit.Light(current.Glyphs)
				if current == next {
					next = kit.Dark(current.Glyphs)
				}
				theme.Set(next)
				return scene.ActionResult[struct{}]{State: scene.Applied}, nil
			},
		},
		Scope: scope,
	})
}

func dress(runtime *program.Runtime, form *stateForm) scene.Element {
	form.done = runtime.Quit
	form.theme.Set(kit.Suited(runtime.Environment().Ground(), runtime.Environment().Locale()))
	return formnav.Quit(scene.NewGroup(scene.GroupConfig{
		Axis: layout.Down,
		Items: []scene.Item{
			{Element: form.view.Element(), Size: layout.Flex(1)},
			{Element: form.buttons.Element(), Size: layout.Fixed(1)},
		},
	}).Element(), runtime.Quit)
}
