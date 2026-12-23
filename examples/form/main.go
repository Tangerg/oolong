// Command form shares field owners and validation across screen and textual flows
// so each accepted submission has one meaning.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Tangerg/oolong/examples/internal/formnav"
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/kit"
)

// answers is an immutable submission snapshot read from the field owners.
type answers struct {
	name   string
	model  string
	tools  []string
	stream bool
}

const maximumSelectedTools = 2

func main() {
	var got *answers
	form := ask(&got)
	app := program.ScreenConfig{Terminal: term.Features{Probe: true}, Build: func(runtime *program.Runtime) (scene.Element, error) { return dress(runtime, form), nil }}
	err := app.Run(context.Background())

	switch {
	case errors.Is(err, term.ErrNotTerminal):
		if said := askInWords(form, os.Stdin, os.Stdout); said != nil {
			fmt.Fprintln(os.Stderr, "form:", said)
			os.Exit(1)
		}
	case err != nil:
		fmt.Fprintln(os.Stderr, "form:", err)
		os.Exit(1)
	}
	report(got)
}

type sessionForm struct {
	theme *kit.ThemeOwner
	view  *kit.Form
	done  func()
}

// ask stores the submitted answers through into. A form left without submitting
// leaves it nil, which is what reports that nothing was asked for.
func ask(into **answers) *sessionForm {
	name := base.NewEditor(base.EditorConfig{SingleLine: true, Placeholder: "a name"})
	model := base.NewSelect(base.SelectConfig[string]{Items: base.Options("fast", "balanced", "careful")})
	tools := base.NewMultiSelect(base.MultiSelectConfig[string]{
		Items: base.Options("read", "write", "run"), Limit: maximumSelectedTools,
	})
	stream := base.NewSelect(base.SelectConfig[bool]{Axis: layout.Across, Items: base.YesNo("yes", "no")})
	fields := []*base.Field{
		base.NewField(base.FieldConfig{Label: "What is this session called?", Control: name, Check: func() error {
			if strings.TrimSpace(name.Text()) == "" {
				return errors.New("a name is needed")
			}
			return nil
		}}),
		base.NewField(base.FieldConfig{Label: "Which model?", Control: model}),
		base.NewField(base.FieldConfig{Label: "Which tools may it use?", Control: tools}),
		base.NewField(base.FieldConfig{Label: "Stream the answer?", Control: stream}),
	}
	form := &sessionForm{theme: kit.NewThemeOwner(kit.Theme{})}
	form.view = kit.NewForm(kit.FormConfig{Behavior: base.FormConfig{Title: "New session", Gap: 1, Keys: base.DefaultFormKeys(), Fields: fields, Submit: func(base.SubmissionID) (scene.ActionState, error) {
		*into = &answers{name: name.Text(), model: model.Value(), tools: tools.Taken(), stream: stream.Value()}
		if form.done != nil {
			form.done()
		}
		return scene.Applied, nil
	}}, Scope: form.theme.Scope(), Hints: []keymap.Action{base.FocusNext, base.Submit, base.Cancel}})
	return form
}

// The textual and visual flows submit the same field owners and validation tuple.
func askInWords(form *sessionForm, in io.Reader, out io.Writer) error {
	prompter, err := kit.NewPrompter(kit.PrompterConfig{Input: in, Output: out})
	if err != nil {
		return err
	}
	_, err = prompter.Ask(form.view.Controller())
	return err
}

func dress(runtime *program.Runtime, form *sessionForm) scene.Element {
	form.done = runtime.Quit
	environment := runtime.Environment()
	form.theme.Set(kit.Suited(environment.Ground(), environment.Locale()))
	return scene.NewGroup(scene.GroupConfig{
		Overlay: true,
		Element: scene.ElementConfig{Handle: formnav.Quit(runtime.Quit)},
		Items:   []scene.Item{{Element: form.view.Element()}},
	}).Element()
}

func report(got *answers) {
	if got == nil {
		fmt.Println("nothing was asked for")
		return
	}
	fmt.Printf("session %q, model %q, tools %v, streaming %v\n",
		got.name, got.model, got.tools, got.stream)
}
