package base_test

import (
	"image"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

type cellReader interface {
	CellAt(x, y int) (grid.Cell, bool)
}

func cellAt(r cellReader, x, y int) grid.Cell {
	cell, ok := r.CellAt(x, y)
	if !ok {
		panic("test read outside grid")
	}
	return cell
}

var (
	file    = base.Trigger{Prefix: "@"}
	command = base.Trigger{Prefix: "/", AtStart: true}
)

// paint draws a widget into a surface of the given size and returns what it looks
// like, one string per row with a dot for a blank cell.
func paint(w, h int, draw func(grid.View)) []string {
	s := grid.NewSurface(w, h)
	draw(s.View())
	rows := make([]string, 0, h)
	for y := range h {
		var b strings.Builder
		for x := range w {
			c := cellAt(s, x, y)
			switch {
			case c.Width() == 0:
			case c.Content() == "":
				b.WriteByte('.')
			default:
				b.WriteString(c.Content())
			}
		}
		rows = append(rows, b.String())
	}
	return rows
}

// paintWidget draws one complete logical component frame through its composition
// root, so routing snapshots are committed exactly as they are in a program.
func paintWidget(scenes *scenetest.Scope, w, h int, widget any) []string {
	return paint(w, h, scenes.Mount(widget).Draw)
}

// transcriptFrame is the one test path for establishing and drawing transcript
// geometry. Tests deliberately go through Root rather than growing privileged
// alternatives to the frame transaction used by applications.
type transcriptFrame struct {
	transcript *base.Transcript
	width      int
	from       int
	draw       bool
	layout     base.TranscriptLayout
}

func (f *transcriptFrame) Element() scene.Element {
	element := f.transcript.Element()
	if !element.Alive() {
		element.SetPaint(f.Draw)
	}
	return element
}

func (f *transcriptFrame) Draw(frame scene.Frame) {
	if f.draw {
		width, height := frame.Size()
		if width <= 0 || height <= 0 {
			return
		}
	}
	f.layout = f.transcript.Stage(frame, f.width)
	if f.draw {
		f.layout.Draw(frame.View, f.from)
	}
}

func stageTranscript(transcript *base.Transcript, width int) base.TranscriptLayout {
	scenes := scenetest.New()
	defer scenes.Close()

	frame := &transcriptFrame{transcript: transcript, width: width}
	root := scenes.Mount(frame)
	root.Draw(grid.NewSurface(max(width, 1), 1).View())
	return frame.layout
}

func transcriptLayout(transcript *base.Transcript) base.TranscriptLayout {
	width := 0
	if transcript != nil {
		width = transcript.Layout().Width()
	}
	return stageTranscript(transcript, width)
}

type scrollFrame struct {
	scroll        *base.Scroll
	total, window int
}

func (f scrollFrame) Draw(frame scene.Frame) {
	f.scroll.Stage(frame, f.total, f.window)
}

func stageScroll(scenes *scenetest.Scope, scroll *base.Scroll, total, window int) {
	scenes.Mount(scrollFrame{scroll: scroll, total: total, window: window}).Draw(
		grid.NewSurface(1, max(window, 1)).View(),
	)
}

func equalRows(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("drawn %d rows:\n%q\nwant %d rows:\n%q", len(got), got, len(want), want)
	}
}

func key(code input.Code) input.Event { return input.Key{Code: code} }

func offer(c *base.Completion, texts ...string) base.Token {
	token := base.Token{Start: 1, End: 4, Query: "src", Trigger: file}
	candidates := make([]base.Candidate, len(texts))
	for i, s := range texts {
		candidates[i] = base.Candidate{Text: s}
	}
	c.Offer(token, candidates)
	return token
}

func typeText(e *base.Editor, s string) {
	for _, r := range s {
		e.Handle(input.Key{Code: input.Character, Rune: r})
	}
}

func ctrlKey(r rune) input.Event {
	return input.Key{Code: input.Character, Rune: r, Mods: input.Ctrl}
}

func altKey(r rune) input.Event {
	return input.Key{Code: input.Character, Rune: r, Mods: input.Alt}
}

// The screen owns cursor placement; observing it exercises the same projection
// boundary as a terminal instead of reading editor-internal geometry.
func cursorAt(scenes *scenetest.Scope, e *base.Editor, w, h int) (int, int) {
	screen := grid.NewScreen(w, h)
	scenes.Mount(e).Draw(screen.Frame())
	at := screen.Cursor()
	return at.Pos.Y, at.Pos.X
}

func wheel(action input.MouseAction) input.Event {
	return input.Mouse{Action: action}
}

func items(n int) []string {
	out := make([]string, n)
	for i := range n {
		out[i] = "item" + strconv.Itoa(i)
	}
	return out
}

// newList builds a list that draws each item as its text, marking the selected one.

func newList(n int) *base.List[string] {
	list := base.NewList(base.ListConfig[string]{
		Keys: base.DefaultListKeys(),
		Row: func(v grid.View, _ int, item string, selected bool) {
			prefix := " "
			if selected {
				prefix = ">"
			}
			v.Text(0, 0, prefix+item, grid.Style{})
		},
	})
	list.SetItems(items(n))
	return list
}

func press(x, y int, action input.MouseAction, button input.Button) input.Event {
	return input.Mouse{Pos: image.Pt(x, y), Action: action, Button: button}
}

func TestAWidgetAnswersToTheNameOfWhatItDoes(t *testing.T) {
	// The other half of a keymap. A widget names what it can do and answers to the
	// name, which is what lets an action be reached from somewhere that is not the
	// keyboard — a menu, a command typed by name, or a test that presses nothing.
	e := &base.Editor{}
	e.Insert("hello world")
	if !e.Do(base.MoveLineStart) {
		t.Fatal("the editor did not know an action it documents")
	}
	if col := e.Cursor().Byte; col != 0 {
		t.Fatalf("cursor at %d, want the start of the line", col)
	}
	if e.Do("fly") {
		t.Fatal("the editor claimed an action nobody taught it")
	}
}

func TestOneKeyCanBeReboundWithoutReplacingTheRest(t *testing.T) {
	// The whole point of the split: what a field can do and what produces it are two
	// tables, and moving one keystroke leaves the other twenty alone.
	keys := base.DefaultEditorKeys()
	keys.Bind(base.DeleteWordBack, input.Ctrl.Rune('q'))

	e := base.NewEditor(base.EditorConfig{Keys: keys})
	e.Insert("one two")
	if !e.Handle(input.Key{Code: input.Character, Rune: 'q', Mods: input.Ctrl}) {
		t.Fatal("the rebound key did nothing")
	}
	if got := e.Text(); got != "one " {
		t.Fatalf("text = %q, want the last word gone", got)
	}
	// And everything that was not rebound still works.
	if !e.Handle(input.Key{Code: input.Character, Rune: 'w', Mods: input.Ctrl}) || e.Text() != "" {
		t.Fatalf("text = %q, want the original binding untouched", e.Text())
	}
}

