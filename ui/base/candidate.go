package base

import (
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Candidate is one choice of a [Completion], a palette or a [Picker].
type Candidate struct {
	Text string
	// Label is what is shown. If it is empty, Text is.
	Label  string
	Detail string
	// LabelMatches and DetailMatches are byte offsets in DisplayLabel and Detail.
	LabelMatches, DetailMatches []int
}

// WithPrefix puts prefix before the label and moves the matches with it. Text stays the
// same.
func (c Candidate) WithPrefix(prefix string) Candidate {
	c = c.snapshot()
	c.Label = prefix + c.DisplayLabel()
	for i := range c.LabelMatches {
		c.LabelMatches[i] += len(prefix)
	}
	return c
}

// DisplayLabel returns Label, or Text if Label is empty.
func (c Candidate) DisplayLabel() string {
	if c.Label != "" {
		return c.Label
	}
	return c.Text
}

// Width returns how many columns [PaintCandidate] needs.
func (c Candidate) Width() int {
	width := text.Width(c.DisplayLabel())
	if c.Detail != "" {
		width = layout.Sum(width, detailGap, text.Width(c.Detail))
	}
	return width
}

const detailGap = 2

// PaintCandidate draws the label and, if there is room, the detail at the right edge. A
// [Completion] uses it, and it can be the Row of a [List] of candidates, whose pattern
// then decides what is highlighted.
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

func (c Candidate) snapshot() Candidate {
	c.LabelMatches = slices.Clone(c.LabelMatches)
	c.DetailMatches = slices.Clone(c.DetailMatches)
	return c
}

// ownCandidates copies the text as well, which is often a small part of a long string.
func ownCandidates(dst, src []Candidate) []Candidate {
	items := own(dst, src)
	for i, item := range items {
		item = item.snapshot()
		item.Text, item.Label, item.Detail = strings.Clone(item.Text), strings.Clone(item.Label), strings.Clone(item.Detail)
		items[i] = item
	}
	return items
}
