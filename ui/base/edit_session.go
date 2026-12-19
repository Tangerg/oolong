package base

import (
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/identity"
	"github.com/Tangerg/oolong/ui/internal/weakset"
)

// ChangeMap maps byte positions from one document revision to its successor.
// The replacement interval is derived once by the edit owner; every connected
// view uses it before the new revision becomes observable.
type ChangeMap struct {
	Before, After         uint64
	Start, OldEnd, NewEnd int
}

// Position maps a byte offset through the committed replacement. Interior positions
// retain as much distance from the start as fits; an insertion boundary follows
// the inserted text. The consuming text layout snaps the result to its boundaries.
func (c ChangeMap) Position(offset int) int {
	switch {
	case offset < c.Start:
		return max(offset, 0)
	case offset >= c.OldEnd:
		return c.NewEnd + (offset - c.OldEnd)
	default:
		return c.Start + min(offset-c.Start, c.NewEnd-c.Start)
	}
}

// EditSession owns document bytes, element identities, input and masking policy,
// the revision and one undo sequence. Editors own their caret, selection and scroll.
// It is used on one UI owner sequence and must not be copied after first use.
type EditSession struct {
	changes subscriptions[ChangeMap]
	_       identity.NoCopy
	editBuffer
	acceptElements func(EditContent) bool
	checking       bool
	lastElementID  uint64
	elementOwner   *byte
	history        editHistory
	singleLine     bool
	mask           string
	views          weakset.Set[Editor]
	lastChange     ChangeMap
}

type editBuffer struct {
	lines []string
	marks []elementMark
}

// EditSessionConfig supplies the initial document and its single-line and masking
// policy. Views sharing a session cannot configure a second document policy.
type EditSessionConfig struct {
	// AcceptElements checks the resulting document before inserting structured
	// content, including yanks and whole-document restores. A false result leaves
	// text, selection, history and observers untouched. The callback runs on the
	// UI owner. Editing the same session during admission panics before any
	// document change. Nil accepts every insertion.
	AcceptElements func(EditContent) bool
	Initial        string
	SingleLine     bool
	// Mask presents every character as itself, for a password; empty shows the text.
	// A masked document holds one line.
	Mask string
}

// NewEditSession creates the sole document, revision and undo-history owner. Each
// Editor keeps its own selection and scroll intent. It panics for a Mask that is
// invisible or joins a copy of itself.
func NewEditSession(config EditSessionConfig) *EditSession {
	requireMaskable(config.Mask)
	s := &EditSession{acceptElements: config.AcceptElements, singleLine: config.SingleLine, mask: strings.Clone(config.Mask)}
	s.Reset(config.Initial)
	return s
}

// Text returns the complete current document without mutating its revision.
func (s *EditSession) Text() string {
	return strings.Join(s.lines, "\n")
}

// Revision identifies one committed document state; caret and scroll changes do not advance it.
func (s *EditSession) Revision() uint64 {
	return s.lastChange.After
}

// LastChange returns the mapping for the most recent committed text transaction.
func (s *EditSession) LastChange() ChangeMap {
	return s.lastChange
}

// Reset replaces the document and starts a new undo sequence. Existing views are
// mapped by the same transaction as a normal edit, never synchronized afterward.
func (s *EditSession) Reset(value string) {
	s.replace(nil, editReplacement{text: value, whole: true, history: discardEdits}, nil)
}

func (s *EditSession) commit(initiator *Editor, oldLines []string, change ChangeMap, extendHistory bool) {
	change.Before = s.Revision()
	change.After = change.Before + 1
	if extendHistory {
		s.history.extend(change)
	}
	views := s.views.Live()
	for _, view := range views {
		view.documentChanged(oldLines, change, view == initiator)
	}
	s.lastChange = change
	s.changes.publish(change, func() { invalidateViews(views) })
}

func invalidateViews(views []*Editor) {
	// Register all wakes before the first focus predicate can interrupt delivery.
	for _, view := range slices.Backward(views) {
		defer view.publishViewUpdate()
	}
}

func (s *EditSession) requireMutable() {
	if s.checking {
		panic("base: edit during element admission")
	}
	for _, view := range s.views.Live() {
		requireMutable(view.element)
	}
}

// Subscribe receives the committed change after all connected view anchors have
// been mapped. Callbacks run synchronously on the UI owner sequence.
// Subscribe panics for a nil callback.
func (s *EditSession) Subscribe(callback func(ChangeMap)) func() {
	if callback == nil {
		panic("base: nil edit session subscriber")
	}
	return s.changes.add(callback)
}

func (s *EditSession) ensure() {
	if len(s.lines) == 0 {
		s.lines = []string{""}
	}
}

func (s *editBuffer) end() text.Position {
	if len(s.lines) == 0 {
		return text.Position{}
	}
	last := len(s.lines) - 1
	return text.Position{Line: last, Byte: len(s.lines[last])}
}

func (s *EditSession) oneLine() bool { return s.singleLine || s.mask != "" }
