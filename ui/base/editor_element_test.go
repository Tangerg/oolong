package base_test

import (
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/text"
)

const fileChip base.ElementKind = 1

func TestElementIsInsertedWithASeparator(t *testing.T) {
	e := editorWith("")
	el := e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "@main.go"})

	if got, want := e.Text(), "@main.go "; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
	if got := el.Text(); got != "@main.go" {
		t.Errorf("the element's own text is %q", got)
	}
	// The separator is ordinary text and not part of the element: it is there to be
	// typed after and to be deleted.
	if _, inside := e.ElementAt(text.Position{Byte: len("@main.go")}); inside {
		t.Error("the separator is inside the element")
	}
}

func TestReplaceElementCommitsOneRangeAndRestoresTheOriginalViewOnUndo(t *testing.T) {
	e := editorWith("first\nsee 界x!")
	e.SetCursor(text.Position{Byte: 2})
	before := e.Cursor()
	revision := e.Session().Revision()
	element := e.ReplaceElement(1, len("see ")+1, len("see 界x"), base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "@one"})
	if e.Text() != "first\nsee @one !" || element.Line != 1 || element.Start != len("see ") || e.Session().Revision() != revision+1 {
		t.Fatalf("replacement = %q, element %+v, revision %d", e.Text(), element, e.Session().Revision())
	}
	e.Undo()
	if e.Text() != "first\nsee 界x!" || e.Cursor() != before || len(e.Elements()) != 0 {
		t.Fatalf("undo = %q at %+v, elements %v", e.Text(), e.Cursor(), e.Elements())
	}
	e.Redo()
	if got := e.Elements(); len(got) != 1 || got[0].ID != element.ID {
		t.Fatalf("redo lost element identity: %v", got)
	}
}

func TestElementLookupRejectsCoordinatesOutsideTheDocument(t *testing.T) {
	editor := base.NewEditor(base.EditorConfig{})
	first := editor.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "@first"})
	editor.Newline()
	last := editor.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "@last"})
	for _, element := range []base.Element{first, last} {
		if found, ok := editor.ElementAt(text.Position{Line: element.Line, Byte: element.Start}); !ok || found.ID != element.ID {
			t.Fatalf("element lookup at its own start = %+v, %v; want %+v", found, ok, element)
		}
	}
	for _, position := range []text.Position{{Line: -1}, {Line: 2}, {Byte: -1}, {Line: 1, Byte: -1}, {Byte: 100}, {Line: 1, Byte: 100}} {
		if found, ok := editor.ElementAt(text.Position{Line: position.Line, Byte: position.Byte}); ok {
			t.Errorf("invalid position %+v resolved to element %+v", position, found)
		}
	}
}

func TestAnElementBodyIsAlwaysOneRunOfCells(t *testing.T) {
	for _, tc := range []struct {
		name       string
		singleLine bool
		body       string
		want       string
	}{
		{"line feed in a multi-line editor", false, "a\nb", "a b"},
		{"CRLF in a single-line editor", true, "a\r\nb", "a b"},
		{"carriage return in a multi-line editor", false, "a\rb", "a b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := editorWith("")
			e.SetSingleLine(tc.singleLine)
			el := e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: tc.body})

			if got := e.Text(); got != tc.want+" " {
				t.Fatalf("text = %q, want the element and its separator %q", got, tc.want+" ")
			}
			if got := el.Text(); got != tc.want {
				t.Fatalf("element text = %q, want %q", got, tc.want)
			}
			if el.Line != 0 || el.Start != 0 || el.End != len(tc.want) {
				t.Fatalf("element range = %+v, want line 0 range [0,%d)", el, len(tc.want))
			}
			if _, inside := e.ElementAt(text.Position{Byte: len(tc.want)}); inside {
				t.Fatal("the ordinary separator became part of the atomic element")
			}
		})
	}
}

func TestAnElementCannotOwnInvisibleTerminalInstructions(t *testing.T) {
	editor := base.NewEditor(base.EditorConfig{})
	element := editor.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "a\x00\x1bb"})
	if got := element.Text(); got != "ab" {
		t.Fatalf("element text = %q, want ab", got)
	}
	if got := editor.Text(); got != "ab " {
		t.Fatalf("editor text = %q, want an ordinary separator after the visible element", got)
	}
}