func TestAHintReadsTheKeyOutOfTheMapThatBoundIt(t *testing.T) {
	// A hint and a handler that are told the same fact twice are a hint that goes
	// stale. There is one table, and the hint row asks it.
	keys := base.DefaultEditorKeys()
	bound := keys.Keys(base.DeleteWordBack)
	if len(bound) != 2 {
		t.Fatalf("delete-word-back has %d bindings, want the two a terminal sends", len(bound))
	}
	if got := bound[0].String(); got != "ctrl+w" {
		t.Errorf("first binding = %q, want the one that works everywhere", got)
	}
	if got := base.DeleteWordBack.String(); got != "delete-word-back" {
		t.Errorf("what it does = %q", got)
	}
}

func TestTokenAt(t *testing.T) {
	for _, tc := range []struct {
		what     string
		line     string
		cursor   int
		triggers []base.Trigger
		want     string // "start:end:query" or "" for no token
	}{
		{"a mention being typed", "look at @src/ma", 15, []base.Trigger{file}, "9:15:src/ma"},
		{"the prefix alone", "@", 1, []base.Trigger{file}, "1:1:"},
		{"a command at the start", "/hel", 4, []base.Trigger{command}, "1:4:hel"},
		{"a command not at the start", "and /hel", 8, []base.Trigger{command}, ""},
		{"a slash inside a path", "@src/ma", 7, []base.Trigger{file, command}, "1:7:src/ma"},
		{
			"the rightmost trigger wins", "/open @src", 10,
			[]base.Trigger{file, command},
			"7:10:src",
		},
		{"an email address", "write to me@example.com", 23, []base.Trigger{file}, ""},
		{"the cursor before the trigger", "@src", 0, []base.Trigger{file}, ""},
		{
			"the cursor inside the token replaces all of it", "@source", 4,
			[]base.Trigger{file},
			"1:7:sou",
		},
		{"the cursor past the token", "@src and more", 9, []base.Trigger{file}, ""},
		{"a token that ends at a space", "@src more", 4, []base.Trigger{file}, "1:4:src"},
		{"nothing to complete", "just words", 10, []base.Trigger{file, command}, ""},
		{"no triggers at all", "@src", 4, nil, ""},
		{"an empty trigger", "@src", 4, []base.Trigger{{}}, ""},
	} {
		token, ok := base.TokenAt(tc.line, tc.cursor, tc.triggers...)
		got := ""
		if ok {
			got = strings.Join([]string{
				strconv.Itoa(token.Start), strconv.Itoa(token.End), token.Query,
			}, ":")
		}
		if got != tc.want {
			t.Errorf("%s: base.TokenAt(%q, %d) = %q, want %q", tc.what, tc.line, tc.cursor, got, tc.want)
		}
	}
}

func TestTokenAtRejectsOutOfRangeCursor(t *testing.T) {
	// A cursor from somewhere that has since changed the text must not index out of it.
	for _, cursor := range []int{-5, 100} {
		if _, ok := base.TokenAt("@src", cursor, file); ok {
			t.Errorf("cursor %d found a token", cursor)
		}
	}
}

// offer opens a completion on a token with plain candidates.

func TestAnEmptyOfferIsADismissal(t *testing.T) {
	// A popup with nothing in it is a popup in the way.
	var c base.Completion
	offer(&c, "one")
	c.Offer(base.Token{}, nil)
	if c.Open() {
		t.Fatal("an offer of nothing left the completion open")
	}
	if c.HeightForWidth(20) != 0 {
		t.Fatal("a closed completion asked for room")
	}
}

func TestAClosedCompletionAnswersNothing(t *testing.T) {
	// It would be a completion with opinions about text it is not offering anything for.
	var c base.Completion
	c.SetAccept(func(base.Candidate, base.Token) { t.Fatal("a closed completion accepted") })
	for _, ev := range []input.Event{
		input.Key{Code: input.Down},
		input.Key{Code: input.Tab},
		input.Key{Code: input.Esc},
		input.Key{Code: input.Enter},
	} {
		if c.Handle(ev) {
			t.Errorf("a closed completion consumed %v", ev)
		}
	}
}

func TestCompletionOwnsCandidateMatchOffsets(t *testing.T) {
	var completion base.Completion
	matched := []int{1}
	completion.Offer(base.Token{Query: "a"}, []base.Candidate{{Text: "alpha", Matched: matched}})
	matched[0] = 4

	candidate, ok := completion.Current()
	if !ok || !reflect.DeepEqual(candidate.Matched, []int{1}) {
		t.Fatalf("current candidate has offsets %v, want the offered snapshot", candidate.Matched)
	}
	candidate.Matched[0] = 3
	candidate, _ = completion.Current()
	if !reflect.DeepEqual(candidate.Matched, []int{1}) {
		t.Fatalf("changing Current changed the stored offsets to %v", candidate.Matched)
	}

	if !completion.Dismiss() {
		t.Fatal("ordinary dismissal lost its ownership")
	}
	if _, ok := completion.Token(); ok {
		t.Fatal("dismissed completion still reports a token")
	}
}

func TestAcceptingReportsTheCandidateAndTheTokenItReplaces(t *testing.T) {
	var c base.Completion
	var got base.Candidate
	var at base.Token
	c.SetAccept(func(candidate base.Candidate, token base.Token) { got, at = candidate, token })
	token := offer(&c, "src/one.go", "src/two.go")

	c.Handle(input.Key{Code: input.Down})
	if !c.Handle(input.Key{Code: input.Tab}) {
		t.Fatal("accepting was not handled")
	}
	if got.Text != "src/two.go" {
		t.Fatalf("accepted %q, want the one under the cursor", got.Text)
	}
	if at != token {
		t.Fatalf("token = %+v, want %+v", at, token)
	}
	if c.Open() {
		t.Fatal("the completion stayed open after accepting")
	}
}

func TestAcceptingClosesBeforeTheCallbackRuns(t *testing.T) {
	// The callback is about to change the text the token came from, and that change
	// must not read as another query for a completion that is still open.
	var c base.Completion
	openDuring := true
	c.SetAccept(func(base.Candidate, base.Token) { openDuring = c.Open() })
	offer(&c, "one")
	c.Handle(input.Key{Code: input.Tab})
	if openDuring {
		t.Fatal("the completion was still open while the text was being changed")
	}
}

func TestWithNowhereToSendItAcceptingIsNotConsumed(t *testing.T) {
	// A key swallowed by a widget that then does nothing with it is a key the user
	// pressed for no reason.
	var c base.Completion
	offer(&c, "one")
	if c.Handle(input.Key{Code: input.Tab}) {
		t.Fatal("accepting was consumed with nothing to accept into")
	}
	if !c.Open() {
		t.Fatal("the completion closed anyway")
	}
}

func TestDismissing(t *testing.T) {
	var c base.Completion
	offer(&c, "one", "two")
	if !c.Handle(input.Key{Code: input.Esc}) {
		t.Fatal("escape was not handled")
	}
	if c.Open() {
		t.Fatal("escape left the completion open")
	}
}

func TestMovingThroughTheCandidates(t *testing.T) {
	var c base.Completion
	offer(&c, "one", "two", "three")
	if got, _ := c.Current(); got.Text != "one" {
		t.Fatalf("opens on %q, want the first", got.Text)
	}
	c.Handle(input.Key{Code: input.Down})
	c.Handle(input.Key{Code: input.Down})
	if got, _ := c.Current(); got.Text != "three" {
		t.Fatalf("after two moves down = %q", got.Text)
	}
	// Not past the end: the list does not wrap, because in a long one wrapping loses
	// the reader's place.
	c.Handle(input.Key{Code: input.Down})
	if got, _ := c.Current(); got.Text != "three" {
		t.Fatalf("moved past the last candidate to %q", got.Text)
	}
}

