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

// Text already follows the session policy and positions address ordered
// document bytes. Only the public Replace boundary expands arbitrary offsets.
// A yank must keep its own bytes even when they join an adjacent grapheme.
type editReplacement struct {
	start, end text.Position
	text       string
	history    editHistoryPolicy
	marks      []elementMark
}

type editProposal struct {
	patch           editPatch
	change          ChangeMap
	caret           text.Position
	history         editHistoryPolicy
	insertsElements bool
}

func (s *EditSession) replace(view *Editor, replacement editReplacement, settleView func(text.Position, bool)) {
	start, end := replacement.start, replacement.end
	edit := editProposal{history: replacement.history, caret: end, insertsElements: len(replacement.marks) > 0}
	if edit.insertsElements || s.replacementChanges(start, end, replacement.text) {
		edit.patch, edit.change, edit.caret = s.replacement(start, end, replacement.text, replacement.marks)
	}
	s.apply(view, edit, settleView)
}

func (s *EditSession) replaceContent(view *Editor, content EditContent, history editHistoryPolicy, settleView func(text.Position, bool)) {
	s.ensure()
	previous := s.Text()
	edit := editProposal{history: history, caret: s.end(), insertsElements: len(content.marks) > 0}
	if content.value != previous || !slices.Equal(s.marks, content.marks) {
		edit.patch, edit.caret = s.linePatch(text.Position{}, s.end(), content.value)
		edit.patch.marks = slices.Clone(content.marks)
		// A whole replacement has no edit location. Keep unchanged edges stable for peer views.
		start := commonRunePrefix(previous, content.value)
		oldEnd, newEnd := commonRuneSuffixStarts(previous, content.value, start)
		edit.change = singleChange(start, oldEnd, newEnd)
	}
	s.apply(view, edit, settleView)
}

// Text, marks and history settle before the view callback, which may only settle
// its local interaction state. Publication is last so a subscriber's newer edit
// cannot be overwritten by unfinished work from this transaction.
func (s *EditSession) apply(view *Editor, edit editProposal, settleView func(text.Position, bool)) {
	var undo editPatch
	changed := edit.patch.lines != nil
	if changed {
		admit := edit.insertsElements && s.acceptElements != nil
		next, previous := edit.patch.exchange(s.editBuffer, admit)
		next.settleMarks()
		if admit && !s.admitElements(next) {
			return
		}
		s.editBuffer, undo = next, previous
	}
	if view != nil {
		view.prepareEdit()
	}
	s.prepareHistory(view, edit.history, undo, edit.change)
	if settleView != nil {
		settleView(edit.caret, changed)
	}
	if changed {
		s.commit(view, undo, edit.change)
	} else if edit.history == discardEdits {
		invalidateViews(s.views.Live())
	}
}

func (s *EditSession) admitElements(next editBuffer) bool {
	s.checking = true
	defer func() { s.checking = false }()
	return s.acceptElements(EditContent{value: strings.Join(next.lines, "\n"), marks: slices.Clone(next.marks)})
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
		first, limit := elementExtent(mark)
		if from < limit && to > first {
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
			s.commit(view, before, singleChange(0, len(flattened), len(flattened)))
			return
		}
	}
	invalidateViews(s.views.Live())
}

func (s *EditSession) insertElement(view *Editor, start, end text.Position, spec ElementSpec) Element {
	left, right := s.lines[start.Line][:start.Byte], s.lines[end.Line][end.Byte:]
	insertedText, mark := s.newElement(s.offsetOf(start), left, right, spec)
	if insertedText == "" {
		return Element{}
	}
	var inserted Element
	s.replace(view, editReplacement{start: start, end: end, text: insertedText, marks: []elementMark{mark}}, func(caret text.Position, changed bool) {
		inserted = s.element(mark, s.origin).snapshot()
		view.finishReplacement(caret, changed)
	})
	return inserted
}

func (s *EditSession) elementRemoval(id ElementID) (text.Position, text.Position, bool) {
	for _, mark := range s.marks {
		if mark.Kind.ElementID != id {
			continue
		}
		start, end := elementExtent(mark)
		return s.caretAt(start), s.caretAt(end), true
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
