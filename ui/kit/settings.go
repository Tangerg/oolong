package kit

import (
	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/identity"
	"github.com/Tangerg/oolong/ui/internal/setting"
)

// Settings dresses a [base.List] of application-owned values as two columns: what a
// value is called, and what it is now.
//
// Both are projections, so this component can display any setting without naming a
// product schema or storing a second copy of it. The value column is fitted to its
// widest cell and the label receives the remaining width.
// Settings must not be copied after first use: its controller retains this appearance.
type Settings[T any] struct {
	_          identity.NoCopy
	appearance *appearance
	value      func(T) string
	valueWidth int

	controller *base.List[T]
}

type SettingsConfig[T any] struct {
	// Behavior lists the values: Text is the label of one and Act changes it, for
	// [base.Decrease], [base.Increase] and [base.Activate] with the keys used here. Nil
	// Keys uses [base.DefaultSettingsKeys], and nil Actions offers automation the two
	// adjustments. The skin draws the rows, so Row and Look must be nil.
	Behavior base.ListConfig[T]
	Scope    *ThemeScope
	// Value projects the right column. Nil leaves it empty. It runs during measurement
	// and drawing and must be observationally pure.
	Value func(T) string
	// ValueWidth caps the right column. Zero leaves it uncapped.
	ValueWidth int
}

// NewSettings panics for negative ValueWidth, a row painter or a look in Behavior, or
// two items that share a key.
func NewSettings[T any](config SettingsConfig[T]) *Settings[T] {
	look := newAppearance(config.Scope)
	requireSkinOwned("settings Behavior.Row", config.Behavior.Row == nil)
	requireSkinOwned("settings Behavior.Look", config.Behavior.Look == nil)
	config.Behavior.Look = look
	if config.Behavior.Keys == nil {
		config.Behavior.Keys = base.DefaultSettingsKeys()
	}
	if config.Behavior.Actions == nil {
		config.Behavior.Actions = []base.RowAction{
			{ID: scene.ActionIncrement, Label: "Increase value", Action: base.Increase},
			{ID: scene.ActionDecrement, Label: "Decrease value", Action: base.Decrease},
		}
	}
	settings := &Settings[T]{appearance: look, controller: base.NewList(config.Behavior), value: config.Value}
	settings.SetValueWidth(config.ValueWidth)
	settings.Element().SetPaint(settings.Draw)
	settings.appearance.bind(settings.Element())
	return settings
}

func (s *Settings[T]) Controller() *base.List[T] { return s.controller }

func (s *Settings[T]) HeightForWidth(width int) int {
	return s.controller.HeightForWidth(width)
}

func (s *Settings[T]) Draw(frame scene.Frame) {
	width, _ := frame.Size()
	columns := s.table().Layout(width)
	s.controller.DrawRows(frame, func(view base.RowView, row base.Row[T]) {
		columns.Cells(view.View, row.At, view.Band(row.Selected))
	})
}

func (s *Settings[T]) table() Table {
	theme := s.appearance.theme
	return Table{
		Theme: *theme,
		Columns: []Column{
			{Size: layout.Flex(1).AtLeast(1)},
			{Align: layout.End, Size: layout.Measured(0, s.valueWidth)},
		},
		Rows: s.controller.Shown(),
		Cell: func(at, column int) Cell {
			if column == 0 {
				row, _ := s.controller.RowAt(at)
				return LabelCell(Label{Text: row.Text, Ellipsis: theme.Glyphs.Ellipsis})
			}
			item, _ := s.controller.At(at)
			return LabelCell(Label{
				Text: s.reads(item), Style: theme.Accent,
				Align: layout.End, Ellipsis: theme.Glyphs.Ellipsis,
			})
		},
	}
}

func (s *Settings[T]) reads(item T) string {
	if s.value == nil {
		return ""
	}
	return s.value(item)
}

func (s *Settings[T]) Element() scene.Element { return s.controller.Element() }

func (s *Settings[T]) Value() func(T) string { return s.value }

// SetValue panics with scene.ErrBusy outside owner mutation: retained
// presentation must stay stable during observation and frame preparation.
func (s *Settings[T]) SetValue(value func(T) string) {
	setting.Replace(s.Element(), &s.value, value)
}

func (s *Settings[T]) ValueWidth() int { return s.valueWidth }

// SetValueWidth panics for a negative width or with scene.ErrBusy outside
// owner mutation, before the retained presentation can change.
func (s *Settings[T]) SetValueWidth(value int) {
	if value < 0 {
		panic("kit: ValueWidth must be non-negative")
	}
	setting.Assign(s.Element(), &s.valueWidth, value)
}