func TestANewOfferStartsAtTheFirstCandidate(t *testing.T) {
	// The query changed, so which candidate was under the cursor answers a question
	// nobody asked.
	var c base.Completion
	offer(&c, "one", "two")
	c.Handle(input.Key{Code: input.Down})
	offer(&c, "alpha", "beta")
	if got, _ := c.Current(); got.Text != "alpha" {
		t.Fatalf("a new offer opens on %q, want the first", got.Text)
	}
}

func TestTheMeasuredHeightIsARowPerCandidateUpToTheCap(t *testing.T) {
	var c base.Completion
	c.SetMaxRows(3)
	offer(&c, "one", "two")
	if got := c.HeightForWidth(20); got != 2 {
		t.Fatalf("height = %d, want a row each", got)
	}
	offer(&c, "one", "two", "three", "four", "five")
	if got := c.HeightForWidth(20); got != 3 {
		t.Fatalf("height = %d, want the cap", got)
	}
}

func TestTheWidthFitsTheWidestRow(t *testing.T) {
	var c base.Completion
	c.Offer(base.Token{}, []base.Candidate{
		{Text: "short"},
		{Text: "much longer one", Detail: "dir"},
	})
	if got, want := c.Width(), len("much longer one")+2+len("dir"); got != want {
		t.Fatalf("width = %d, want %d", got, want)
	}
}

func TestARowShowsItsLabelAndDetail(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	var c base.Completion
	c.Offer(base.Token{}, []base.Candidate{{Text: "src/main.go", Label: "main.go", Detail: "src"}})
	rows := paintWidget(scenes, 20, 1, &c)
	if !strings.Contains(rows[0], "main.go") {
		t.Fatalf("row = %q, want the label rather than the text", rows[0])
	}
	if !strings.HasSuffix(strings.TrimRight(rows[0], "."), "src") {
		t.Fatalf("row = %q, want the detail on the right", rows[0])
	}
}

func TestARowWithNoLabelShowsWhatItWouldInsert(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	var c base.Completion
	c.Offer(base.Token{}, []base.Candidate{{Text: "insert-me"}})
	if rows := paintWidget(scenes, 20, 1, &c); !strings.Contains(rows[0], "insert-me") {
		t.Fatalf("row = %q", rows[0])
	}
}

func TestTheMatchedCharactersArePickedOut(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	var c base.Completion
	cLook := c.Look()
	cLook.Accent = grid.Style{Attr: grid.Bold}
	c.SetLook(cLook)
	c.Offer(base.Token{}, []base.Candidate{{Text: "status", Matched: []int{0, 1}}})

	s := grid.NewSurface(20, 1)
	scenes.Mount(&c).Draw(s.View())
	for x, want := range []bool{true, true, false, false, false, false} {
		if got := cellAt(s, x, 0).Style.Attr.Has(grid.Bold); got != want {
			t.Errorf("column %d emphasised = %v, want %v", x, got, want)
		}
	}
}

func TestAMatchInsideAClusterEmphasisesTheWholeCluster(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	// A pattern character can match a combining mark, whose offset is inside the
	// cluster rather than at its start. Testing for equality there would leave the
	// character the reader sees unhighlighted.
	var c base.Completion
	cLook := c.Look()
	cLook.Accent = grid.Style{Attr: grid.Bold}
	c.SetLook(cLook)
	// "e" plus a combining acute: one cluster, two runes, the mark at offset 1.
	c.Offer(base.Token{}, []base.Candidate{{Text: "éx", Matched: []int{1}}})

	s := grid.NewSurface(10, 1)
	scenes.Mount(&c).Draw(s.View())
	if !cellAt(s, 0, 0).Style.Attr.Has(grid.Bold) {
		t.Fatal("the matched cluster was not emphasised")
	}
	if cellAt(s, 1, 0).Style.Attr.Has(grid.Bold) {
		t.Fatal("the cluster after the match was emphasised")
	}
}

func TestTheSelectedRowIsTheOneUnderTheCursor(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	var c base.Completion
	cLook := c.Look()
	cLook.Selection = grid.Style{Attr: grid.Reverse}
	c.SetLook(cLook)
	offer(&c, "one", "two")
	c.Handle(input.Key{Code: input.Down})

	s := grid.NewSurface(20, 2)
	scenes.Mount(&c).Draw(s.View())
	if cellAt(s, 0, 0).Style.Attr.Has(grid.Reverse) {
		t.Error("the row that is not selected is drawn as selected")
	}
	if !cellAt(s, 0, 1).Style.Attr.Has(grid.Reverse) {
		t.Error("the selected row is not drawn as selected")
	}
}

func TestADetailWithNoRoomIsDropped(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	// Half a description reads as a broken label. None of this may overflow the row.
	var c base.Completion
	c.Offer(base.Token{}, []base.Candidate{{Text: "a-fairly-long-label", Detail: "and a description"}})
	rows := paintWidget(scenes, 12, 1, &c)
	if len(rows[0]) != 12 {
		t.Fatalf("row = %q, want twelve columns", rows[0])
	}
}

func TestACompletionWithNoRoomDrawsNothing(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	var c base.Completion
	offer(&c, "one", "two")
	for _, size := range [][2]int{{0, 0}, {1, 1}, {4, 1}} {
		paintWidget(scenes, size[0], size[1], &c)
	}
}

func TestAcceptingACompletionIsOneUndoStep(t *testing.T) {
	// Which is the reason base.Editor.Replace exists: taking back one thing the user did
	// should not take two.
	e := &base.Editor{}
	e.SetText("look at @src")
	token, ok := base.TokenAt(e.Text(), len("look at @src"), file)
	if !ok {
		t.Fatal("no token")
	}
	e.Replace(token.Line, token.Start, token.End, "src/main.go")
	if got := e.Text(); got != "look at @src/main.go" {
		t.Fatalf("after accepting = %q", got)
	}
	if col := e.Cursor().Byte; col != len("look at @src/main.go") {
		t.Fatalf("cursor at %d, want after what was put in", col)
	}
	e.Undo()
	if got := e.Text(); got != "look at @src" {
		t.Fatalf("after one undo = %q, want what was there before", got)
	}
}

func TestReplaceIsClampedToTheLine(t *testing.T) {
	e := &base.Editor{}
	e.SetText("abc")
	e.Replace(0, -3, 99, "x")
	if got := e.Text(); got != "x" {
		t.Fatalf("text = %q", got)
	}
}

func TestEditorTyping(t *testing.T) {
	e := &base.Editor{}
	typeText(e, "hello")
	if got := e.Text(); got != "hello" {
		t.Fatalf("text = %q", got)
	}
	col := e.Cursor().Byte
	if col != 5 {
		t.Fatalf("cursor at %d, want the end", col)
	}
}

