package base

import (
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/text"
)

type editHistoryPolicy uint8

const (
	recordEdit editHistoryPolicy = iota
	coalesceEdit
	discardEdits
)

// Ranges already address ordered document bytes. Only the public Replace
// boundary expands arbitrary offsets: a yank must keep its own bytes even
// when they join an adjacent grapheme.
type editReplacement struct {
	start, end Caret
	text       string
	history    editHistoryPolicy
	whole      bool
	marks      []elementMark
}

// Text, marks and history settle before the view callback, which may only settle
// its local interaction state. Publication is last so a subscriber's newer edit
// cannot be overwritten by unfinished work from this transaction.
func (s *EditSession) replace(view *Editor, replacement editReplacement, settleView func(Caret, bool)) {
	s.requireMutable()
	s.ensure()
	start, end := replacement.start, replacement.end
	if replacement.whole {
		start, end = Caret{}, s.end()
	}
	value := s.canonicalText(replacement.text)
	var changed bool
	var previous string
	if replacement.whole {
		previous = s.Text()
		changed = value != previous || !slices.Equal(s.marks, replacement.marks)
	} else {
		changed = len(replacement.marks) != 0 || s.replacementChanges(start, end, value)
	}
	var next editBuffer
	var change ChangeMap
	var caret Caret
	if changed {
		next, change, caret = replacingBuffer(s.editBuffer, start, end, value, replacement.marks)
		if len(replacement.marks) > 0 && !s.admitElements(next) {
			return
		}
	}
	if view != nil {
		// Only a coalesced edit that changes text continues the interaction; a
		// handled no-op ends it like every other no-op path.
		view.prepareEdit(replacement.history == coalesceEdit && changed)
	}
	s.prepareHistory(view, replacement.history, changed)
	if !changed {
		if settleView != nil {
			settleView(end, false)
		}
		if replacement.history == discardEdits {
			invalidateViews(s.views.Live())
		}
		return
	}
	if replacement.whole {
		// A whole replacement has no edit location. Keep unchanged edges stable for peer views.
		change.Start = commonRunePrefix(previous, value)
		change.OldEnd, change.NewEnd = commonRuneSuffixStarts(previous, value, change.Start)
	}
	before := s.lines
	s.editBuffer = next
	if settleView != nil {
		settleView(caret, true)
	}
	s.commit(view, before, change, replacement.history != discardEdits)
}

func (s *EditSession) admitElements(next editBuffer) bool {
	if s.acceptElements == nil {
		return true
	}
	s.checking = true
	defer func() { s.checking = false }()
	return s.acceptElements(EditContent{owner: s.elementOwner, value: strings.Join(next.lines, "\n"), marks: slices.Clone(next.marks)})
}

// Equal text can still replace an atomic identity; an empty insertion cannot.
func (s *EditSession) replacementChanges(start, end Caret, value string) bool {
	if s.textBetween(start, end) != value {
		return true
	}
	if start == end && value == "" {
		return false
	}
	from, to := s.offsetOf(start), s.offsetOf(end)
	for _, mark := range s.marks {
		if from < mark.End && to > mark.Start {
			return true
		}
	}
	return false
}

func replacingBuffer(s editBuffer, start, end Caret, value string, insert []elementMark) (editBuffer, ChangeMap, Caret) {
	s.marks = slices.Clone(s.marks)
	before := s.lines
	edit := text.Edit{Start: s.offsetOf(start), End: s.offsetOf(end), Text: value}
	// Inserting at the boundary or consuming the separator revokes its ownership,
	// even when another space subsequently occupies the same offset.
	for i, m := range s.marks {
		if m.End == edit.Start {
			s.marks[i].Kind.space = false
		}
	}
	s.marks = edit.Shift(s.marks, s.byteLength())
	change := ChangeMap{Start: edit.Start, OldEnd: edit.End, NewEnd: edit.Start + len(value)}

	last := start.Line + strings.Count(value, "\n")
	lines := make([]string, len(before)+last-end.Line)
	copy(lines, before[:start.Line])
	tail := before[end.Line][end.Byte:]
	line := start.Line
	for part := range strings.SplitSeq(value, "\n") {
		var prefix, suffix string
		if line == start.Line {
			prefix = before[start.Line][:start.Byte]
		}
		if line == last {
			suffix = tail
		}
		lines[line] = ownedEditLine(prefix, part, suffix)
		line++
	}
	copy(lines[last+1:], before[end.Line+1:])
	s.lines = lines
	caret := Caret{Line: last, Byte: len(lines[last]) - len(tail)}
	if len(insert) > 0 {
		where, _ := slices.BinarySearchFunc(s.marks, insert[0], func(a, b elementMark) int { return a.Start - b.Start })
		s.marks = slices.Insert(s.marks, where, insert...)
	}
	s.settleMarks()
	return s, change, caret
}

