package grid

import (
	"image"
	"strings"

	"github.com/Tangerg/oolong/ui/core/internal/grapheme"
	"github.com/Tangerg/oolong/ui/core/layout"
)

// View draws into a rectangle of a surface. Nothing is drawn outside its clip, except
// that an atom is never split: overwriting one column clears the whole atom.
//
// A view of a canvas, and every subview, expires with its frame or callback. A view
// from [Surface.View] lasts as long as the surface. The zero value draws nothing.
type View struct {
	surface *Surface
	scope   *viewScope
	origin  image.Point
	// size is the whole layout box, which the clip may show only in part.
	size image.Point
	// clip is in surface coordinates.
	clip image.Rectangle
	// cursor is shared by all views of a frame, and nil without a terminal cursor.
	cursor *Cursor
}

// The surface may have shrunk since the view was made.
func (v View) clipped() image.Rectangle {
	if v.surface == nil {
		return image.Rectangle{}
	}
	return v.clip.Intersect(v.surface.Bounds())
}

func (v View) clippedRect(local image.Rectangle) image.Rectangle {
	return v.clipped().Intersect(translateRect(local, v.origin))
}

func (v View) Size() (w, h int) { return v.size.X, v.size.Y }

func (v View) Bounds() image.Rectangle { return image.Rectangle{Max: v.size} }

// Visible is the part inside the clip, in the view's own coordinates.
func (v View) Visible() image.Rectangle {
	if v.surface == nil {
		return image.Rectangle{}
	}
	return untranslateRect(v.clipped(), v.origin)
}

func (v View) Empty() bool { return v.clipped().Empty() }

// Sub returns a view onto r, given in v's coordinates and clipped to v.
func (v View) Sub(r image.Rectangle) View {
	if v.surface == nil {
		return View{}
	}
	return View{
		surface: v.surface,
		scope:   v.scope,
		origin:  translatePoint(v.origin, r.Min),
		size:    rectangleSize(r),
		clip:    v.clippedRect(r),
		cursor:  v.cursor,
	}
}

// Subs is [View.Sub] for several rectangles.
func (v View) Subs(rects []image.Rectangle) []View {
	views := make([]View, len(rects))
	for i, r := range rects {
		views[i] = v.Sub(r)
	}
	return views
}

// PlaceCursor puts the terminal's cursor at (x, y). A position outside the clip is
// ignored, and a frame that places no cursor hides it. An unknown shape panics.
func (v View) PlaceCursor(x, y int, style CursorStyle) {
	v.scope.requireWritable()
	style = style.normalized()
	if v.cursor == nil {
		return
	}
	p := translatePoint(image.Pt(x, y), v.origin)
	if !p.In(v.clipped()) {
		return
	}
	*v.cursor = Cursor{Visible: true, Pos: p, Style: style}
}

// CellAt returns a copy of the cell at (x, y). ok is false outside the clip.
func (v View) CellAt(x, y int) (Cell, bool) {
	p := translatePoint(image.Pt(x, y), v.origin)
	if !p.In(v.clipped()) {
		return Cell{}, false
	}
	return v.surface.row(p.Y).cell(p.X), true
}

// MergeStyle merges style into the atom whose head is at (x, y), and reports whether
// there is one inside the clip.
func (v View) MergeStyle(x, y int, style Style) bool {
	v.scope.requireWritable()
	p := translatePoint(image.Pt(x, y), v.origin)
	if !p.In(v.clipped()) {
		return false
	}
	cell := &v.surface.row(p.Y)[p.X]
	if cell.span < 0 {
		return false
	}
	cell.Style = cell.Style.Merge(style)
	return true
}

func (v View) Ground() Ground {
	if v.surface == nil {
		return Ground{}
	}
	return v.surface.Ground()
}

// Blend mixes over into the foreground and background of r. Colors that the terminal
// did not report stay as they are. NaN opacity panics.
func (v View) Blend(r image.Rectangle, over Color, opacity float64) {
	v.scope.requireWritable()
	opacity = normalizedOpacity(opacity)
	if over.Default() || opacity <= 0 {
		return
	}
	area := v.clippedRect(r)
	if area.Empty() {
		return
	}
	ground := v.surface.ground
	v.surface.restyle(area, func(current *Style) {
		style := ground.Resolve(*current)
		current.FG = style.FG.mix(over, opacity)
		current.BG = style.BG.mix(over, opacity)
	})
}

// Fade mixes each foreground in r into its own background: 0 changes nothing, and 1
// hides the text. Colors that the terminal did not report stay as they are. A NaN
// amount panics.
func (v View) Fade(r image.Rectangle, amount float64) {
	v.scope.requireWritable()
	amount = normalizedOpacity(amount)
	if amount <= 0 {
		return
	}
	area := v.clippedRect(r)
	if area.Empty() {
		return
	}
	ground := v.surface.ground
	v.surface.restyle(area, func(current *Style) {
		style := ground.Resolve(*current)
		current.FG = style.FG.mix(style.BG, amount)
	})
}