func TestElementsSurviveAOneLineModeTransition(t *testing.T) {
	editor := base.NewEditor(base.EditorConfig{})
	editor.SetText("before\n")
	element := editor.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "@main.go"})
	editor.SetSingleLine(true)

	got := editor.Elements()
	if len(got) != 1 || got[0].ID != element.ID || got[0].Text() != "@main.go" {
		t.Fatalf("one-line transition disturbed the element: %+v", got)
	}
}

// TestTheCursorStepsOverAnElement. It is one thing on screen, and a cursor inside it
// has no position a reader could account for.
func TestTheCursorStepsOverAnElement(t *testing.T) {
	e := editorWith("")
	e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "@main.go"})
	e.Insert("and more")
	e.SetCursor(text.Position{})

	e.Bindings().Handle(input.Key{Code: input.Right})
	if col := e.Cursor().Byte; col != len("@main.go") {
		t.Errorf("moving right landed at column %d, want past the element", col)
	}
	e.Bindings().Handle(input.Key{Code: input.Left})
	if col := e.Cursor().Byte; col != 0 {
		t.Errorf("moving back landed at column %d, want the near side", col)
	}
}

func TestWordMovementCannotLandInsideAnElement(t *testing.T) {
	editor := base.NewEditor(base.EditorConfig{})
	editor.SetText("go")
	element := editor.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "$name"})
	editor.MoveWordLeft()
	if line, col := editor.Cursor().Line, editor.Cursor().Byte; line != element.Line || col != element.Start {
		t.Fatalf("word-left cursor = (%d,%d), want before %+v", line, col, element)
	}
	editor.MoveWordRight()
	if line, col := editor.Cursor().Line, editor.Cursor().Byte; line != element.Line || col < element.End {
		t.Fatalf("word-right cursor = (%d,%d), want after %+v", line, col, element)
	}
}

// TestBackspaceTakesAWholeElement, because a fragment of one still looks like the
// thing and no longer is.
func TestBackspaceTakesAWholeElement(t *testing.T) {
	e := editorWith("")
	e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "@main.go"})
	// Past the separator, then back over it and over the element.
	e.Bindings().Handle(input.Key{Code: input.Backspace})
	e.Bindings().Handle(input.Key{Code: input.Backspace})

	if got := e.Text(); got != "" {
		t.Errorf("text = %q, want the element gone whole", got)
	}
	if got := e.Elements(); len(got) != 0 {
		t.Errorf("the editor still holds %+v", got)
	}
}

func TestDeleteForwardTakesAWholeElement(t *testing.T) {
	e := editorWith("")
	e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "@main.go"})
	e.SetCursor(text.Position{})
	e.Bindings().Handle(input.Key{Code: input.Delete})

	if got, want := e.Text(), " "; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
	if got := e.Elements(); len(got) != 0 {
		t.Errorf("the editor still holds %+v", got)
	}
}

func TestMovingAndDeletingAtAdjacentElementBoundaries(t *testing.T) {
	e := editorWith("字\n")
	first := e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "ab"})
	e.SetCursor(text.Position{Line: first.Line, Byte: first.End})
	second := e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "界👩‍💻"})
	start := text.Position{Line: first.Line, Byte: first.Start}
	shared := text.Position{Line: second.Line, Byte: second.Start}
	end := text.Position{Line: second.Line, Byte: second.End}
	e.SetCursor(start)
	e.MoveRight()
	if e.Cursor() != shared {
		t.Fatalf("right of first element: %v, want %v", e.Cursor(), shared)
	}
	e.SetCursor(end)
	e.MoveLeft()
	if e.Cursor() != shared {
		t.Fatalf("left of second element: %v, want %v", e.Cursor(), shared)
	}
	e.DeleteForward()
	if got := e.Elements(); len(got) != 1 || got[0].ID != first.ID || e.Cursor() != shared {
		t.Fatalf("forward deletion left %+v at %v", got, e.Cursor())
	}
	e.DeleteBack()
	if got := e.Elements(); len(got) != 0 || e.Cursor() != start {
		t.Fatalf("backward deletion left %+v at %v", got, e.Cursor())
	}
}

