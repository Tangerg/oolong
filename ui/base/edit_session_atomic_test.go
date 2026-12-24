package base_test

import (
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestRepeatedTextMapsPeersThroughTheActualEditAndHistory(t *testing.T) {
	s := base.NewEditSession(base.EditSessionConfig{Initial: "aaa"})
	writer := base.NewEditor(base.EditorConfig{Session: s})
	reader := base.NewEditor(base.EditorConfig{Session: s})
	reader.SetCursor(text.Position{Byte: 1})
	reader.Anchor()
	reader.MoveRight()
	check := func(text string, caret, start, oldEnd, newEnd int) {
		t.Helper()
		m := s.LastChange()
		if m.Before+1 != m.After || s.Revision() != m.After || writer.Revision() != m.After || reader.Revision() != m.After {
			t.Fatalf("change=%+v session=%d writer=%d reader=%d", m, s.Revision(), writer.Revision(), reader.Revision())
		}
		c := reader.Cursor().Byte
		from, oldLimit, newLimit := m.Bounds()
		if s.Text() != text || c != caret || reader.Selected() != "a" || from != start || oldLimit != oldEnd || newLimit != newEnd {
			t.Fatalf("document=%q peer caret=%d selection=%q map=%+v; want %q, %d, a, [%d,%d)→%d", s.Text(), c, reader.Selected(), m, text, caret, start, oldEnd, newEnd)
		}
	}
	writer.InsertRune('a')
	check("aaaa", 3, 0, 0, 1)
	writer.InsertRune('a')
	check("aaaaa", 4, 1, 1, 2)
	writer.Undo()
	check("aaa", 2, 0, 2, 0)
	writer.Redo()
	check("aaaaa", 4, 0, 0, 2)
	writer.SetCursor(text.Position{})
	writer.DeleteForward()
	check("aaaa", 3, 0, 1, 0)
}

func TestTypingAcrossLinesPreservesUnchangedTextAndPeerSelection(t *testing.T) {
	const original = "start\nabc\nxyz\nlast"
	const edited = "start\na界yz\nlast"
	s := base.NewEditSession(base.EditSessionConfig{Initial: original})
	writer := base.NewEditor(base.EditorConfig{Session: s})
	reader := base.NewEditor(base.EditorConfig{Session: s})
	before := reader.Snapshot()
	reader.SetCursor(text.Position{Line: 2, Byte: 2})
	reader.Anchor()
	reader.SetCursor(text.Position{Line: 3, Byte: 2})
	writer.SetCursor(text.Position{Line: 1, Byte: 1})
	writer.Anchor()
	writer.SetCursor(text.Position{Line: 2, Byte: 1})
	check := func(want string, last int) {
		t.Helper()
		if s.Text() != want || reader.Selected() != "z\nla" || reader.Cursor() != (text.Position{Line: last, Byte: 2}) {
			t.Fatalf("text %q, selection %q, peer caret %+v", s.Text(), reader.Selected(), reader.Cursor())
		}
	}
	writer.InsertRune('界')
	writer.InsertRune('!')
	writer.DeleteBack()
	check(edited, 2)
	writer.Undo()
	check(original, 3)
	writer.Redo()
	check(edited, 2)
	writer.Restore(before)
	check(original, 3)
}

func TestElementAdmissionSeesCurrentAndProposedLinesSeparately(t *testing.T) {
	const initial = "one\ntwo\nthree"
	var session *base.EditSession
	var candidate base.EditContent
	session = base.NewEditSession(base.EditSessionConfig{Initial: initial, AcceptElements: func(content base.EditContent) bool {
		candidate = content
		if session.Text() != initial {
			t.Fatalf("proposed edit became visible during admission: %q", session.Text())
		}
		return false
	}})
	e := base.NewEditor(base.EditorConfig{Session: session})
	e.SetCursor(text.Position{Line: 1, Byte: 1})
	e.InsertElement(base.ElementSpec{Text: "[tag]"})
	if e.Text() != initial || candidate.Text() != "one\nt[tag]wo\nthree" {
		t.Fatalf("rejected edit left %q, proposed %q", e.Text(), candidate.Text())
	}
}

func TestElementInsertionPublishesIdentityBeforeSubscribersRun(t *testing.T) {
	s := base.NewEditSession(base.EditSessionConfig{})
	editor := base.NewEditor(base.EditorConfig{Session: s})
	var beforeReset []base.Element
	notifications := 0
	unsubscribe := s.Subscribe(func(base.ChangeMap) {
		notifications++
		if notifications == 1 {
			beforeReset = editor.Elements()
			s.Reset("new")
		}
	})
	defer unsubscribe()
	element := editor.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: 1, Text: "tag"})
	if len(beforeReset) != 1 || beforeReset[0].ID != element.ID {
		t.Errorf("subscriber saw elements %+v before replacing insertion %+v", beforeReset, element)
	}
	if s.Text() != "new" || len(editor.Elements()) != 0 || notifications != 2 {
		t.Fatalf("older insertion resumed over a newer edit: text=%q marks=%+v notifications=%d", s.Text(), editor.Elements(), notifications)
	}
}