func (v View) Fill(r image.Rectangle, style Style) {
	v.scope.requireWritable()
	area := v.clippedRect(r)
	if area.Empty() {
		return
	}
	for y := area.Min.Y; y < area.Max.Y; y++ {
		v.surface.row(y).fill(area.Min.X, area.Max.X, style)
	}
}

// Text draws s at (x, y) and returns how many columns it takes, counting those
// outside the clip. A cluster that crosses an edge of the clip leaves blanks. A
// zero-width cluster joins the atom to its left, and the result includes any change
// of that atom's width.
func (v View) Text(x, y int, s string, style Style) int {
	v.scope.requireWritable()
	if v.surface == nil {
		return 0
	}
	clip := v.clipped()
	p := translatePoint(image.Pt(x, y), v.origin)
	visible := p.Y >= clip.Min.Y && p.Y < clip.Max.Y

	cx := p.X
	advanced := 0
	clusters := grapheme.New(s)
	for clusters.Next() {
		cluster := clusters.Value()
		w := ClusterWidth(cluster)
		if w == 0 && control(cluster) {
			continue
		}
		if w == 0 {
			delta := v.combine(cx, p.Y, cluster)
			cx = layout.Translate(cx, delta)
			advanced = layout.Translate(advanced, delta)
			continue
		}
		end := layout.Translate(cx, w)
		advanced = layout.Translate(advanced, w)
		switch {
		case !visible || end <= clip.Min.X || cx >= clip.Max.X:
			// Not drawn, but its columns still count.
		case cx < clip.Min.X || end > clip.Max.X:
			v.surface.row(p.Y).fill(max(cx, clip.Min.X), min(end, clip.Max.X), style)
		default:
			v.surface.row(p.Y).writeAtom(cx, w, Cell{content: v.surface.ownCluster(cx, p.Y, cluster), Style: style})
		}
		cx = end
	}
	return advanced
}

// ownCluster returns text that the cell may keep, since cluster can be a small slice
// of a large string. A single rune comes from the package's own table, and an
// unchanged cell shares the copy on display. A capture copies its text when it
// freezes a row.
func (s *Surface) ownCluster(x, y int, cluster string) string {
	if s.capture != nil {
		return cluster
	}
	if owned, ok := runeText(cluster); ok {
		return owned
	}
	if s.shown != nil {
		if shown, ok := s.shown.CellAt(x, y); ok && shown.content == cluster {
			return shown.content
		}
	}
	return strings.Clone(cluster)
}

func (s *Surface) ownLink(x, y int, target string) string {
	if s.capture != nil {
		return s.capture.ownLink(target)
	}
	if s.shown != nil {
		if shown, ok := s.shown.CellAt(x, y); ok && shown.Link == target {
			return shown.Link
		}
	}
	return strings.Clone(target)
}

func (v View) combine(cx, y int, cluster string) int {
	row := v.surface.row(y)
	if cx <= 0 || cx > len(row) {
		return 0
	}
	head := row.head(cx - 1)
	prev := row[head]
	base := prev.content
	if base == "" {
		// A mark on a blank cell joins a space.
		base = " "
	}
	if !v.surface.capture.reserve(int64(len(base)) + int64(len(cluster))) {
		return 0
	}
	combined := prev
	combined.content = base + cluster
	width := graphemeWidth(combined.content)
	delta := width - prev.Width()
	clip := v.clipped()
	if !image.Pt(head, y).In(clip) {
		return delta
	}
	end := layout.Translate(head, width)
	if end > clip.Max.X {
		row.fill(head, clip.Max.X, combined.Style)
	} else {
		row.writeAtom(head, width, combined)
	}
	return delta
}

// Link sets target on the atoms whose heads are in the w columns from (x, y). See
// [LinkTarget] for the targets it accepts.
func (v View) Link(x, y, w int, target string) {
	v.scope.requireWritable()
	clip := v.clipped()
	at := translatePoint(image.Pt(x, y), v.origin)
	if at.Y < clip.Min.Y || at.Y >= clip.Max.Y {
		return
	}
	row := v.surface.row(at.Y)
	to := min(layout.Translate(at.X, w), clip.Max.X)
	from := row.firstHead(max(at.X, clip.Min.X), to)
	if from == to {
		return
	}
	target = v.surface.ownLink(from, at.Y, LinkTarget(target))
	for x := from; x < to; x += row[x].Width() {
		row[x].Link = target
	}
}

// Paint adds r to the frame's native regions. A later region covers an earlier one,
// and text stays above both. As long as the cells and regions stay the same, nothing
// is painted again, unless a region's id is zero. A region that is not entirely
// inside the clip is dropped, because native content cannot be cropped.
func (v View) Paint(r image.Rectangle, id uint64, by Painter) {
	v.scope.requireWritable()
	if v.surface == nil || by == nil || r.Empty() {
		return
	}
	area := translateRect(r, v.origin)
	if store := v.surface.capture; store != nil {
		// A capture draws a window of rows at a time, and a region may fit in none of them.
		if area.Overlaps(v.clipped()) {
			store.nativePaint = true
		}
		return
	}
	if !area.In(v.clipped()) {
		return
	}
	v.surface.paints = append(v.surface.paints, painted{rect: area, id: id, by: by})
}
