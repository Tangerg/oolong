package kit

import (
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Spinner is a glyph that changes with every [Spinner.Tick], and a label. The caller
// decides when time passes, so that an idle interface does not wake up.
type Spinner struct {
	Theme Theme
	Label string

	frame int
}

const spinnerLabelGap = 1

func (s *Spinner) Tick() { s.frame++ }

func (s *Spinner) HeightForWidth(int) int { return 1 }

func (s *Spinner) Draw(v grid.View) {
	w, h := v.Size()
	if w <= 0 || h <= 0 {
		return
	}
	s.line().Truncate(w, s.Theme.Glyphs.Ellipsis).Draw(v, 0, 0)
}

func (s *Spinner) line() text.Line {
	var line text.Line
	if glyph := s.glyph(); glyph != "" {
		line = append(line, text.Of(glyph, s.Theme.Accent)...)
		if s.Label != "" {
			line = append(line, text.Of(strings.Repeat(" ", spinnerLabelGap), s.Theme.Accent)...)
		}
	}
	return append(line, text.Of(s.Label, s.Theme.Muted)...)
}

func (s *Spinner) glyph() string {
	cycle, frames := s.Theme.Glyphs.Spinner, 0
	for range text.Clusters(cycle) {
		frames++
	}
	if frames == 0 {
		return ""
	}
	left := ((s.frame % frames) + frames) % frames
	for _, glyph := range text.Clusters(cycle) {
		if left == 0 {
			return glyph
		}
		left--
	}
	return ""
}

// Scrollbar shows which part of some content is visible. It does not react to the mouse.
type Scrollbar struct {
	// Total is the number of rows of content, Window how many of them are visible, and
	// Offset how many are above those.
	Total, Window, Offset int
	Theme                 Theme
}

// Needed reports whether the content is taller than the window.
func (s Scrollbar) Needed() bool { return s.Total > s.Window && s.Window > 0 }

func (s Scrollbar) Draw(v grid.View) {
	_, h := v.Size()
	visible := v.Visible()
	if visible.Empty() {
		return
	}
	top, size := s.thumb(h)
	for y := visible.Min.Y; y < visible.Max.Y; y++ {
		glyph, style := s.Theme.Glyphs.ScrollTrack.value, s.Theme.Subtle
		if y >= top && y < layout.Sum(top, size) {
			glyph, style = s.Theme.Glyphs.ScrollThumb.value, s.Theme.Muted
		}
		if glyph != "" {
			v.Text(0, y, glyph, style)
		}
	}
}

// thumb returns the first row and the height of the thumb, or zeros if no bar is needed.
func (s Scrollbar) thumb(height int) (top, size int) {
	if !s.Needed() {
		return 0, 0
	}
	size = max(layout.Scale(height, s.Window, s.Total), 1)
	if scrollable, span := s.Total-s.Window, height-size; scrollable > 0 && span > 0 {
		top = layout.Scale(span, s.Offset, scrollable)
	}
	return top, size
}