func TestEditorRefusesControlCharacters(t *testing.T) {
	// A control character has no width and would be dropped at the cell, leaving a
	// cursor position with nothing under it.
	e := &base.Editor{}
	e.InsertRune('\x1b')
	e.InsertRune('\r')
	if !e.Empty() {
		t.Fatalf("text = %q, want nothing", e.Text())
	}
	e.InsertRune('\t')
	if got := e.Text(); got != "\t" {
		t.Fatalf("text = %q, want the tab kept", got)
	}
}

func TestEditorMovesByClusterNotByByteOrRune(t *testing.T) {
	e := &base.Editor{}
	e.Insert("a中b")
	e.MoveLineStart()
	e.MoveRight()
	if col := e.Cursor().Byte; col != 1 {
		t.Fatalf("after one right the cursor is at %d, want past the letter", col)
	}
	e.MoveRight()
	// The wide character is three bytes and one cluster: one press crosses it whole.
	if col := e.Cursor().Byte; col != 4 {
		t.Fatalf("after two rights the cursor is at %d, want past the wide character", col)
	}
	e.MoveLeft()
	if col := e.Cursor().Byte; col != 1 {
		t.Fatalf("after moving back the cursor is at %d", col)
	}
}

func TestEditorCursorSitsOnTheColumnItsCharacterOccupies(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	e := &base.Editor{}
	e.Insert("中文x")
	_, column := cursorAt(scenes, e, 20, 3)
	// Two wide characters are four columns, so the cursor after the letter is at five.
	if column != 5 {
		t.Fatalf("cursor column = %d, want 5", column)
	}
}

func TestEditorNewlineSplitsTheLine(t *testing.T) {
	e := &base.Editor{}
	e.Insert("hello world")
	e.MoveLineStart()
	for range 5 {
		e.MoveRight()
	}
	e.Newline()
	if got := e.Text(); got != "hello\n world" {
		t.Fatalf("text = %q", got)
	}
	line, col := e.Cursor().Line, e.Cursor().Byte
	if line != 1 || col != 0 {
		t.Fatalf("cursor at line %d column %d, want the start of the new line", line, col)
	}
}

func TestEditorPasteArrivesAsText(t *testing.T) {
	// The point of a bracketed paste: what was pasted goes in as it was, newlines and
	// all, rather than being interpreted a keystroke at a time.
	e := &base.Editor{}
	e.Handle(input.Paste{Text: "func main() {\n\tprintln(1)\n}"})
	if got := e.Text(); got != "func main() {\n\tprintln(1)\n}" {
		t.Fatalf("text = %q", got)
	}
	line, col := e.Cursor().Line, e.Cursor().Byte
	if line != 2 || col != 1 {
		t.Fatalf("cursor at line %d column %d, want the end of the paste", line, col)
	}
}

func TestEditorBackspaceJoinsLines(t *testing.T) {
	e := &base.Editor{}
	e.Insert("one\ntwo")
	e.MoveLineStart()
	e.DeleteBack()
	if got := e.Text(); got != "onetwo" {
		t.Fatalf("text = %q", got)
	}
	if col := e.Cursor().Byte; col != 3 {
		t.Fatalf("cursor at %d, want where the join happened", col)
	}
}

func TestEditorBackspaceAtTheVeryStartDoesNothing(t *testing.T) {
	e := &base.Editor{}
	e.Insert("x")
	e.MoveLineStart()
	e.DeleteBack()
	if got := e.Text(); got != "x" {
		t.Fatalf("text = %q, want it untouched", got)
	}
}

func TestEditorDeleteForwardJoinsTheLineBelow(t *testing.T) {
	e := &base.Editor{}
	e.Insert("one\ntwo")
	e.MoveLineStart()
	e.MoveUp()
	e.MoveLineEnd()
	e.DeleteForward()
	if got := e.Text(); got != "onetwo" {
		t.Fatalf("text = %q", got)
	}
}

func TestEditorWordMotions(t *testing.T) {
	e := &base.Editor{}
	e.Insert("alpha beta_two  gamma")
	e.MoveLineEnd()

	e.MoveWordLeft()
	if col := e.Cursor().Byte; col != len("alpha beta_two  ") {
		t.Fatalf("cursor at %d, want the start of the last word", col)
	}
	e.MoveWordLeft()
	// The underscore is part of a word, so a word motion in code stops where a reader
	// expects rather than in the middle of an identifier.
	if col := e.Cursor().Byte; col != len("alpha ") {
		t.Fatalf("cursor at %d, want the start of the identifier", col)
	}
	e.MoveWordRight()
	if col := e.Cursor().Byte; col != len("alpha beta_two") {
		t.Fatalf("cursor at %d, want past the identifier", col)
	}
}

func TestEditorDeleteWordBack(t *testing.T) {
	e := &base.Editor{}
	e.Insert("one two three")
	e.Handle(ctrlKey('w'))
	if got := e.Text(); got != "one two " {
		t.Fatalf("text = %q", got)
	}
	// What it removed is kept, so it can be put back.
	e.Handle(ctrlKey('y'))
	if got := e.Text(); got != "one two three" {
		t.Fatalf("text after putting it back = %q", got)
	}
}

func TestEditorKillToEndAndBack(t *testing.T) {
	e := &base.Editor{}
	e.Insert("keep this away")
	e.MoveLineStart()
	for range len("keep this ") {
		e.MoveRight()
	}
	e.Handle(ctrlKey('k'))
	if got := e.Text(); got != "keep this " {
		t.Fatalf("text = %q", got)
	}
	e.Handle(ctrlKey('y'))
	if got := e.Text(); got != "keep this away" {
		t.Fatalf("text after putting it back = %q", got)
	}
}

func TestEditorKillToEndSwallowsTheLineBreakWhenThereIsNothingElse(t *testing.T) {
	// What makes repeated presses take a paragraph rather than stop at the first line.
	e := &base.Editor{}
	e.Insert("one\ntwo")
	e.MoveLineStart()
	e.MoveUp()
	e.MoveLineEnd()
	e.Handle(ctrlKey('k'))
	if got := e.Text(); got != "onetwo" {
		t.Fatalf("text = %q", got)
	}
}

func TestEditorKillToStart(t *testing.T) {
	e := &base.Editor{}
	e.Insert("drop this keep")
	e.MoveLineStart()
	for range len("drop this ") {
		e.MoveRight()
	}
	e.Handle(ctrlKey('u'))
	if got := e.Text(); got != "keep" {
		t.Fatalf("text = %q", got)
	}
	if col := e.Cursor().Byte; col != 0 {
		t.Fatalf("cursor at %d, want the start", col)
	}
}

func TestEditorUndoStepsOverAPhraseNotALetter(t *testing.T) {
	// One undo per keystroke would make undo useless in an editor.
	e := &base.Editor{}
	typeText(e, "hello world")
	e.Undo()
	if !e.Empty() {
		t.Fatalf("text after one undo = %q, want the whole phrase gone", e.Text())
	}
}

