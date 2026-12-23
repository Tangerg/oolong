package kit

import (
	"image"
	"strconv"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/identity"
	"github.com/Tangerg/oolong/ui/internal/setting"
)

// Slider is the polished one-row appearance of a [base.Slider].
//
// Its base controller owns the value and every interaction. This layer formats
// the label and value, paints the track, and stages exactly the rectangle it painted
// so pointer routing and appearance cannot disagree.
// A Slider must not be copied after first use: its controller retains this appearance.
type Slider struct {
	_          identity.NoCopy
	appearance *appearance
	format     func(int) string

	controller *base.Slider
}

type SliderConfig struct {
	// Behavior is drawn with the theme, so its Look must be nil.
	Behavior base.SliderConfig
	Scope    *ThemeScope
	// Format turns the value into its right-hand label. Nil uses strconv.Itoa; an
	// empty result reserves no room for a label. A label that cannot fit in full is
	// omitted, because clipped digits can read as another value. Format runs during
	// drawing and must be an observationally pure projection.
	Format func(int) string
}

// NewSlider constructs the kit appearance and its sole base controller.
// It panics when its base configuration is invalid or has a look.
func NewSlider(config SliderConfig) *Slider {
	look := newAppearance(config.Scope)
	requireSkinOwned("slider Behavior.Look", config.Behavior.Look == nil)
	behavior := config.Behavior
	behavior.Look = look
	slider := &Slider{controller: base.NewSlider(behavior), appearance: look, format: config.Format}
	slider.controller.Element().SetPaint(slider.Draw)
	slider.appearance.bind(slider.Element())
	return slider
}

func (s *Slider) Controller() *base.Slider {
	return s.controller
}

func (s *Slider) HeightForWidth(width int) int { return s.controller.HeightForWidth(width) }

func (s *Slider) Draw(frame scene.Frame) { s.controller.DrawTrack(frame, s.paint) }

// paint draws the slider's row and returns where its track is.
func (s *Slider) paint(frame scene.Frame) (track image.Rectangle) {
	width, height := frame.Size()
	if width <= 0 || height <= 0 {
		return image.Rectangle{}
	}
	value := s.formatValue(s.controller.Value())
	boxes := layoutMeter(width, text.Width(s.controller.Label()), text.Width(value))
	theme := s.appearance.theme
	if label := s.controller.Label(); label != "" {
		Label{Text: label, Style: theme.Muted, Ellipsis: theme.Glyphs.Ellipsis}.
			Draw(frame.Sub(boxes.label).View)
	}
	if value != "" {
		Label{Text: value, Style: theme.Muted, Align: layout.End, Ellipsis: theme.Glyphs.Ellipsis}.
			Draw(frame.Sub(boxes.value).View)
	}
	s.track(frame.Sub(boxes.track).View)
	return boxes.track
}

func (s *Slider) track(view grid.View) {
	width, _ := view.Size()
	if width <= 0 {
		return
	}
	position := s.controller.Position(width)
	visible := view.Visible()
	if visible.Min.Y != 0 || visible.Empty() {
		return
	}
	theme := s.appearance.theme
	for x := visible.Min.X; x < visible.Max.X; x++ {
		glyph, style := theme.Glyphs.SliderTrack, theme.Subtle
		if x < position {
			style = theme.Accent
		}
		if x == position {
			glyph, style = theme.Glyphs.SliderThumb, theme.Accent
			if s.Element().Focused() {
				style = style.Merge(theme.Selection)
			}
		}
		view.Text(x, 0, glyph.value, style)
	}
}

func (s *Slider) formatValue(value int) string {
	if s.format != nil {
		return s.format(value)
	}
	return strconv.Itoa(value)
}

func (s *Slider) Element() scene.Element {
	return s.controller.Element()
}

func (s *Slider) Format() func(int) string { return s.format }

// SetFormat panics with scene.ErrBusy outside owner mutation: retained
// presentation must stay stable during observation and frame preparation.
func (s *Slider) SetFormat(value func(int) string) {
	setting.Replace(s.Element(), &s.format, value)
}
