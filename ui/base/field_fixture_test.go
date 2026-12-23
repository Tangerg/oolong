package base_test

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
)

type observedControl struct {
	element scene.Element
	focused bool
	handled int
}

func newObservedControl() *observedControl {
	c := &observedControl{}
	c.element = scene.NewElement(scene.ElementConfig{
		Measure:      func(layout.Axis, int) int { return 1 },
		Focusable:    func() bool { return true },
		FocusChanged: func(has bool) { c.focused = has },
		Handle: func(scene.Event) scene.EventResult {
			c.handled++
			return scene.EventResult{Consumed: true}
		},
	})
	return c
}

func (c *observedControl) Element() scene.Element { return c.element }
func (*observedControl) Revision() uint64         { return 0 }

func fieldOf(control base.Control) *base.Field {
	return base.NewField(base.FieldConfig{Control: control})
}

func yesOrNo(yes, no string) *base.Select[bool] {
	return base.NewSelect(base.SelectConfig[bool]{Axis: layout.Across, Items: base.YesNo(yes, no)})
}

func questionField() *base.Field { return fieldOf(yesOrNo("yes", "no")) }

func lineField(label, initial string, check func(value string) error) (*base.Field, *base.Editor) {
	editor := base.NewEditor(base.EditorConfig{Initial: initial, SingleLine: true})
	config := base.FieldConfig{Label: label, Control: editor}
	if check != nil {
		config.Check = func() error { return check(editor.Text()) }
	}
	return base.NewField(config), editor
}

func required(problem error) func(value string) error {
	return func(value string) error {
		if value == "" {
			return problem
		}
		return nil
	}
}