// TestEditingAroundAnElementMovesIt. Its identity is what a program keys its own
// record by, so it has to survive the text around it changing.
func TestEditingAroundAnElementMovesIt(t *testing.T) {
	e := editorWith("")
	el := e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "@main.go"})
	e.SetCursor(text.Position{})
	e.Insert("look at ")

	got := e.Elements()
	if len(got) != 1 {
		t.Fatalf("the editor holds %+v, want the one element", got)
	}
	if got[0].ID != el.ID {
		t.Errorf("the element came back with identity %v, want %v", got[0].ID, el.ID)
	}
	if got[0].Start != len("look at ") {
		t.Errorf("the element is at %d, want it moved along by the text before it", got[0].Start)
	}
	if text := got[0].Text(); text != "@main.go" {
		t.Errorf("the element now covers %q", text)
	}
}

// TestAnElementCoversTheSameWordsAfterEveryKindOfEdit. There is one rule for moving
// a mark over a change — see [text.Edit.Shift] — and the way to know the editor is using
// it once and correctly is to state the outcome as "the same words", which no amount
// of arithmetic on line and column numbers can be quietly wrong about.
func TestAnElementCoversTheSameWordsAfterEveryKindOfEdit(t *testing.T) {
	for _, tc := range []struct {
		name string
		does func(e *base.Editor)
	}{
		{"typing in front of it", func(e *base.Editor) {
			e.SetCursor(text.Position{})
			e.Insert("see ")
		}},
		{"a backspace in front of it", func(e *base.Editor) {
			e.SetCursor(text.Position{Byte: 4})
			e.DeleteBack()
		}},
		{"a whole paragraph pasted above", func(e *base.Editor) {
			e.SetCursor(text.Position{})
			e.Insert("one\ntwo\nthree\n")
		}},
		{"the line below joined onto it", func(e *base.Editor) {
			e.SetCursor(text.Position{})
			e.MoveLineEnd()
			e.DeleteForward()
		}},
		{"typing after it", func(e *base.Editor) {
			e.SetCursor(text.Position{})
			e.MoveLineEnd()
			e.Insert(" please")
		}},
	} {
		e := editorWith("look ")
		e.SetCursor(text.Position{Byte: len("look ")})
		el := e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "@main.go"})
		e.Insert("\ntail")
		tc.does(e)

		got := e.Elements()
		if len(got) != 1 {
			t.Errorf("%s: the editor holds %+v, want the one element", tc.name, got)
			continue
		}
		if got[0].ID != el.ID {
			t.Errorf("%s: the element came back as %v, want %v", tc.name, got[0].ID, el.ID)
		}
		if body := got[0].Text(); body != "@main.go" {
			t.Errorf("%s: the element now covers %q", tc.name, body)
		}
	}
}

func TestElementsSurviveALineBreakAboveThem(t *testing.T) {
	e := editorWith("")
	el := e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "@main.go"})
	e.SetCursor(text.Position{})
	e.Insert("first\n")

	got := e.Elements()
	if len(got) != 1 {
		t.Fatalf("the editor holds %+v", got)
	}
	if got[0].Line != 1 || got[0].Start != 0 {
		t.Errorf("the element is at line %d column %d, want 1:0", got[0].Line, got[0].Start)
	}
	if got[0].ID != el.ID {
		t.Errorf("identity changed to %v", got[0].ID)
	}
}

// TestTypingIntoAnElementDropsIt. Text typed into the middle of one names something
// else, and a chip that still looks like a file and points at half of one is worse
// than no chip.
func TestTypingIntoAnElementDropsIt(t *testing.T) {
	e := editorWith("")
	e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "@main.go"})
	// SetCursor snaps out of an element, so the text goes in through the API that
	// does not.
	e.Replace(0, 3, 3, "XX")

	if got := e.Elements(); len(got) != 0 {
		t.Errorf("the editor still holds %+v after being typed into", got)
	}
	if got, want := e.Text(), "@maXXin.go "; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}

func TestRemoveElement(t *testing.T) {
	e := editorWith("")
	first := e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "@one.go"})
	e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "@two.go"})

	if !e.RemoveElement(first.ID) {
		t.Fatal("removing an element that is there reported false")
	}
	if got, want := e.Text(), "@two.go "; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
	if got := e.Elements(); len(got) != 1 {
		t.Fatalf("the editor holds %+v, want one", got)
	}
	if e.RemoveElement(base.ElementID{}) {
		t.Error("removing an element that is not there reported true")
	}
}

