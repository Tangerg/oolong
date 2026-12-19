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
	start, end text.Position
	text       string
	history    editHistoryPolicy
	whole      bool
	marks      []elementMark
}

// Text, marks and history settle before the view callback, which may only settle
// its local interaction state. Publication is last so a subscriber's newer edit
// cannot be overwritten by unfinished work from this transaction.
func (s *EditSession) replace(view *Editor, replacement editReplacement, settleView func(text.Position, bool)) {
	s.ensure()
	start, end := replacement.start, replacement.end
	if replacement.whole {
		start, end = text.Position{}, s.end()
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
	var undo editPatch
	var next editBuffer
	var change ChangeMap
	var caret text.Position
	if changed {
		var patch editPatch
		patch, change, caret = s.replacement(start, end, value, replacement.marks)
		admit := len(replacement.marks) > 0 && s.acceptElements != nil
		next, undo = patch.exchange(s.editBuffer, admit)
		next.settleMarks()
		if admit && !s.admitElements(next) {
			return
		}
		if replacement.whole {
			// A whole replacement has no edit location. Keep unchanged edges stable for peer views.
			change.Start = commonRunePrefix(previous, value)
			change.OldEnd, change.NewEnd = commonRuneSuffixStarts(previous, value, change.Start)
		}
	}
	if view != nil {
		view.prepareEdit()
	}
	s.prepareHistory(view, replacement.history, undo, change)
	if !changed {
		if settleView != nil {
			settleView(end, false)
		}
		if replacement.history == discardEdits {
			invalidateViews(s.views.Live())
		}
		return
	}
	s.editBuffer = next
	if settleView != nil {
		settleView(caret, true)
	}
	s.commit(view, undo, change)
}

func (s *EditSession) admitElements(next editBuffer) bool {
	s.checking = true
	defer func() { s.checking = false }()
	return s.acceptElements(EditContent{owner: s.elementOwner, value: strings.Join(next.lines, "\n"), marks: slices.Clone(next.marks)})
}

// Equal text can still replace an atomic identity; an empty insertion cannot.
func (s *EditSession) replacementChanges(start, end text.Position, value string) bool {
	if s.textBetween(start, end) != value {
		return true
	}
	if start.Compare(end) == 0 && value == "" {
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

func (s *EditSession) setPolicy(view *Editor, singleLine bool, mask string) {
	requireMaskable(mask)
	if s.singleLine == singleLine && s.mask == mask {
		return
	}
	entering := !s.oneLine() && (singleLine || mask != "")
	s.singleLine, s.mask = singleLine, strings.Clone(mask)
	for current := range s.views.All() {
		current.policyChanged()
	}
	if entering {
		// Clearing history also prevents a later undo from restoring old line breaks.
		s.forgetHistory()
		if len(s.lines) > 1 {
			before := editPatch{lines: s.lines, count: 1}
			at := s.offsetOf(view.caret)
			flattened := text.SingleLine(s.Text())
			s.editBuffer = editBuffer{lines: []string{flattened}, marks: s.marks}
			s.settleMarks()
			view.finishReplacement(s.caretAt(at), true)
			s.commit(view, before, ChangeMap{OldEnd: len(flattened), NewEnd: len(flattened)})
			return
		}
	}
	invalidateViews(s.views.Live())
}

func (s *EditSession) insertElement(view *Editor, start, end text.Position, spec ElementSpec, settleView func(text.Position, bool)) Element {
	body := elementBody(spec.Text)
	if body == "" {
		return Element{}
	}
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
	s.replace(view, editReplacement{start: start, end: end, text: insertedText, marks: []elementMark{mark}}, func(caret text.Position, changed bool) {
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

func (s *EditSession) elementRemoval(id ElementID) (text.Position, text.Position, bool) {
	if id.owner != s.elementOwner || id.owner == nil {
		return text.Position{}, text.Position{}, false
	}
	for i, mark := range s.marks {
		if mark.ID != id.serial {
			continue
		}
		end := elementRemovalEnd(s.Text(), s.marks, i)
		return s.caretAt(mark.Start), s.caretAt(end), true
	}
	return text.Position{}, text.Position{}, false
}

// requireMaskable refuses a mask that would hide how many characters were typed:
// one that draws nothing, or one that joins its own copies into fewer cells.
func requireMaskable(mask string) {
	if mask != "" && !maskable(mask) {
		panic("base: editor mask must be visible terminal text that does not join a copy of itself")
	}
}
