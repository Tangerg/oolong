package base_test

import (
	"fmt"
	"image"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/keymap"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

func TestAFieldGivingUpFocusCancelsItsPartialBinding(t *testing.T) {
	scenes := scenetest.For(t)

	var resolve func()
	cancelled := false
	keys := &keymap.Map{}
	keys.SetResolver(func(_ time.Duration, fn func()) func() {
		resolve = fn
		return func() { cancelled = true }
	})
	keys.Bind(base.MoveLeft, input.Chord{Rune: 'g'})
	keys.Bind(base.MoveRight, input.Chord{Rune: 'g'}, input.Chord{Rune: 'g'})
	e := base.NewEditor(base.EditorConfig{})
	e.Bindings().SetMap(keys)
	e.SetText("ab")

	if !e.Bindings().Handle(input.Key{Rune: 'g'}) || resolve == nil {
		t.Fatal("the ambiguous first chord was not held")
	}
	scenes.Focus(e, false)
	if !cancelled {
		t.Fatal("blur did not cancel the binding resolver")
	}
	resolve()
	if line, col := e.Cursor().Line, e.Cursor().Byte; line != 0 || col != 2 {
		t.Fatalf("late resolver moved cursor to %d:%d", line, col)
	}
}

func TestAFieldThatHoldsOneLineNeverGetsASecond(t *testing.T) {
	// Every way text arrives goes through the same rule, because a rule kept in four
	// places out of five is a rule with a way round it. A break becomes a space: it is
	// what the text meant, and dropping it would join two words.
	e := base.NewEditor(base.EditorConfig{})
	e.SetSingleLine(true)
	e.SetText("one\ntwo")
	if got := e.Text(); got != "one two" {
		t.Fatalf("after SetText = %q", got)
	}
	scenetest.For(t).Mount(e).Handle(input.Paste{Text: "\nthree\nfour"})
	if got := e.Text(); got != "one two three four" {
		t.Fatalf("after a paste = %q", got)
	}
	e.Newline()
	if got := e.Text(); got != "one two three four" {
		t.Fatalf("after Newline = %q", got)
	}
	if got := e.HeightForWidth(4); got != 1 {
		t.Fatalf("measured %d rows", got)
	}
}

func TestAFieldThatHoldsOneLineSlidesSidewaysToKeepTheCursorInView(t *testing.T) {
	scenes := scenetest.For(t)

	e := base.NewEditor(base.EditorConfig{})
	e.SetSingleLine(true)
	e.SetText("abcdefghij")

	// The cursor is at the end, so the window shows the end of the text with room for
	// the cursor to sit past the last character.
	rows := scenes.Paint(5, 1, e)
	gridtest.RequireRows(t, rows, []string{"ghij."})

	e.Do(base.MoveLineStart)
	rows = scenes.Paint(5, 1, e)
	gridtest.RequireRows(t, rows, []string{"abcde"})
}

func TestAFieldThatHoldsOneLineComesBackWhenItsTextGetsShorter(t *testing.T) {
	scenes := scenetest.For(t)

	// Otherwise a deletion leaves the field showing its end with blank columns to the
	// right of text that would have fitted.
	e := base.NewEditor(base.EditorConfig{})
	e.SetSingleLine(true)
	e.SetText("abcdefghij")
	scenes.Paint(5, 1, e)
	for range 8 {
		e.DeleteBack()
	}
	rows := scenes.Paint(5, 1, e)
	gridtest.RequireRows(t, rows, []string{"ab..."})
}

func TestAMaskedFieldShowsNothingItHolds(t *testing.T) {
	scenes := scenetest.For(t)

	e := base.NewEditor(base.EditorConfig{})
	e.SetMask("•")
	e.SetText("secret")
	rows := scenes.Paint(8, 1, e)
	gridtest.RequireRows(t, rows, []string{"••••••.."})
	if got := e.Text(); got != "secret" {
		t.Fatalf("the field itself = %q, want what was typed", got)
	}
}

func TestAMaskedFieldPutsTheCursorWhereTheMaskIs(t *testing.T) {
	scenes := scenetest.For(t)

	// The mask is one cluster per cluster and a different count of bytes, so every
	// position has to be translated. A cursor placed from the text's own offsets would
	// sit wherever the two happened to agree.
	e := base.NewEditor(base.EditorConfig{})
	e.SetMask("••")
	e.SetText("ab")
	e.SetCursor(text.Position{Byte: 1})

	// A screen rather than a bare surface, because the cursor is only observable
	// through one.
	screen := grid.NewScreen(8, 1)
	scenes.Mount(e).Draw(screen.Frame())
	if cursor := screen.Cursor(); !cursor.Visible || cursor.Pos.X != 2 {
		t.Fatalf("cursor at %+v, want it two masked columns along", cursor)
	}
}

func TestAnEditorPublishesItsCursorStyleWithItsFrame(t *testing.T) {
	scenes := scenetest.For(t)

	e := base.NewEditor(base.EditorConfig{})
	e.SetCursorStyle(grid.CursorStyle{Shape: grid.CursorBar, Blink: true})

	screen := grid.NewScreen(8, 1)
	scenes.Mount(e).Draw(screen.Frame())
	if got := screen.Cursor().Style; got != e.CursorStyle() {
		t.Fatalf("cursor style = %+v, want %+v", got, e.CursorStyle())
	}
}

func TestAClickInAMaskedFieldLandsOnTheClusterItIsUnder(t *testing.T) {
	scenes := scenetest.For(t)

	e := base.NewEditor(base.EditorConfig{})
	e.SetMask("••")
	e.SetText("abc")
	scenes.Paint(10, 1, e)

	scenes.Mount(e).Handle(input.Mouse{Action: input.MouseDown, Button: input.ButtonLeft, Pos: image.Pt(4, 0)})
	if col := e.Cursor().Byte; col != 2 {
		t.Fatalf("cursor at byte %d, want the third cluster", col)
	}
}

func TestAMaskedFieldHoldsOneLineWhetherOrNotItWasAsked(t *testing.T) {
	// A secret is one value, and where to break a line nobody can read is not a
	// question worth an answer.
	e := base.NewEditor(base.EditorConfig{})
	e.SetMask("*")
	e.SetText("a\nb")
	if got := e.Text(); got != "a b" {
		t.Fatalf("= %q", got)
	}
}

func TestEnablingOneLineModeSettlesExistingContent(t *testing.T) {
	for _, tc := range []struct {
		name   string
		enable func(*base.Editor)
	}{
		{"single-line", func(e *base.Editor) { e.SetSingleLine(true) }},
		{"masked", func(e *base.Editor) { e.SetMask("•") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			editor := editorWith("first\nsecond")
			editor.SetCursor(text.Position{Line: 1, Byte: len("second")})
			before := editor.Revision()
			tc.enable(editor)

			if got := editor.Text(); got != "first second" {
				t.Fatalf("one-line content = %q", got)
			}
			if got := editor.Revision(); got != before+1 {
				t.Fatalf("mode transition advanced revision to %d, want %d", got, before+1)
			}
			if line, col := editor.Cursor().Line, editor.Cursor().Byte; line != 0 || col != len("first second") {
				t.Fatalf("cursor = (%d,%d), want the same document position on line zero", line, col)
			}
			editor.Undo()
			if got := editor.Text(); got != "first second" {
				t.Fatalf("undo restored mode-invalid content %q", got)
			}
		})
	}
}

func TestOneLineModeCannotRestoreMultilineHistory(t *testing.T) {
	editor := base.NewEditor(base.EditorConfig{})
	editor.SetText("first\nsecond")
	editor.SetText("current")
	editor.SetSingleLine(true)

	editor.Undo()
	if got := editor.Text(); got != "current" {
		t.Fatalf("undo restored mode-invalid history %q", got)
	}
}

func TestDrawingTextDoesNotChangeItsEditorsHistory(t *testing.T) {
	scenes := scenetest.For(t)

	field := base.NewText(base.TextConfig{})
	editor := field
	editor.SetText("one")
	editor.SetText("one\ntwo")

	rows := scenes.Paint(20, 1, field)
	gridtest.RequireRows(t, rows, []string{"one two............."})
	editor.Do(base.Undo)
	if got := editor.Text(); got != "one" {
		t.Fatalf("undo after Draw restored %q, want one", got)
	}
}

func TestEditorRejectsAMaskWithNoStableCellGeometry(t *testing.T) {
	for _, mask := range []string{"\t", "\n", "\x1b", "\u0301", "\xff"} {
		t.Run(fmt.Sprintf("%q", mask), func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatalf("SetMask(%q) did not panic", mask)
				}
			}()
			editor := base.NewEditor(base.EditorConfig{})
			editor.SetMask(mask)
		})
	}
}