// TestUndoGivesBackTheSameElement, not one that looks like it. Two chips with the
// same words are two different things, and a program keying its own record by
// identity would be given back the wrong record.
func TestUndoGivesBackTheSameElement(t *testing.T) {
	e := editorWith("")
	el := e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "@main.go"})
	e.RemoveElement(el.ID)
	if got := e.Elements(); len(got) != 0 {
		t.Fatalf("the element survived being removed: %+v", got)
	}

	e.Undo()
	got := e.Elements()
	if len(got) != 1 {
		t.Fatalf("undo gave back %+v, want the element", got)
	}
	if got[0].ID != el.ID {
		t.Errorf("undo gave back identity %v, want %v", got[0].ID, el.ID)
	}
}

func TestElementsAreReportedInOrder(t *testing.T) {
	e := editorWith("")
	e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "@b.go"})
	e.SetCursor(text.Position{})
	e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "@a.go"})

	got := e.Elements()
	if len(got) != 2 {
		t.Fatalf("the editor holds %+v", got)
	}
	if got[0].Text() != "@a.go" || got[1].Text() != "@b.go" {
		t.Errorf("in the order %q then %q, want a then b", got[0].Text(), got[1].Text())
	}
}

func TestElementsAreACopy(t *testing.T) {
	e := editorWith("")
	e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "@main.go"})
	got := e.Elements()
	got[0].Start = 99

	if again := e.Elements(); again[0].Start != 0 {
		t.Errorf("writing to the returned slice moved the element to %d", again[0].Start)
	}
}

func TestInsertingNoElementDoesNothing(t *testing.T) {
	e := editorWith("text")
	if el := e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: ""}); el.ID != (base.ElementID{}) {
		t.Errorf("an element of no text was given identity %v", el.ID)
	}
	if got := e.Text(); got != "text" {
		t.Errorf("text = %q", got)
	}
}

func TestElementTextOfSomethingThatIsNotThere(t *testing.T) {
	for _, el := range []base.Element{
		{Line: 9, Start: 0, End: 2},
		{Line: 0, Start: -1, End: 2},
		{Line: 0, Start: 0, End: 99},
		{Line: 0, Start: 3, End: 3},
	} {
		if got := el.Text(); got != "" {
			t.Errorf("%+v reported the text %q", el, got)
		}
	}
}

// TestElementsSurviveEveryWayOfMoving. Selecting is movement with shift, so each of
// these has to leave the element where it is and the identity as it was.
func TestElementsSurviveEveryWayOfMoving(t *testing.T) {
	e := editorWith("")
	el := e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "@main.go"})
	e.Insert("tail\nsecond line")

	for _, key := range []input.Key{
		{Code: input.Up},
		{Code: input.Down},
		{Code: input.Left},
		{Code: input.Right},
		{Code: input.Character, Rune: 'b', Mods: input.Alt},
		{Code: input.Character, Rune: 'f', Mods: input.Alt},
		{Code: input.Character, Rune: 'a', Mods: input.Ctrl},
		{Code: input.Character, Rune: 'e', Mods: input.Ctrl},
		shift(input.Left), shift(input.Right), shift(input.Up), shift(input.Down),
	} {
		e.Bindings().Handle(key)
	}
	got := e.Elements()
	if len(got) != 1 || got[0].ID != el.ID {
		t.Fatalf("after moving about, the editor holds %+v", got)
	}
	if text := got[0].Text(); text != "@main.go" {
		t.Errorf("the element covers %q", text)
	}
}

func TestKillingALineTakesTheElementsOnIt(t *testing.T) {
	e := editorWith("")
	e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "@main.go"})
	e.SetCursor(text.Position{})
	e.KillToEnd()

	if got := e.Elements(); len(got) != 0 {
		t.Errorf("the editor still holds %+v after the line was killed", got)
	}
}

func TestDeletingAWordTakesAnAtomicElementWhole(t *testing.T) {
	e := editorWith("")
	e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "@main.go"})
	e.DeleteWordBack()

	if got := e.Text(); got != "" {
		t.Errorf("text = %q, want the whole element gone", got)
	}
	if got := e.Elements(); len(got) != 0 {
		t.Errorf("the editor still holds %+v after the element was deleted", got)
	}
}

