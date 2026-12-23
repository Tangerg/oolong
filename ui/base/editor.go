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

// Editor is one view of an EditSession, with its own caret, selection and navigation.
// Construct it with [NewEditor]. An Editor must not be copied after first use.
type Editor struct {
	element scene.Element

	placeholder string
	look        Look
	keys        *Bindings
	clipboard   Clipboard
	maxRows     int
	gutter      RowGutter
	cursorStyle grid.CursorStyle

	session *EditSession
	updates editorViewUpdates
	caret   text.Position
	// Short rows and atomic elements must not replace the intended visual column.
	desiredColumn editorColumn

	// The cursor is the other endpoint, so movement cannot leave a stale selection end.
	anchor    text.Position
	selection editorSelection

	editLifetime *byte
	kills        editorKillRing
	continuation editorContinuation

	clipboardFeedback requestFeedback

	scroll       Scroll
	layout       *text.Layout
	presentation scene.Snapshot[editorPresentation]
}

// EditorConfig chooses the document owner. Initial is used only when Session is
// absent; supplying both is a construction error rather than an arbitration rule.
type EditorConfig struct {
	Session     *EditSession
	Initial     string
	Placeholder string
	// MaxRows caps text rows while keeping the cursor visible. Zero is unlimited;
	// a paste failure adds its own feedback row outside this content limit.
	MaxRows    int
	SingleLine bool
	// Mask presents every character as itself, for a password, as
	// [EditSessionConfig.Mask] does for the editor's own document.
	Mask string
	Look Look
	// Keys of nil uses [DefaultEditorKeys].
	Keys *keymap.Map
	// Clipboard of nil disables clipboard actions.
	Clipboard Clipboard
	// Gutter input belongs to the containing component; its text is excluded from
	// selection.
	Gutter      RowGutter
	CursorStyle grid.CursorStyle
}

// NewEditor panics for negative MaxRows, an invalid CursorStyle.Shape, an invisible
// or joining Mask, or a Session combined with Initial, SingleLine or Mask, which
// would supply competing document owners.
func NewEditor(config EditorConfig) *Editor {
	e := newEditor(config)
	e.present(scene.NewElement(scene.ElementConfig{
		Measure: layout.MeasureRows(e.HeightForWidth), Paint: e.Draw,
		Handle: e.handleEvent, Focusable: always, FocusChanged: e.focusChanged,
		Content: e.contentVersion,
		Semantics: func() scene.Semantic {
			return withFeedback(scene.Semantic{Role: scene.RoleTextBox, Name: e.placeholder, Value: e.semanticValue(), Sensitive: e.Mask() != ""}, e.ClipboardError())
		}, Actions: []scene.ActionBinding{e.fillAction()},
	}), config.Keys)
	return e
}

// newEditor builds the view without the element presenting it, which belongs to the
// control the view is part of: an [Editor] of its own or a [Text] field.
func newEditor(config EditorConfig) *Editor {
	requireNonNegative("editor MaxRows", config.MaxRows)
	if err := config.CursorStyle.Shape.Validate(); err != nil {
		panic(err)
	}
	if config.Session != nil && (config.Initial != "" || config.SingleLine || config.Mask != "") {
		panic("base: editor Session cannot be combined with Initial, SingleLine or Mask")
	}
	e := &Editor{session: config.Session, placeholder: strings.Clone(config.Placeholder), maxRows: config.MaxRows, look: config.Look, clipboard: config.Clipboard, gutter: config.Gutter, cursorStyle: config.CursorStyle}
	if e.session == nil {
		e.session = NewEditSession(EditSessionConfig{Initial: config.Initial, SingleLine: config.SingleLine, Mask: config.Mask})
		e.caret = e.session.end()
		e.revealCursor()
	}
	e.session.views.Add(e)
	return e
}

// present connects the view to the element that shows it.
func (e *Editor) present(element scene.Element, keys *keymap.Map) {
	e.element, e.scroll.element = element, element
	e.scroll.place = func(target any, from scrollGeometry) scrollGeometry {
		return e.placeTarget(e.layoutFor(e.presentation.Value().width), target, from)
	}
	e.keys = newBindings(bindingsConfig{element: element, keys: keys, defaults: editorKeys, do: e.Do, typed: e.typed})
}

func (e *Editor) Element() scene.Element { return e.element }

// Bindings reads [DefaultEditorKeys] until a map is set. A key it does not bind types
// its text. Enter is deliberately not bound: whether it sends or breaks the line is
// the container's decision, and an editor that swallowed it would take that decision
// away from every container that embeds one.
func (e *Editor) Bindings() *Bindings { return e.keys }

// Session returns the document shared by this view. Keeping the document alive
// does not retain its views.
func (e *Editor) Session() *EditSession { return e.session }

func (e *Editor) Text() string { return e.session.Text() }

// Revision advances once per semantic text or element change, including undo and redo.
// Cursor, selection, scrolling and no-op edits leave it unchanged.
// Compare tokens only within this editor; they have no persisted or numeric meaning.
func (e *Editor) Revision() uint64 { return e.session.Revision() }

// SingleLine reports whether this field was explicitly configured to hold one line.
// A non-empty [Editor.Mask] also makes the effective field one-line.
func (e *Editor) SingleLine() bool { return e.session.singleLine }

// SetSingleLine changes the explicit one-line setting. Enabling flattens line breaks,
// retains element identities and translates the cursor as one semantic change.
// It clears history so undo cannot restore invalid multi-line content. A non-empty
// mask still requires one-line storage when the explicit setting is disabled.
func (e *Editor) SetSingleLine(enabled bool) {
	e.beginViewUpdate()
	defer e.endViewUpdate()
	e.session.setPolicy(e, enabled, e.Mask())
}

// Mask reports the shared session's display mask. Empty means text is shown.
func (e *Editor) Mask() string { return e.session.mask }

// SetMask changes how every view of this document draws and redacts its text.
// A non-empty mask also requires single-line storage for every writer, including
// Reset. It panics for invisible or joining masks, or during scene projection.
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

// Cursor is where the next edit happens.
func (e *Editor) Cursor() text.Position { return e.caret }

// SetCursor moves the cursor to at, clamped into the text and snapped backward to a
// grapheme and element boundary. At a soft wrap, [text.Backward] prefers the
// previous row if it has space for the caret. An unknown affinity panics.
func (e *Editor) SetCursor(at text.Position) {
	if err := at.Affinity.Validate(); err != nil {
		panic(err)
	}
	e.beginViewUpdate()
	defer e.endViewUpdate()
	defer e.revealCursor()
	e.endTyping()
	e.caret = e.session.normalizeCaret(at, text.Backward)
	e.desiredColumn = editorColumn{}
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

func (e *Editor) Look() Look { return e.look }

func (e *Editor) SetLook(value Look) {
	setting.Assign(e.element, &e.look, value)
}

func (e *Editor) MaxRows() int { return e.maxRows }

// SetMaxRows limits text rows; operation feedback has its own row. It panics for
// a negative limit. Zero leaves text height uncapped.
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

// SetCursorStyle panics for an unknown cursor shape before changing presentation.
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

// A synchronous edit subscriber may replace the answer or change its masking policy.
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
