package kit_test

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/layout"
)

// lineField asks for one line of text. A nil check accepts any.
func lineField(label, initial string, check func(value string) error) (*base.Field, *base.Editor) {
	editor := base.NewEditor(base.EditorConfig{Initial: initial, SingleLine: true})
	config := base.FieldConfig{Label: label, Control: editor}
	if check != nil {
		config.Check = func() error { return check(editor.Text()) }
	}
	return base.NewField(config), editor
}

func yesOrNo(owner *base.Value[bool]) *base.Select[bool] {
	return base.NewSelect(base.SelectConfig[bool]{Axis: layout.Across, Items: base.YesNo("yes", "no"), Owner: owner})
}

func formOf(fields ...*base.Field) *base.Form {
	return base.NewForm(base.FormConfig{Fields: fields})
}