func TestMaskProtectsEveryViewAndWriterOfTheSharedSession(t *testing.T) {
	s := base.NewEditSession(base.EditSessionConfig{Initial: "secret"})
	first, second := base.NewEditor(base.EditorConfig{Session: s}), base.NewEditor(base.EditorConfig{Session: s})
	root, err := scene.NewRoot(scene.RootConfig{Element: second.Element()})
	testcheck.NoError(t, err)
	t.Cleanup(root.Close)
	revision := s.Revision()
	wake := root.Changes()
	first.SetMask("*")
	if s.Revision() != revision {
		t.Fatal("presentation produced a fictitious document edit")
	}
	select {
	case <-wake:
	default:
		t.Error("sensitive display did not invalidate other mounted view")
	}
	observation, err := root.Observe(scene.Query{})
	testcheck.NoError(t, err)
	if len(observation.Nodes) != 1 || !observation.Nodes[0].Sensitive || observation.Nodes[0].Value != "" {
		t.Errorf("second view exposed masked value in observation: %+v", observation.Nodes)
	}
	second.SetText("a\nb")
	if s.Text() != "a b" {
		t.Errorf("peer bypassed one-line storage: %q", s.Text())
	}
	s.Reset("c\nd")
	if s.Text() != "c d" {
		t.Errorf("Reset bypassed one-line storage: %q", s.Text())
	}
	second.SetMask("")
	if first.Mask() != "" {
		t.Fatal("views disagree after clearing the session mask")
	}
}

func TestSharedHistoryResetEndsTheTypingGroup(t *testing.T) {
	for _, reset := range []string{"reset unchanged", "forget from peer", "reset from subscriber"} {
		t.Run(reset, func(t *testing.T) {
			s := base.NewEditSession(base.EditSessionConfig{})
			editor := base.NewEditor(base.EditorConfig{Session: s})
			peer := base.NewEditor(base.EditorConfig{Session: s})
			if reset == "reset from subscriber" {
				cancel := s.Subscribe(func(change base.ChangeMap) {
					if change.After == 1 {
						s.Reset("stable")
					}
				})
				defer cancel()
			}
			editor.InsertRune('a')
			switch reset {
			case "reset unchanged":
				s.Reset(s.Text())
			case "forget from peer":
				peer.ForgetHistory()
			}
			before := s.Text()
			editor.InsertRune('b')
			editor.Undo()
			if s.Text() != before {
				t.Fatalf("undo after ending the previous group = %q; want %q", s.Text(), before)
			}
		})
	}
}

func TestYankCannotResumeAcrossASubscribersEdit(t *testing.T) {
	for _, op := range []string{"yank", "cycle"} {
		t.Run(op, func(t *testing.T) {
			e := base.NewEditor(base.EditorConfig{})
			for _, v := range []string{"one", "two"} {
				e.SetText(v)
				e.KillToStart()
			}
			if op == "cycle" {
				e.Yank()
			}
			s := e.Session()
			changed := false
			cancel := s.Subscribe(func(base.ChangeMap) {
				if !changed {
					changed = true
					s.Reset("later")
				}
			})
			defer cancel()
			if op == "yank" {
				e.Yank()
			} else {
				e.YankPop()
			}
			e.YankPop()
			if s.Text() != "later" {
				t.Fatalf("superseded yank overwrote the subscriber's edit: %q", s.Text())
			}
		})
	}
}

