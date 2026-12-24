package base

import (
	"context"
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/setting"
)

// Editor shows and edits an [EditSession] with a cursor, selection and scroll position of
// its own. Create it with [NewEditor]. It must not be copied after first use.
type Editor struct {
	dress

	placeholder string
	keys        *Bindings
	clipboard   Clipboard
	maxRows     int
	gutter      RowGutter
	cursorStyle grid.CursorStyle

	session *EditSession
	updates editorViewUpdates
	// followers hear of changes to the text, the cursor, the selection and the focus.
	followers followers

	// caret is the end of the selection that moves, and anchor is the other one. Without a
	// selection both are the same.
	caret, anchor text.Position
	selection     editorSelection
	// location is another number after every change of the text, the cursor or the selection,
	// even one that leads back to an earlier place.
	location uint64
	// desiredColumn is where vertical movement aims, even after a shorter row.
	desiredColumn editorColumn

	kills        editorKillRing
	continuation editorContinuation

	clipboardFeedback requestFeedback

	scroll       Scroll
	layout       *text.Layout
	presentation scene.Snapshot[editorPresentation]
}

// EditorConfig describes an editor. A Session excludes Initial, SingleLine and Mask.
type EditorConfig struct {
	Key         string
	Session     *EditSession
	Initial     string
	Placeholder string
	// MaxRows limits the rows of text. Zero means no limit. An error below the text is not
	// counted.
	MaxRows    int
	SingleLine bool
	// Mask is drawn in place of each character, as in [EditSessionConfig].
	Mask string
	// Look may be nil, which uses the zero [Look].
	Look LookSource
	// Keys may be nil, which uses [DefaultEditorKeys].
	Keys *keymap.Map
	// Clipboard may be nil, which disables copy, cut and paste.
	Clipboard Clipboard
	// Gutter draws beside the text. A selection does not include it, and a click on it goes to
	// the surrounding control.
	Gutter      RowGutter
	CursorStyle grid.CursorStyle
}

// NewEditor panics for a negative MaxRows, an unknown cursor shape, a Mask that is invisible
// or whose copies join, and a Session together with Initial, SingleLine or Mask.
func NewEditor(config EditorConfig) *Editor {
	requireNonNegative("editor MaxRows", config.MaxRows)
	if err := config.CursorStyle.Shape.Validate(); err != nil {
		panic(err)
	}
	if config.Session != nil && (config.Initial != "" || config.SingleLine || config.Mask != "") {
		panic("base: editor Session cannot be combined with Initial, SingleLine or Mask")
	}
	e := &Editor{session: config.Session, placeholder: strings.Clone(config.Placeholder), maxRows: config.MaxRows, clipboard: config.Clipboard, gutter: config.Gutter, cursorStyle: config.CursorStyle}
	if e.session == nil {
		e.session = NewEditSession(EditSessionConfig{Initial: config.Initial, SingleLine: config.SingleLine, Mask: config.Mask})
		e.moveTo(e.session.end())
		e.revealCursor()
	}
	e.session.views.Add(e)
	e.source = config.Look
	e.element = scene.NewElement(scene.ElementConfig{
		Key: config.Key, Measure: layout.MeasureRows(e.HeightForWidth), Paint: e.Draw,
		Handle: e.handleEvent, Focusable: always, FocusChanged: e.focusChanged,
		Content: e.contentVersion,
		Semantics: func() scene.Semantic {
			return withFeedback(scene.Semantic{Role: scene.RoleTextBox, Name: e.placeholder, Value: e.semanticValue(), Sensitive: e.Mask() != ""}, e.ClipboardError())
		}, Actions: []scene.ActionBinding{e.fillAction()},
	})
	e.scroll.element = e.element
	e.scroll.place = func(target any, from scrollGeometry) scrollGeometry {
		return e.placeTarget(e.layoutFor(e.presentation.Value().width), target, from)
	}
	e.keys = newBindings(bindingsConfig{element: e.element, keys: config.Keys, defaults: editorKeys, do: e.Do, typed: e.typed})
	return e
}

func (e *Editor) Element() scene.Element { return e.element }

// Bindings uses [DefaultEditorKeys] until a map is set. A key that the map does not bind
// types its text.
func (e *Editor) Bindings() *Bindings { return e.keys }

func (e *Editor) Session() *EditSession { return e.session }