func (s *EditSession) setPolicy(view *Editor, singleLine bool, mask string) {
	s.requireMutable()
	requireMaskable(mask)
	if s.singleLine == singleLine && s.mask == mask {
		return
	}
	entering := !s.oneLine() && (singleLine || mask != "")
	s.singleLine, s.mask = singleLine, strings.Clone(mask)
	if entering {
		// Clearing history also prevents a later undo from restoring old line breaks.
		s.history.clear()
		if len(s.lines) > 1 {
			before := s.lines
			at := offsetInLines(before, view.caret)
			flattened := text.SingleLine(s.Text())
			s.lines = []string{flattened}
			s.settleMarks()
			view.endTyping()
			view.finishReplacement(s.caretAt(at), true)
			s.commit(view, before, ChangeMap{OldEnd: len(flattened), NewEnd: len(flattened)}, false)
			return
		}
	}
	views := s.views.Live()
	for _, current := range views {
		current.policyChanged()
	}
	invalidateViews(views)
}

func (s *EditSession) insertElement(view *Editor, start, end Caret, spec ElementSpec, settleView func(Caret, bool)) Element {
	body := elementBody(spec.Text)
	if body == "" {
		return Element{}
	}
	s.requireMutable()
	s.ensure()
	lead := ""
	if s.joinsWhatPrecedes(start, body) {
		lead = " "
	}
	at := s.offsetOf(start) + len(lead)
	space := spec.SpaceAfter || text.Joins(body, s.lines[end.Line][end.Byte:])
	mark := s.newMark(at, body, spec, space)
	insertedText := lead + body
	if space {
		insertedText += " "
	}
	var inserted Element
	s.replace(view, editReplacement{start: start, end: end, text: insertedText, marks: []elementMark{mark}}, func(caret Caret, changed bool) {
		inserted = s.elementOf(mark)
		settleView(caret, changed)
	})
	return inserted
}

func (s *EditSession) newMark(at int, body string, spec ElementSpec, space bool) elementMark {
	s.lastElementID++
	if s.elementOwner == nil {
		s.elementOwner = new(byte)
	}
	binding := elementBinding{elementData: &elementData{kind: spec.Kind, value: spec.Value}, space: space}
	return elementMark{ID: s.lastElementID, Kind: binding, Start: at, End: at + len(body), Atomic: true}
}

func elementRemovalEnd(value string, marks []elementMark, index int) int {
	end := marks[index].End
	if !marks[index].Kind.space {
		return end
	}
	if end < len(value) && value[end] == ' ' {
		return end + 1
	}
	return end
}

func (s *EditSession) elementRemoval(id ElementID) (Caret, Caret, bool) {
	if id.owner != s.elementOwner || id.owner == nil {
		return Caret{}, Caret{}, false
	}
	for i, mark := range s.marks {
		if mark.ID != id.serial {
			continue
		}
		end := elementRemovalEnd(s.Text(), s.marks, i)
		return s.caretAt(mark.Start), s.caretAt(end), true
	}
	return Caret{}, Caret{}, false
}

// requireMaskable refuses a mask that would hide how many characters were typed:
// one that draws nothing, or one that joins its own copies into fewer cells.
func requireMaskable(mask string) {
	if mask != "" && !maskable(mask) {
		panic("base: editor mask must be visible terminal text that does not join a copy of itself")
	}
}