func TestEditorUndoAndRedo(t *testing.T) {
	e := &base.Editor{}
	typeText(e, "first")
	e.Newline()
	typeText(e, "second")

	e.Undo()
	if got := e.Text(); got != "first\n" {
		t.Fatalf("after one undo = %q", got)
	}
	e.Undo()
	if got := e.Text(); got != "first" {
		t.Fatalf("after two undos = %q", got)
	}
	e.Redo()
	if got := e.Text(); got != "first\n" {
		t.Fatalf("after redo = %q", got)
	}
	// A change after an undo abandons the redo history, which is what every editor
	// does and what stops a redo from resurrecting text the user has moved past.
	typeText(e, "third")
	e.Redo()
	if got := e.Text(); got != "first\nthird" {
		t.Fatalf("redo after a new change = %q, want it to have done nothing", got)
	}
}

func TestEditorVerticalMovementFollowsTheScreenNotTheParagraph(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	// A field that wraps has to move down the screen. Jumping to the next paragraph
	// would move the cursor somewhere the user cannot see the reason for.
	e := &base.Editor{}
	e.Insert("aaa bbb ccc ddd")
	if got := e.HeightForWidth(8); got != 2 {
		t.Fatalf("height at width 8 = %d, want the text wrapped onto 2 rows", got)
	}
	cursorAt(scenes, e, 8, 4)
	e.MoveLineStart()
	cursorAt(scenes, e, 8, 4)

	e.MoveDown()
	row, _ := cursorAt(scenes, e, 8, 4)
	if row != 1 {
		t.Fatalf("after moving down the cursor is on row %d, want the second row", row)
	}
	line := e.Cursor().Line
	if line != 0 {
		t.Fatalf("cursor moved to logical line %d, want it still inside the one paragraph", line)
	}
}

func TestEditorVerticalMovementKeepsItsColumnThroughShortLines(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	// Travelling down through a short line and out the other side has to come back to
	// the column it went in at, or the cursor drifts left and stays there.
	e := &base.Editor{}
	e.Insert("aaaaaaaa\nbb\ncccccccc")
	e.MoveLineStart()
	e.SetCursor(base.Caret{Byte: 6})
	cursorAt(scenes, e, 20, 5)

	e.MoveDown()
	if col := e.Cursor().Byte; col != 2 {
		t.Fatalf("on the short line the cursor is at %d, want its end", col)
	}
	e.MoveDown()
	if col := e.Cursor().Byte; col != 6 {
		t.Fatalf("back on a long line the cursor is at %d, want the column it started from", col)
	}
}

func TestEditorVerticalMovementStopsAtTheEnds(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	e := &base.Editor{}
	e.Insert("one\ntwo")
	cursorAt(scenes, e, 20, 5)
	e.MoveUp()
	e.MoveUp()
	if line := e.Cursor().Line; line != 0 {
		t.Fatalf("cursor at line %d, want the first", line)
	}
	e.MoveDown()
	e.MoveDown()
	e.MoveDown()
	if line := e.Cursor().Line; line != 1 {
		t.Fatalf("cursor at line %d, want the last", line)
	}
}

func TestEditorMeasuresTheWidthAndItsCap(t *testing.T) {
	e := &base.Editor{}
	e.Insert("one two three four five six seven")
	wide := e.HeightForWidth(40)
	narrow := e.HeightForWidth(10)
	if narrow <= wide {
		t.Fatalf("height at 10 = %d, at 40 = %d, want narrower to be taller", narrow, wide)
	}
	e.SetMaxRows(2)
	if got := e.HeightForWidth(10); got != 2 {
		t.Fatalf("height with a cap of 2 = %d", got)
	}
}

func TestEditorScrollsToKeepTheCursorVisible(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	// A field that jumped to the end would lose the line the user is typing on.
	e := &base.Editor{}
	e.Insert("l1\nl2\nl3\nl4\nl5\nl6")
	row, _ := cursorAt(scenes, e, 20, 3)
	if row < 0 || row > 2 {
		t.Fatalf("cursor is on visible row %d of a 3-row field", row)
	}
	e.SetCursor(base.Caret{})
	row, _ = cursorAt(scenes, e, 20, 3)
	if row != 0 {
		t.Fatalf("after moving to the top the cursor is on row %d", row)
	}
}

func TestEditorPlaceholderIsNotText(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	e := &base.Editor{}
	e.SetPlaceholder("Ask anything")
	rows := paintWidget(scenes, 20, 1, e)
	if !strings.Contains(rows[0], "Ask anything") {
		t.Fatalf("row = %q, want the placeholder", rows[0])
	}
	if !e.Empty() || e.Text() != "" {
		t.Fatalf("text = %q, want the placeholder to be no part of it", e.Text())
	}
	typeText(e, "hi")
	rows = paintWidget(scenes, 20, 1, e)
	if strings.Contains(rows[0], "Ask") {
		t.Fatalf("row = %q, want the placeholder gone once there is text", rows[0])
	}
}

func TestEditorLeavesEnterToItsContainer(t *testing.T) {
	// Whether Enter sends or breaks the line is the container's decision. An editor
	// that swallowed it would take that decision away from every container.
	e := &base.Editor{}
	if e.Handle(input.Key{Code: input.Enter}) {
		t.Fatal("the editor consumed Enter")
	}
	if !e.Empty() {
		t.Fatalf("text = %q, want Enter to have done nothing", e.Text())
	}
	// Alt+Enter is the editor's own way to break a line, which leaves plain Enter free.
	if !e.Handle(input.Key{Code: input.Enter, Mods: input.Alt}) {
		t.Fatal("the editor ignored its newline binding")
	}
	if got := e.Text(); got != "\n" {
		t.Fatalf("text = %q", got)
	}
}

func TestEditorLeavesChordsItHasNoUseForAlone(t *testing.T) {
	e := &base.Editor{}
	for _, ev := range []input.Event{
		ctrlKey('g'),
		ctrlKey('c'),
		altKey('q'),
		input.Key{Code: input.F5},
		input.Key{Code: input.Character, Rune: 'a', Transition: input.Release},
	} {
		if e.Handle(ev) {
			t.Fatalf("the editor consumed %+v", ev)
		}
	}
	if !e.Empty() {
		t.Fatalf("text = %q, want nothing typed", e.Text())
	}
}

func TestEditorAcceptsShiftedCharacters(t *testing.T) {
	e := &base.Editor{}
	e.Handle(input.Key{Code: input.Character, Rune: 'A', Mods: input.Shift})
	if got := e.Text(); got != "A" {
		t.Fatalf("text = %q", got)
	}
}

func TestEditorPrefersTheTextTheTerminalReported(t *testing.T) {
	// The key's own code is the unshifted key on the physical keyboard. On a layout
	// where the key beside "1" produces "@", inserting the code would type "2", so
	// what the terminal says the key produced has to win.
	e := &base.Editor{}
	e.Handle(input.Key{Code: input.Character, Rune: '2', Text: "@"})
	if got := e.Text(); got != "@" {
		t.Fatalf("text = %q, want what the terminal reported", got)
	}
	e.Clear()
	e.Handle(input.Key{Code: input.Character, Text: "中文"})
	if got := e.Text(); got != "中文" {
		t.Fatalf("text = %q, want the reported text", got)
	}
}