func TestTextRejectsAnInvalidMaskBeforeDrawing(t *testing.T) {
	for _, mask := range []string{"\t", "\a", "\u200b"} {
		t.Run(fmt.Sprintf("%q", mask), func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatalf("Editor.SetMask(%q) did not reject invalid configuration", mask)
				}
			}()
			field := base.NewText(base.TextConfig{})
			field.SetMask(mask)
		})
	}
}

func TestTextAcceptsAndDrawsAConfiguredMask(t *testing.T) {
	scenes := scenetest.For(t)

	value := "secret"
	field := base.NewText(base.TextConfig{Initial: value})
	field.SetMask("*")
	if got := field.Mask(); got != "*" {
		t.Fatalf("Mask() = %q, want *", got)
	}
	rows := scenes.Paint(8, 1, field)
	gridtest.RequireRows(t, rows, []string{"******.."})
}

func TestControlledTextUsesOneProjectionBeforeAndAfterInitialization(t *testing.T) {
	scenes := scenetest.For(t)

	value := "a\r\nb\x7f"
	field := base.NewText(base.TextConfig{Initial: value})
	field.SetGutter(numberedGutter{})
	field.SetMask("*")

	before := scenes.Paint(8, 1, field)
	scenes.Focus(field, true)
	after := scenes.Paint(8, 1, field)

	gridtest.RequireRows(t, before, []string{"1.***..."})
	gridtest.RequireRows(t, after, before)
}