func (e *Editor) Text() string { return e.session.Text() }

// Revision changes with the document, but not with the cursor or the scroll position.
func (e *Editor) Revision() uint64 { return e.session.Revision() }

// SingleLine reports the setting. A masked document has one line even without it.
func (e *Editor) SingleLine() bool { return e.session.singleLine }

// SetSingleLine turns line breaks into spaces when enabled, and drops the undo history,
// which could bring them back.
func (e *Editor) SetSingleLine(enabled bool) {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	e.session.setPolicy(e, enabled, e.Mask())
}

func (e *Editor) Mask() string { return e.session.mask }

// SetMask changes the mask for every editor of the session. A mask that is invisible or
// whose copies join panics.
func (e *Editor) SetMask(mask string) {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	e.session.setPolicy(e, e.SingleLine(), mask)
}

func (e *Editor) SetText(value string) {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	s := e.session
	s.replaceContent(e, EditContent{value: s.canonicalText(value)}, recordEdit, e.finishReplacement)
}

func (e *Editor) Empty() bool {
	lines := e.session.lines
	return len(lines) == 1 && lines[0] == ""
}

func (e *Editor) Clear() {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	e.session.replace(e, editReplacement{end: e.session.end()}, e.finishReplacement)
}

func (e *Editor) Cursor() text.Position { return e.caret }

// SetCursor moves the cursor to at, clamped to the text and moved back to the start of a
// cluster or element. At a soft wrap, [text.Backward] means the end of the upper row. An
// unknown affinity panics.
func (e *Editor) SetCursor(at text.Position) {
	if err := at.Affinity.Validate(); err != nil {
		panic(err)
	}
	e.beginViewUpdate()
	defer e.endViewUpdate()
	defer e.revealCursor()
	e.endTyping()
	e.moveTo(e.session.normalizeCaret(at, text.Backward))
}

func (e *Editor) oneLine() bool { return e.session.oneLine() }

func (e *Editor) endTyping() {
	e.session.history.endTyping(e)
	e.prepareEdit()
}

func (e *Editor) Placeholder() string { return e.placeholder }

func (e *Editor) SetPlaceholder(value string) {
	setting.AssignText(e.element, &e.placeholder, value)
}

func (e *Editor) MaxRows() int { return e.maxRows }

// SetMaxRows limits the rows of text. Zero means no limit, and a negative limit panics.
func (e *Editor) SetMaxRows(value int) {
	requireNonNegative("editor MaxRows", value)
	setting.Assign(e.element, &e.maxRows, value)
}

func (e *Editor) Clipboard() Clipboard { return e.clipboard }

func (e *Editor) SetClipboard(value Clipboard) {
	setting.Replace(e.element, &e.clipboard, value)
}

func (e *Editor) Gutter() RowGutter { return e.gutter }

func (e *Editor) SetGutter(value RowGutter) {
	setting.Replace(e.element, &e.gutter, value)
}

func (e *Editor) CursorStyle() grid.CursorStyle { return e.cursorStyle }

// SetCursorStyle panics for an unknown cursor shape.
func (e *Editor) SetCursorStyle(value grid.CursorStyle) {
	element := e.element
	requireMutable(element)
	if err := value.Shape.Validate(); err != nil {
		panic(err)
	}
	if e.cursorStyle == value {
		return
	}
	e.cursorStyle = value
	element.Invalidate()
}

func (e *Editor) contentVersion() scene.ContentVersion {
	return scene.ContentVersion{Revision: e.Revision()}
}

// fillAction returns the new answer only if the editor had no mask before or after, because
// a follower of the edit can change it.
func (e *Editor) fillAction() scene.ActionBinding {
	return scene.NewAction(scene.ActionConfig[string, string]{
		ID: scene.ActionFill, Label: "Fill", Run: func(_ context.Context, value string) (scene.ActionResult[string], error) {
			masked := e.Mask() != ""
			before := e.Revision()
			e.SetText(value)
			result := scene.ActionResult[string]{}
			if e.Revision() != before {
				result.State = scene.Applied
			}
			if !masked {
				result.Value = e.semanticValue()
			}
			return result, nil
		},
	}).Binding()
}

func (e *Editor) semanticValue() string {
	if e.Mask() != "" {
		return ""
	}
	return e.Text()
}