func TestTheZeroEditorIsUsable(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	var e base.Editor
	if !e.Empty() {
		t.Fatal("the zero editor is not empty")
	}
	e.Insert("x")
	if got := e.Text(); got != "x" {
		t.Fatalf("text = %q", got)
	}
	// None of this may panic on a field nobody configured.
	e.MoveUp()
	e.MoveDown()
	e.DeleteBack()
	e.Handle(input.Key{Code: input.Left})
	paintWidget(scenes, 10, 2, &e)
}

func TestEditorTextAndDrawnRowsAgree(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	// The invariant the cursor rests on: what the layout says is what is drawn.
	e := &base.Editor{}
	e.Insert("alpha beta gamma delta")
	const width = 12
	rows := paintWidget(scenes, width, e.HeightForWidth(width), e)
	joined := strings.Join(rows, "")
	for _, word := range []string{"alpha", "beta", "gamma", "delta"} {
		if !strings.Contains(joined, word) {
			t.Fatalf("drawn rows %v lost %q", rows, word)
		}
	}
}

func TestAFreshScrollShowsTheStart(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	// Which is what a list of items wants. Following is asked for, not assumed.
	var s base.Scroll
	stageScroll(scenes, &s, 10, 5)
	if s.FollowingEnd() || s.Offset() != 0 {
		t.Fatalf("offset = %d, following = %v, want the start", s.Offset(), s.FollowingEnd())
	}
}

func TestAFollowingScrollStaysAtTheEndAsContentArrives(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	var s base.Scroll
	stageScroll(scenes, &s, 10, 5)
	s.ToBottom()
	if got := s.Offset(); got != 5 {
		t.Fatalf("offset = %d, want the last five rows shown", got)
	}
	stageScroll(scenes, &s, 20, 5)
	if got := s.Offset(); got != 15 {
		t.Fatalf("offset = %d, want to still be showing the end", got)
	}
}

func TestScrollingUpKeepsThePlaceAsContentArrives(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	var s base.Scroll
	stageScroll(scenes, &s, 100, 10)
	s.ToBottom()
	s.By(-20)
	before := s.Offset()
	// Ten more rows arrive while the reader is looking at something further up.
	stageScroll(scenes, &s, 110, 10)
	if got := s.Offset(); got != before {
		t.Fatalf("offset moved from %d to %d as content arrived", before, got)
	}
	if s.FollowingEnd() {
		t.Fatal("scrolled up but still claims to be following the end")
	}
}

func TestScrollClampsToTheContent(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	var s base.Scroll
	stageScroll(scenes, &s, 10, 5)
	s.ToBottom()
	s.By(-1000)
	if got := s.Offset(); got != 0 {
		t.Fatalf("offset = %d, want the start", got)
	}
	s.By(1000)
	if !s.FollowingEnd() || s.Offset() != 5 {
		t.Fatalf("offset = %d, want the end", s.Offset())
	}
	// Content that shrank under a scrolled window must not leave it out of bounds.
	s.By(-3)
	stageScroll(scenes, &s, 6, 5)
	if got := s.Offset(); got > 1 {
		t.Fatalf("offset = %d, want it clamped to the smaller content", got)
	}
}

func TestScrollMovementCannotWrapPastItsBounds(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	maxInt := int(^uint(0) >> 1)
	minInt := -maxInt - 1

	var s base.Scroll
	stageScroll(scenes, &s, maxInt, 2)
	s.By(maxInt)
	if got := s.Offset(); got != maxInt-2 || !s.FollowingEnd() {
		t.Fatalf("largest forward movement stopped at %d (following %v), want %d", got, s.FollowingEnd(), maxInt-2)
	}
	s.By(minInt)
	if got := s.Offset(); got != 0 || s.FollowingEnd() {
		t.Fatalf("largest backward movement stopped at %d (following %v), want the start", got, s.FollowingEnd())
	}

	s.Pages(maxInt)
	if got := s.Offset(); got != maxInt-2 || !s.FollowingEnd() {
		t.Fatalf("largest forward page movement stopped at %d (following %v), want %d", got, s.FollowingEnd(), maxInt-2)
	}
	s.Pages(minInt)
	if got := s.Offset(); got != 0 || s.FollowingEnd() {
		t.Fatalf("largest backward page movement stopped at %d (following %v), want the start", got, s.FollowingEnd())
	}
}

func TestScrollEverythingFitsMeansNoOffset(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	var s base.Scroll
	stageScroll(scenes, &s, 3, 10)
	if got := s.Offset(); got != 0 {
		t.Fatalf("offset = %d, want nothing hidden", got)
	}
	s.By(-5)
	if got := s.Offset(); got != 0 {
		t.Fatalf("offset = %d after scrolling content that fits", got)
	}
}

func TestScrollPagesKeepOneRowOfOverlap(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	var s base.Scroll
	stageScroll(scenes, &s, 100, 10)
	s.ToTop()
	s.Pages(1)
	// Nine rows, not ten: the reader needs one row they recognise on the other side
	// of the jump.
	if got := s.Offset(); got != 9 {
		t.Fatalf("offset after a page = %d, want 9", got)
	}
}

func TestViewportHandlesKeysAndTheWheel(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	content := scene.NewElement(scene.ElementConfig{Measure: func(layout.Axis, int) int { return 100 }})
	viewport := base.NewViewport(base.ViewportConfig{Content: content})
	fixture := scenes.Mount(viewport.Element())
	t.Cleanup(fixture.Root.Close)
	fixture.Draw(grid.NewSurface(20, 10).View())
	focusElement(t, viewport.Element())
	s := viewport.Scroll()
	s.ToTop()

	if !fixture.Handle(key(input.Down)) || s.Offset() != 1 {
		t.Fatalf("offset after one down = %d", s.Offset())
	}
	// One report, not one notch. By default a terminal is assumed to send three
	// reports to a notch worth three rows, so a report is worth one — and a whole
	// notch is three, which is what every other program moves.
	if !fixture.Handle(wheel(input.WheelDown)) || s.Offset() != 1+1 {
		t.Fatalf("offset after one wheel report = %d", s.Offset())
	}
	fixture.Handle(wheel(input.WheelDown))
	fixture.Handle(wheel(input.WheelDown))
	if s.Offset() != 1+3 {
		t.Fatalf("offset after a whole notch = %d, want three rows on from where it began", s.Offset())
	}
	if !fixture.Handle(key(input.End)) || !s.FollowingEnd() {
		t.Fatal("End did not go to the end")
	}
	if !fixture.Handle(key(input.Home)) || s.Offset() != 0 {
		t.Fatal("Home did not go to the start")
	}
	// An event it has no use for carries on to whoever else might want it.
	if fixture.Handle(key(input.Enter)) {
		t.Fatal("the scroll swallowed a key it does nothing with")
	}
	if fixture.Handle(input.Mouse{Action: input.MouseDown}) {
		t.Fatal("the scroll swallowed a click")
	}
}

// items builds a list of numbered strings.