func TestJoiningLinesKeepsAnElementBelow(t *testing.T) {
	e := editorWith("first\n")
	e.SetCursor(text.Position{Line: 1})
	el := e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "@main.go"})

	// Backspace at the start of the second line joins it onto the first.
	e.SetCursor(text.Position{Line: 1})
	e.Bindings().Handle(input.Key{Code: input.Backspace})

	got := e.Elements()
	if len(got) != 1 || got[0].ID != el.ID {
		t.Fatalf("the editor holds %+v", got)
	}
	if got[0].Line != 0 || got[0].Start != len("first") {
		t.Errorf("the element is at %d:%d, want 0:%d", got[0].Line, got[0].Start, len("first"))
	}
}

// TestTheCursorCanSitOnEitherSideOfAnElement. Both ends are places a cursor may be;
// only what is between them is not. A cursor that skipped the near side could never
// type in front of an element.
func TestTheCursorCanSitOnEitherSideOfAnElement(t *testing.T) {
	e := editorWith("")
	e.Insert("say ")
	e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "@main.go"})
	e.SetCursor(text.Position{})

	// Right along "say " lands on the element's near side, not past it.
	for range 4 {
		e.Bindings().Handle(input.Key{Code: input.Right})
	}
	if col := e.Cursor().Byte; col != len("say ") {
		t.Fatalf("the cursor is at column %d, want the near side of the element", col)
	}
	e.Insert("X")
	if got, want := e.Text(), "say X@main.go "; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
	if got := e.Elements(); len(got) != 1 {
		t.Errorf("typing in front of the element disturbed it: %+v", got)
	}
}

func TestReplacingTheWholeTextReleasesItsElements(t *testing.T) {
	for name, replace := range map[string]func(*base.Editor){
		"SetText": func(e *base.Editor) { e.SetText("@main.go ") },
		"Clear":   func(e *base.Editor) { e.Clear() },
	} {
		t.Run(name, func(t *testing.T) {
			e := editorWith("")
			before := e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "@main.go"})

			replace(e)
			if got := e.Elements(); len(got) != 0 {
				t.Fatalf("whole-text replacement retained elements: %+v", got)
			}

			e.Undo()
			got := e.Elements()
			if len(got) != 1 || got[0].ID != before.ID || got[0].Text() != "@main.go" {
				t.Fatalf("undo restored the text without its element identity: %+v", got)
			}
		})
	}
}

func TestAnElementBeginsWhereACellBegins(t *testing.T) {
	// An element is one contiguous run of cells and a run of cells begins at a
	// grapheme boundary. Without that, its first cell is shared with a character it
	// does not own: removing the element leaves a mark behind on that character,
	// which is exactly the fragment atomicity exists to prevent.
	for _, tc := range []struct {
		name string
		text string
		body string
		want string
	}{
		{
			name: "a body that joins whatever is in front of it",
			text: "abc",
			body: "́def",
			want: "abcdef ",
		},
		{
			name: "a body that joins only this neighbour",
			text: "\U0001F1EF",
			body: "\U0001F1F5x",
			want: "\U0001F1EF \U0001F1F5x ",
		},
		{
			name: "a boundary moves without changing the cluster count",
			text: "🇦",
			body: "🇦🇧",
			want: "🇦 🇦🇧 ",
		},
		{
			name: "complete flags keep their boundary",
			text: "🇦🇧",
			body: "🇨🇩",
			want: "🇦🇧🇨🇩 ",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := base.NewEditor(base.EditorConfig{})
			e.SetText(tc.text)
			e.SetCursor(text.Position{Byte: len(tc.text)})
			unsubscribe := e.Session().Subscribe(func(base.ChangeMap) {
				for _, element := range e.Elements() {
					if boundaries := boundariesOf(e.Text()); !boundaries[element.Start] || !boundaries[element.End] {
						t.Fatalf("subscriber saw element %+v inside a grapheme of %q", element, e.Text())
					}
				}
			})
			defer unsubscribe()
			element := e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: 0, Text: tc.body})
			if e.Text() != tc.want {
				t.Fatalf("text = %q, want %q", e.Text(), tc.want)
			}
			if got := boundariesOf(e.Text()); !got[element.Start] || !got[element.End] {
				t.Fatalf("element %d..%d does not stand on cell boundaries of %q",
					element.Start, element.End, e.Text())
			}
			if el, ok := e.ElementAt(text.Position{Byte: element.Start}); !ok || el.ID != element.ID {
				t.Fatalf("the element is not at its own start")
			}
		})
	}
}

func boundariesOf(s string) map[int]bool {
	at := map[int]bool{0: true, len(s): true}
	for start, cluster := range text.Clusters(s) {
		at[start] = true
		at[start+len(cluster)] = true
	}
	return at
}