func TestEveryTextEntryPathBuildsTheSameTerminalSafeDocument(t *testing.T) {
	const source = "a\r\nb\rc\x00d\x1be\tf\xff"
	const want = "a\nb\ncde\tf\ufffd"
	for _, tc := range []struct {
		name string
		put  func(*base.Editor)
	}{
		{"set", func(e *base.Editor) { e.SetText(source) }},
		{"insert", func(e *base.Editor) { e.Insert(source) }},
		{"paste", func(e *base.Editor) {
			root := scenetest.For(t).Mount(e)
			var parser input.Parser
			for _, event := range parser.Feed([]byte("\x1b[200~" + source + "\x1b[201~")) {
				root.Handle(event)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			editor := base.NewEditor(base.EditorConfig{})
			tc.put(editor)
			if got := editor.Text(); got != want {
				t.Fatalf("stored %q, want %q", got, want)
			}
		})
	}
}

func TestReplaceCannotSplitAGraphemeCluster(t *testing.T) {
	for _, tc := range []struct {
		name       string
		start, end int
		want       string
	}{
		{"insertion lands before the cluster", 2, 2, "aX中文b"},
		{"reversed range inserts at the start", 5, 2, "a中X文b"},
		{"out of bounds covers the line", -2, 99, "X"},
		{"replacement covers touched clusters", 2, 6, "aXb"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			editor := editorWith("a中文b")
			editor.Replace(0, tc.start, tc.end, "X")
			if got := editor.Text(); got != tc.want {
				t.Fatalf("replacement = %q, want %q", got, tc.want)
			}
			if !utf8.ValidString(editor.Text()) {
				t.Fatalf("replacement left invalid UTF-8 %q", editor.Text())
			}
		})
	}
}

func TestVerticalMovementBeforeTheFirstFrameKeepsAClusterBoundary(t *testing.T) {
	editor := editorWith("中文\nabc")
	editor.SetCursor(text.Position{Line: 1, Byte: 2})
	editor.MoveUp()
	line, col := editor.Cursor().Line, editor.Cursor().Byte
	if line != 0 || col != len("中") {
		t.Fatalf("cursor = (%d,%d), want column two after the first wide cluster", line, col)
	}
	editor.Insert("X")
	if got := editor.Text(); got != "中X文\nabc" || !utf8.ValidString(got) {
		t.Fatalf("insertion after vertical movement = %q", got)
	}
}

func TestInsertionSettlesAGraphemeThatReformsAcrossItsBoundary(t *testing.T) {
	editor := editorWith("a\u0605")
	editor.SetCursor(text.Position{Byte: 1})
	editor.Insert("\u0605")

	line, col := editor.Cursor().Line, editor.Cursor().Byte
	if line != 0 || !clusterOffset(editor.Text(), col) {
		t.Fatalf("cursor (%d,%d) splits the reformed grapheme in %q", line, col, editor.Text())
	}
	editor.Insert("X")
	if got := editor.Text(); !utf8.ValidString(got) {
		t.Fatalf("the next insertion split UTF-8: %q", got)
	}
}

func clusterOffset(line string, at int) bool {
	if at == 0 || at == len(line) {
		return true
	}
	return text.NextCluster(line, text.PrevCluster(line, at)) == at
}

func TestAMaskThatWouldJoinItsOwnNextCopyIsRefused(t *testing.T) {
	// A field draws one mask per cluster of text and finds a column by multiplying,
	// so the mask has to still be itself when the next one is written beside it. Two
	// regional indicators are a flag: a field masked with one would draw one cluster
	// for two characters and put the cursor at a column the row does not have.
	for _, mask := range []string{"🇦", "🇦🇧x🇦"} {
		t.Run(mask, func(t *testing.T) {
			const initial = "first\nsecond"
			editor := base.NewEditor(base.EditorConfig{Initial: initial})
			revision := editor.Session().Revision()
			defer func() {
				if recover() == nil {
					t.Fatal("a mask that joins a copy of itself was accepted")
				}
				if editor.Mask() != "" || editor.Text() != initial || editor.Session().Revision() != revision {
					t.Fatal("rejected mask changed document policy or content")
				}
			}()
			editor.SetMask(mask)
		})
	}
}

func TestAMaskOfSeveralClustersIsStillAMask(t *testing.T) {
	// The rule is about joining, not about counting: a mask is whatever is drawn in
	// place of one grapheme, and it may be more than one cluster of it.
	e := base.NewEditor(base.EditorConfig{})
	e.SetMask("••")
	if e.Mask() != "••" {
		t.Fatalf("mask = %q", e.Mask())
	}
}