func TestMaskedFillReceiptCannotExposeTheValue(t *testing.T) {
	scenes := scenetest.For(t)

	editor := base.NewEditor(base.EditorConfig{})
	editor.SetMask("*")
	session := editor.Session()
	cancel := session.Subscribe(func(base.ChangeMap) {
		if editor.Text() == "input" {
			session.Reset("replacement secret")
		}
	})
	defer cancel()
	plain := base.NewEditor(base.EditorConfig{Mask: "*"})
	for _, test := range []struct {
		name    string
		element scene.Element
		want    string
		read    func() string
	}{
		{"replaced by a subscriber", editor.Element(), "replacement secret", editor.Text},
		{"taken as given", plain.Element(), "input", plain.Text},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := scenes.Mount(test.element)
			for _, value := range []string{"input", test.want} {
				result, err := root.Invoke(t.Context(), test.element.Target(), scene.ActionFill, value)
				if err != nil || result.Value != "" || test.read() != test.want {
					t.Fatalf("masked fill returned a value or failed to fill (err=%v)", err)
				}
			}
		})
	}
}

func TestAnEditInAnotherViewNeitherEndsNorStartsASelection(t *testing.T) {
	for _, test := range []struct {
		name string
		put  func(*base.Editor)
		want string
	}{
		{"a cursor alone", func(e *base.Editor) { e.SetCursor(text.Position{Byte: 2}) }, ""},
		{"everything", (*base.Editor).SelectAll, "a-bc"},
		{"what undo selects again", func(e *base.Editor) { e.SelectAll(); e.Insert("x"); e.Undo() }, "a-bc"},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := base.NewEditSession(base.EditSessionConfig{Initial: "abc"})
			writer := base.NewEditor(base.EditorConfig{Session: s})
			reader := base.NewEditor(base.EditorConfig{Session: s})
			test.put(reader)
			writer.SetCursor(text.Position{Byte: 1})
			if writer.Insert("-"); reader.Selected() != test.want {
				t.Fatalf("%q of %q is selected, want %q", reader.Selected(), s.Text(), test.want)
			}
		})
	}
}

func TestPeerUndoRedoPreservesItsOwnSelection(t *testing.T) {
	s := base.NewEditSession(base.EditSessionConfig{Initial: "abc"})
	writer := base.NewEditor(base.EditorConfig{Session: s})
	reader := base.NewEditor(base.EditorConfig{Session: s})
	reader.SetCursor(text.Position{Byte: 1})
	reader.Anchor()
	reader.MoveRight()
	writer.Insert("x")
	for _, step := range []struct {
		apply func()
		want  string
	}{
		{reader.Undo, "abc"},
		{reader.Redo, "xabc"},
		{writer.Undo, "abc"},
	} {
		step.apply()
		if reader.Text() != step.want || reader.Selected() != "b" {
			t.Fatalf("document=%q selection=%q, want %q with b selected", reader.Text(), reader.Selected(), step.want)
		}
	}
}

func TestEditingAfterUndoKeepsEarlierTextAndElementPositions(t *testing.T) {
	s := base.NewEditSession(base.EditSessionConfig{Initial: "tail"})
	writer := base.NewEditor(base.EditorConfig{Session: s})
	peer := base.NewEditor(base.EditorConfig{Session: s})
	chip := writer.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: fileChip, Text: "chip"})
	insertAtStart := func(value string) {
		peer.SetCursor(text.Position{})
		peer.Insert(value)
	}
	check := func(want string, line int) {
		t.Helper()
		marks := writer.Elements()
		if s.Text() != want || len(marks) != 1 || marks[0].ID != chip.ID || marks[0].Line != line || marks[0].Start != 0 {
			t.Fatalf("document = %q, elements = %+v; want %q with original chip on line %d", s.Text(), marks, want, line)
		}
	}

	insertAtStart("first\n")
	check("first\nchip tail", 1)
	insertAtStart("old\n")
	writer.Undo()
	check("first\nchip tail", 1)
	insertAtStart("new\n")
	writer.Redo()
	check("new\nfirst\nchip tail", 2)
	peer.Undo()
	writer.Undo()
	check("chip tail", 0)
	writer.Redo()
	peer.Redo()
	check("new\nfirst\nchip tail", 2)
}