func TestListSelectionMoves(t *testing.T) {
	l := newList(5)
	if got := l.Selected(); got != 0 {
		t.Fatalf("selection starts at %d, want the first item", got)
	}
	l.Handle(key(input.Down))
	l.Handle(key(input.Down))
	if got := l.Selected(); got != 2 {
		t.Fatalf("selection = %d, want 2", got)
	}
	item, ok := l.Current()
	if !ok || item != "item2" {
		t.Fatalf("current = %q, %v", item, ok)
	}
	l.Handle(key(input.End))
	if got := l.Selected(); got != 4 {
		t.Fatalf("selection after End = %d, want the last item", got)
	}
	// Without wrapping the selection stops at the end, because in a long list
	// wrapping loses the user's place.
	l.Handle(key(input.Down))
	if got := l.Selected(); got != 4 {
		t.Fatalf("selection = %d, want it to have stayed at the end", got)
	}
}

func TestListWrapsOnlyWhenAskedTo(t *testing.T) {
	l := newList(3)
	l.SetWrap(true)
	l.Handle(key(input.Up))
	if got := l.Selected(); got != 2 {
		t.Fatalf("selection = %d, want it wrapped to the last item", got)
	}
	l.Handle(key(input.Down))
	if got := l.Selected(); got != 0 {
		t.Fatalf("selection = %d, want it wrapped to the first", got)
	}
}

func TestListMovementKeepsItsDirectionAtIntegerLimits(t *testing.T) {
	maxInt := int(^uint(0) >> 1)
	minInt := -maxInt - 1
	l := newList(3)
	l.Select(1)

	l.Move(maxInt)
	if got := l.Selected(); got != 2 {
		t.Fatalf("largest forward movement stopped at %d, want the end", got)
	}
	l.Move(minInt)
	if got := l.Selected(); got != 0 {
		t.Fatalf("largest backward movement stopped at %d, want the start", got)
	}

	l.SetWrap(true)
	l.Select(1)
	l.Move(maxInt)
	if got := l.Selected(); got != 2 {
		t.Fatalf("largest wrapped forward movement stopped at %d, want 2", got)
	}
	l.Select(1)
	l.Move(minInt)
	if got := l.Selected(); got != 2 {
		t.Fatalf("largest wrapped backward movement stopped at %d, want 2", got)
	}
}

func TestListScrollsToKeepTheSelectionVisible(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	// A selection the user cannot see is one they will act on by mistake.
	l := newList(20)
	rows := paintWidget(scenes, 10, 4, l)
	if !strings.Contains(rows[0], ">item0") {
		t.Fatalf("first frame = %v, want the selection at the top", rows)
	}
	for range 6 {
		l.Handle(key(input.Down))
	}
	rows = paintWidget(scenes, 10, 4, l)
	if !strings.Contains(rows[3], ">item6") {
		t.Fatalf("frame = %v, want the selection scrolled into the last row", rows)
	}
	l.Handle(key(input.Home))
	rows = paintWidget(scenes, 10, 4, l)
	if !strings.Contains(rows[0], ">item0") {
		t.Fatalf("frame = %v, want the view back at the top", rows)
	}
}

func TestListPageMovesByAWindow(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	l := newList(50)
	paintWidget(scenes, 10, 8, l)
	l.Handle(key(input.PageDown))
	if got := l.Selected(); got != 7 {
		t.Fatalf("selection after a page = %d, want a window's worth less one", got)
	}
}

func TestListKeepsItsPlaceWhenTheItemsAreRefreshed(t *testing.T) {
	// A list refreshed while the user is reading it must not jump.
	l := newList(10)
	l.Select(5)
	l.SetItems(items(10))
	if got := l.Selected(); got != 5 {
		t.Fatalf("selection = %d, want it kept", got)
	}
	// And when the list shrank past it, the selection lands on what is there.
	l.SetItems(items(3))
	if got := l.Selected(); got != 2 {
		t.Fatalf("selection = %d, want the last item of the shorter list", got)
	}
}

func TestListWithNothingInIt(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	l := base.NewList(base.ListConfig[string]{Keys: base.DefaultListKeys()})
	if got := l.Selected(); got != -1 {
		t.Fatalf("selection = %d, want none", got)
	}
	if _, ok := l.Current(); ok {
		t.Fatal("an empty list handed out an item")
	}
	// None of this may panic.
	l.Handle(key(input.Down))
	l.Handle(key(input.End))
	paintWidget(scenes, 10, 3, l)
}

func TestListOwnsItsItemsAndReturnsSnapshots(t *testing.T) {
	items := []string{"one", "two"}
	var list base.List[string]
	list.SetItems(items)
	items[0] = "changed input"
	if got, _ := list.At(0); got != "one" {
		t.Fatalf("first item = %q after caller mutation", got)
	}

	snapshot := list.Items()
	snapshot[0] = "changed snapshot"
	if got, _ := list.At(0); got != "one" {
		t.Fatalf("first item = %q after snapshot mutation", got)
	}
}

func TestListIgnoresKeysItHasNoUseFor(t *testing.T) {
	l := newList(3)
	if l.Handle(key(input.Enter)) {
		t.Fatal("the list swallowed Enter, which is its container's to interpret")
	}
}

func TestAZeroListAnswersTheKeysItDocuments(t *testing.T) {
	// A list is a struct a caller fills in, so its zero value has to work. One that
	// quietly ignored the arrow keys would look finished and not be — and nothing would
	// say so, because an unconsumed key simply carries on to whatever is around it.
	var l base.List[string]
	l.SetItems([]string{"a", "b", "c"})
	if !l.Handle(input.Key{Code: input.Down}) {
		t.Fatal("a zero list ignored the down key")
	}
	if l.Selected() != 1 {
		t.Fatalf("selected %d, want the second item", l.Selected())
	}
	if !l.Handle(input.Key{Code: input.End}) || l.Selected() != 2 {
		t.Fatalf("end went to %d", l.Selected())
	}
}

func TestAZeroEditorAnswersTheKeysItDocuments(t *testing.T) {
	// Same for the editor, whose ensure is already the seam that makes its zero value
	// usable: it took text but answered no navigation, which is the worse kind of
	// broken because it looks like it works.
	var e base.Editor
	e.Insert("abc")
	if !e.Handle(input.Key{Code: input.Left}) {
		t.Fatal("a zero editor ignored the left key")
	}
	if col := e.Cursor().Byte; col != 2 {
		t.Fatalf("cursor at %d, want it to have moved left", col)
	}
}

func TestPointerTracksWhereItIs(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	var p base.Pointer
	stagePointer(scenes, &p, grid.Area(0, 0, 12, 12))
	if _, inside := p.Position(); inside {
		// A pointer that has never been reported is nowhere, not at the origin.
		t.Fatal("a fresh pointer claims to be somewhere")
	}
	if !p.Handle(press(3, 4, input.MouseMove, input.ButtonNone)) {
		t.Fatal("a mouse event was not taken")
	}
	at, inside := p.Position()
	if !inside || at != image.Pt(3, 4) {
		t.Fatalf("position = %v, %v", at, inside)
	}
	if p.Handle(input.Key{Code: input.Enter}) {
		t.Fatal("the pointer consumed a keystroke")
	}
}

func TestPointerHover(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	var p base.Pointer
	box := grid.Area(2, 2, 4, 2)
	stagePointer(scenes, &p, box)
	p.Handle(press(3, 3, input.MouseMove, input.ButtonNone))
	if !p.Over() {
		t.Fatal("the pointer is inside the box but does not say so")
	}
	p.Handle(press(9, 9, input.MouseMove, input.ButtonNone))
	if p.Over() {
		t.Fatal("the pointer left the box and still says it is over it")
	}
}