func TestAnElementHasABoundaryAtBothEnds(t *testing.T) {
	// The front was checked and the back was not, so a label ending in a prepended
	// mark took the separator after it into its own cluster.
	e := editorWith("")
	el := e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "1\u0605"})

	if got := el.Text(); got != "1" {
		t.Fatalf("element text = %q, want the part of the label that can end a run of cells", got)
	}
	for _, at := range []int{el.Start, el.End} {
		if !onClusterBoundary(e.Text(), at) {
			t.Fatalf("element %+v ends inside a grapheme cluster of %q", el, e.Text())
		}
	}
	// A label that is nothing but such a mark is no label at all.
	if got := e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "\u0605"}); got.ID != (base.ElementID{}) {
		t.Fatalf("a label with no run of cells in it became element %+v", got)
	}
}

func TestAnEditThatJoinsAnElementToWhatIsBesideItLeavesNoFragment(t *testing.T) {
	// Insertion refuses to put an element where it would join what precedes it, and
	// that was where the rule stopped: deleting the plain space between two regional
	// indicators does the same thing without touching a byte of the element.
	e := editorWith("\U0001F1EF") // a lone regional indicator, J
	e.SetCursor(text.Position{Byte: len("\U0001F1EF")})
	el := e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "\U0001F1F5x"}) // P and a letter
	if got := e.Text(); got != "\U0001F1EF \U0001F1F5x " {
		t.Fatalf("text = %q, want the element kept apart from what precedes it", got)
	}
	if got := el.Text(); got != "\U0001F1F5x" {
		t.Fatalf("element text = %q", got)
	}

	e.SetCursor(text.Position{Byte: len("\U0001F1EF ")}) // just after the separator
	e.DeleteBack()

	if got := e.Text(); got != "\U0001F1EF\U0001F1F5x " {
		t.Fatalf("text after deleting the separator = %q", got)
	}
	for _, el := range e.Elements() {
		if !onClusterBoundary(e.Text(), el.Start) || !onClusterBoundary(e.Text(), el.End) {
			t.Fatalf("element %+v ends inside a grapheme cluster of %q", el, e.Text())
		}
	}
	if got := e.Elements(); len(got) != 0 {
		t.Fatalf("elements = %+v, want the one the merge destroyed to be gone", got)
	}

	// Undo restores the document the element was still an element in, so it restores
	// the element: an identity ends with the edit that ended it and not before.
	e.Undo()
	if got := e.Text(); got != "\U0001F1EF \U0001F1F5x " {
		t.Fatalf("undo left %q", got)
	}
	restored := e.Elements()
	if len(restored) != 1 || restored[0].ID != el.ID {
		t.Fatalf("undo restored %+v, want the element that was there", restored)
	}
}

func onClusterBoundary(s string, at int) bool {
	if at == 0 || at == len(s) {
		return true
	}
	for start := range text.Clusters(s) {
		if start == at {
			return true
		}
	}
	return false
}

func TestAdjacentElementsShareACaretBoundary(t *testing.T) {
	e := base.NewEditor(base.EditorConfig{})
	e.ResetContent("top\n\nbottom", []base.InlineElement{
		{At: 4, Spec: base.ElementSpec{Text: "@left"}},
		{At: 4, Spec: base.ElementSpec{Text: "@right"}},
	})
	e.Insert("!")
	between := text.Position{Line: 1, Byte: len("@left")}
	e.SetCursor(between)
	if got := e.Cursor(); got != between {
		t.Fatalf("caret at shared edge = %+v", got)
	}
	hit, ok := e.ElementAt(between)
	if !ok || hit.Text() != "@right" {
		t.Fatalf("element at shared edge = %+v, %v", hit, ok)
	}
	if _, ok := e.TokenAtCursor(base.Trigger{Prefix: "@"}); ok {
		t.Fatal("completion offered inside atomic text")
	}
	e.MoveRight()
	if got := e.Cursor().Byte; got != hit.End {
		t.Fatalf("moved to %d, want %d", got, hit.End)
	}
	e.Insert(" @ok")
	if token, ok := e.TokenAtCursor(base.Trigger{Prefix: "@"}); !ok || token.Query != "ok" {
		t.Fatalf("plain text after adjacent elements = %+v, %v", token, ok)
	}
}
