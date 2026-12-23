package base

import (
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Candidate is one thing to choose by what it reads as: a completion for a token, a
// command from [Commands], or a match a [Picker] found.
type Candidate struct {
	Text string
	// Label is the row as shown. Empty shows Text, which is the common case: what is
	// offered and what it inserts are usually the same thing.
	Label  string
	Detail string
	// LabelMatches and DetailMatches are byte offsets in DisplayLabel
	// and Detail respectively, independent of spacing and alignment.
	LabelMatches, DetailMatches []int
}

// WithPrefix decorates the displayed label without changing the inserted text.
// Highlight offsets follow the original fields, including multibyte labels.
func (c Candidate) WithPrefix(prefix string) Candidate {
	c = c.snapshot()
	c.Label = prefix + c.DisplayLabel()
	for i := range c.LabelMatches {
		c.LabelMatches[i] += len(prefix)
	}
	return c
}

// DisplayLabel is what the candidate reads as.
func (c Candidate) DisplayLabel() string {
	if c.Label != "" {
		return c.Label
	}
	return c.Text
}

// Width is how many columns [PaintCandidate] needs to show a candidate whole.
func (c Candidate) Width() int {
	width := text.Width(c.DisplayLabel())
	if c.Detail != "" {
		width = layout.Sum(width, detailGap, text.Width(c.Detail))
	}
	return width
}

// detailGap is the least space between a label and the detail after it.
const detailGap = 2

// PaintCandidate draws the label of a candidate and, in the room that leaves, its
// detail at the right edge. What was matched is picked out in both. It is how a
// [Completion] draws its rows, and the Row for a [List] of candidates, where a pattern
// in force says what was matched instead of the candidate.
func PaintCandidate(view RowView, row Row[Candidate]) {
	candidate, style := row.Item, view.Band(row.Selected)
	label, matched := candidate.DisplayLabel(), candidate.LabelMatches
	if len(row.Match.At) != 0 {
		label, matched = row.Text, row.Match.At
	}
	width, _ := view.Size()
	room := layout.Remaining(width, view.label(0, label, matched, style), detailGap)
	if room == 0 || candidate.Detail == "" {
		return
	}
	detail := text.Highlight(candidate.Detail, candidate.DetailMatches, style.Merge(view.Look.Subtle), style.Merge(view.Look.Accent)).
		Truncate(room, view.Look.Ellipsis)
	detail.Draw(view.View, width-detail.Width(), 0)
}

// snapshot leaves the caller nothing to change in what the candidate came from.
func (c Candidate) snapshot() Candidate {
	c.LabelMatches = slices.Clone(c.LabelMatches)
	c.DetailMatches = slices.Clone(c.DetailMatches)
	return c
}

// ownCandidates copies candidates with their text, which is often cut out of a much
// longer one.
func ownCandidates(dst, src []Candidate) []Candidate {
	items := own(dst, src)
	for i, item := range items {
		item = item.snapshot()
		item.Text, item.Label, item.Detail = strings.Clone(item.Text), strings.Clone(item.Label), strings.Clone(item.Detail)
		items[i] = item
	}
	return items
}
