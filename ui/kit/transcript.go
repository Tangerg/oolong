package kit

import (
	"image"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

// TranscriptConfig configures one base reading controller and the appearance of its existing scene element.
type TranscriptConfig struct {
	Behavior base.TranscriptConfig
	Scope    *ThemeScope
}

// Transcript contributes appearance to one base controller. Reading, selection,
// retention and publication are owned by that controller, including when a caller
// supplies a different skin for its element.
// A Transcript must not be copied after first use: its controller retains this appearance.
type Transcript struct {
	_          identity.NoCopy
	controller *base.Transcript
	appearance *appearance
}

// NewTranscript fills the base controller's paint slot before attachment. It
// panics for a Behavior [base.TranscriptConfig.Validate] refuses or an unowned
// [ThemeScope].
func NewTranscript(cfg TranscriptConfig) *Transcript {
	t := &Transcript{
		controller: base.NewTranscript(cfg.Behavior),
		appearance: newAppearance(cfg.Scope),
	}
	element := t.controller.Element()
	t.appearance.bind(element)
	element.SetPaint(func(frame scene.Frame) { t.Draw(frame) })
	return t
}

func (t *Transcript) Controller() *base.Transcript {
	return t.controller
}

func (t *Transcript) Element() scene.Element {
	return t.controller.Element()
}

// Draw paints the transcript and returns the window it staged, as [Box.Draw] returns
// its interior. A paint slot that decorates the transcript — a marker beside the
// current item, a placeholder while it is empty — draws over those rows instead of
// staging a second window, which the frame forbids, or repainting selection and
// matches itself.
func (t *Transcript) Draw(frame scene.Frame) base.TranscriptView {
	window := t.controller.StageWindow(frame)
	if window.Pinned.Rows > 0 {
		t.drawHeader(window, frame.View)
		if !window.Header.Empty() {
			t.mark(frame.View.Sub(window.Header), window.HeaderFrom, window.Content)
		}
	}
	window.Content.Draw(window.Body, window.BodyFrom)
	t.mark(window.Body, window.BodyFrom, window.Content)
	return window
}

func (t *Transcript) drawHeader(window base.TranscriptView, view grid.View) {
	theme := t.appearance.theme
	window.Content.Draw(view.Sub(window.Header), window.HeaderFrom)
	visible := window.Header.Intersect(view.Visible())
	restyle(view, visible, theme.Surface)
	view.Fade(visible, 1-window.Pinned.Fade)
	headerRows := window.Pinned.Visible()
	if window.Pinned.Rows > headerRows {
		text.Of(theme.Glyphs.Rule, theme.Divider).Tile(view, headerRows)
	}
}

func (t *Transcript) mark(view grid.View, from int, content base.TranscriptLayout) {
	visible := view.Visible()
	if visible.Empty() {
		return
	}
	theme := t.appearance.theme
	first, end := layout.Sum(from, visible.Min.Y), layout.Sum(from, visible.Max.Y)
	origin := image.Pt(0, from)
	if rects, err := t.controller.Selection().RectsIn(content, first, end); err == nil {
		for _, rect := range rects {
			restyle(view, rect.Sub(origin).Intersect(visible), theme.Selection)
		}
	}
	current := t.controller.CurrentMatch(content)
	for index, rect := range t.controller.MatchesIn(content, first, end) {
		style := theme.Selection
		if index == current {
			style = theme.Accent
		}
		restyle(view, rect.Sub(origin).Intersect(visible), style)
	}
}

// restyle merges style over every cell of area; a zero style leaves them alone.
func restyle(view grid.View, area image.Rectangle, style grid.Style) {
	if style == (grid.Style{}) {
		return
	}
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			view.MergeStyle(x, y, style)
		}
	}
}
