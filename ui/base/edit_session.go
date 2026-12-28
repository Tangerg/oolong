package base

import (
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/internal/identity"
	"github.com/Tangerg/oolong/ui/internal/weakset"
)

// EditSession holds a document, its elements and its undo history. Several editors can show
// one session, each with its own cursor, selection and scroll position. Create it with
// [NewEditSession], and use it on the UI goroutine. It must not be copied after first use.
type EditSession struct {
	changes subscriptions[ChangeMap]
	_       identity.NoCopy
	editBuffer
	acceptElements func(EditContent) bool
	checking       bool
	id             *sessionID // only for elements, so it is nil before the first
	history        editHistory
	singleLine     bool
	mask           string
	views          weakset.Set[Editor]
	lastChange     ChangeMap
}

// sessionID lets an element name its session without keeping the document alive.
type sessionID struct{ _ byte }

// EditSessionConfig applies to every editor of the session.
type EditSessionConfig struct {
	// AcceptElements checks the resulting document before elements are inserted, which includes
	// a yank and a restore. If it returns false, nothing changes. It must not edit the session.
	// Nil accepts everything.
	AcceptElements func(EditContent) bool
	Initial        string
	SingleLine     bool
	// Mask is drawn in place of each character, for example for a password. Empty shows the
	// text. A masked document has one line.
	Mask string
}

// NewEditSession panics for a Mask that is invisible or whose copies join.
func NewEditSession(config EditSessionConfig) *EditSession {
	requireMaskable(config.Mask)
	s := &EditSession{editBuffer: newEditBuffer(), acceptElements: config.AcceptElements, singleLine: config.SingleLine, mask: strings.Clone(config.Mask)}
	s.Reset(config.Initial)
	return s
}

func (s *EditSession) Text() string {
	return strings.Join(s.lines, "\n")
}

// Revision changes with the document, but not with a cursor or a scroll position.
func (s *EditSession) Revision() uint64 {
	return s.lastChange.After
}

// LastChange returns the most recent change of the document.
func (s *EditSession) LastChange() ChangeMap {
	return s.lastChange
}

// Reset replaces the document and starts a new undo history.
func (s *EditSession) Reset(value string) {
	s.requireMutable()
	s.replaceContent(nil, EditContent{value: s.canonicalText(value)}, discardEdits, nil)
}

func (s *EditSession) commit(initiator *Editor, previous editPatch, change ChangeMap) {
	change.Before = s.Revision()
	change.After = change.Before + 1
	s.lastChange = change
	views := s.views.Live()
	for _, view := range views {
		view.documentChanged(previous, change, view == initiator)
	}
	s.changes.publish(change, func() { invalidateViews(views) })
}

func invalidateViews(views []*Editor) {
	// A focus predicate can panic here, and the other views must still be published.
	for _, view := range slices.Backward(views) {
		defer view.publishViewUpdate()
	}
}

func (s *EditSession) requireMutable() {
	if s.checking {
		panic("base: edit during element admission")
	}
	for view := range s.views.All() {
		view.requireMutable()
	}
}

// Subscribe calls callback after each change, when all editors have moved their cursors. The
// result ends the subscription. A nil callback panics.
func (s *EditSession) Subscribe(callback func(ChangeMap)) func() {
	if callback == nil {
		panic("base: nil edit session subscriber")
	}
	return s.changes.add(callback)
}

func (s *EditSession) oneLine() bool { return s.singleLine || s.mask != "" }