func TestAClickCommitsOnReleaseOverTheTargetThatTookThePress(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	// A control that fired on the way down fires when the user was aiming at it and
	// changed their mind.
	var p base.Pointer
	box := grid.Area(0, 0, 4, 1)
	stagePointer(scenes, &p, box)

	p.Handle(press(1, 0, input.MouseDown, input.ButtonLeft))
	if p.Clicked(input.ButtonLeft) {
		t.Fatal("the click fired on the way down")
	}
	if !p.Pressing() {
		t.Fatal("the control does not know it is being pushed")
	}
	p.Handle(press(1, 0, input.MouseUp, input.ButtonLeft))
	if !p.Clicked(input.ButtonLeft) {
		t.Fatal("the click never fired")
	}
}

func TestAPressDraggedAwayAndBackIsStillHeld(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	// It follows the press, not the pointer: the press was never released.
	var p base.Pointer
	box := grid.Area(0, 0, 4, 1)
	stagePointer(scenes, &p, box)
	p.Handle(press(1, 0, input.MouseDown, input.ButtonLeft))

	p.Handle(press(9, 9, input.MouseDrag, input.ButtonLeft))
	if !p.Pressing() {
		t.Fatal("dragging away released a press that was still held")
	}
	p.Handle(press(1, 0, input.MouseDrag, input.ButtonLeft))
	p.Handle(press(1, 0, input.MouseUp, input.ButtonLeft))
	if !p.Clicked(input.ButtonLeft) {
		t.Fatal("coming back and releasing did not click")
	}
}

func TestAReleaseSomewhereElseIsNotAClick(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	// Which is how a user takes back a press they did not mean.
	var p base.Pointer
	box := grid.Area(0, 0, 4, 1)
	stagePointer(scenes, &p, box)
	p.Handle(press(1, 0, input.MouseDown, input.ButtonLeft))
	p.Handle(press(9, 9, input.MouseUp, input.ButtonLeft))
	if p.Clicked(input.ButtonLeft) {
		t.Fatal("releasing away from the target still clicked it")
	}
}

func TestAClickIsAnsweredOnce(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	// A widget asking twice in one frame, or two widgets asking in turn, must not both
	// act on the same click.
	var p base.Pointer
	box := grid.Area(0, 0, 4, 1)
	stagePointer(scenes, &p, box)
	p.Handle(press(1, 0, input.MouseDown, input.ButtonLeft))
	p.Handle(press(1, 0, input.MouseUp, input.ButtonLeft))

	if !p.Clicked(input.ButtonLeft) {
		t.Fatal("the click never fired")
	}
	if p.Clicked(input.ButtonLeft) {
		t.Fatal("the same click fired twice")
	}
}

func TestAClickIsTheButtonThatWasPressed(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	var p base.Pointer
	box := grid.Area(0, 0, 4, 1)
	stagePointer(scenes, &p, box)
	p.Handle(press(1, 0, input.MouseDown, input.ButtonRight))
	p.Handle(press(1, 0, input.MouseUp, input.ButtonRight))
	if p.Clicked(input.ButtonLeft) {
		t.Fatal("a right press answered a left click")
	}
	if !p.Clicked(input.ButtonRight) {
		t.Fatal("the right click never fired")
	}
}

func TestLeavingTheInterfaceEndsHoverAndAnyPress(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	// A hover left highlighted under an unfocused window looks like the interface is
	// still live.
	var p base.Pointer
	box := grid.Area(0, 0, 4, 1)
	stagePointer(scenes, &p, box)
	p.Handle(press(1, 0, input.MouseDown, input.ButtonLeft))

	p.Left()
	if p.Over() {
		t.Fatal("still hovering after the pointer left")
	}
	if p.Pressing() {
		t.Fatal("still holding a press after the pointer left")
	}
	if p.Clicked(input.ButtonLeft) {
		t.Fatal("leaving turned an unfinished press into a click")
	}
}

func TestAListRowCanBePressed(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	// A list could be walked with the arrow keys and not pointed at, which is not
	// something any list anywhere does.
	l := newList(10)
	paintWidget(scenes, 12, 4, l)
	if !l.Handle(press(2, 2, input.MouseDown, input.ButtonLeft)) || l.Selected() != 2 {
		t.Fatalf("pressing the third row selected %d", l.Selected())
	}
	// A drag carries the selection, and a press past the last row is a press on
	// nothing rather than on the row that happens to be nearest.
	if !l.Handle(press(2, 0, input.MouseDrag, input.ButtonLeft)) || l.Selected() != 0 {
		t.Fatalf("dragging back up selected %d", l.Selected())
	}
	if l.Handle(press(2, 9, input.MouseDown, input.ButtonLeft)) {
		t.Fatal("a press below the drawn rows selected something")
	}
}

func TestAPressOnAListScrolledDownReachesTheRowUnderIt(t *testing.T) {
	scenes := scenetest.New()
	t.Cleanup(scenes.Close)

	// A press arrives between two frames and is about the one on screen, which is
	// scrolled — so the row under the pointer is not the row at that index.
	l := newList(20)
	paintWidget(scenes, 12, 4, l)
	l.Select(10)
	paintWidget(scenes, 12, 4, l)
	first := l.Scroll().Offset()

	l.Handle(press(2, 1, input.MouseDown, input.ButtonLeft))
	if got := l.Selected(); got != first+1 {
		t.Fatalf("pressing the second row on screen selected %d, want %d", got, first+1)
	}
}

func TestCompletionTracksTheEditorsLiveToken(t *testing.T) {
	editor := base.NewEditor(base.EditorConfig{Initial: "@one\n@one"})
	accepted := false
	completion := base.NewCompletion(base.CompletionConfig{
		CurrentToken: func() (base.Token, bool) { return editor.TokenAtCursor(base.Trigger{Prefix: "@"}) },
		Accept:       func(base.Candidate, base.Token) { accepted = true },
	})
	editor.SetCursor(base.Caret{Byte: 4})
	token, ok := completion.CurrentToken()
	if !ok {
		t.Fatal("missing initial token")
	}
	completion.Offer(token, []base.Candidate{{Text: "one"}})
	editor.SetCursor(base.Caret{Line: 1, Byte: 4})
	if completion.Open() || completion.Width() != 0 || completion.Do(base.Accept) || accepted {
		t.Fatal("an offer from another line remained actionable")
	}
	if stale, open := completion.Token(); open || stale != (base.Token{}) {
		t.Fatalf("inactive completion exposed %v", stale)
	}
	editor.SetCursor(base.Caret{Byte: 4})
	if !completion.Do(base.Accept) || !accepted {
		t.Fatal("the matching offer could not be accepted")
	}
}

func TestMaskedEditorDoesNotOfferCompletionText(t *testing.T) {
	editor := base.NewEditor(base.EditorConfig{Initial: "@secret"})
	editor.SetMask("*")
	editor.SetCursor(base.Caret{Byte: len(editor.Text())})
	token, ok := editor.TokenAtCursor(base.Trigger{Prefix: "@"})
	if ok || token != (base.Token{}) {
		t.Fatal("masked text escaped through a completion token")
	}
}
