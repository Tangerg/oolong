package base_test

import (
	"slices"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/text"
)

func TestInlineBoundariesUseTheTextThatWillBePublished(t *testing.T) {
	for _, tc := range []struct {
		name, input, plain, shown string
		labels                    []string
	}{
		{"filtered control", "\x00\u0301end", "\u0301end", "a \u0301end", []string{"a"}},
		{"filtered before joiner", "\x1b\u200d👧", "\u200d👧", "👨 \u200d👧", []string{"👨"}},
		{"adjacent labels", "", "", "🇦 🇧", []string{"🇦", "🇧"}},
		{"intervening label", "🇧", "🇧", "🇦x🇧", []string{"🇦", "x"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			editor := base.NewEditor(base.EditorConfig{})
			var items []base.InlineElement
			for i, label := range tc.labels {
				items = append(items, base.InlineElement{Spec: base.ElementSpec{Text: label, Value: i}})
			}
			editor.ResetContent(tc.input, items)
			capture := editor.Snapshot().Content
			plain, parts := capture.Split()
			if editor.Text() != tc.shown || plain != tc.plain || len(parts) != len(items) {
				t.Fatalf("text %q split into %q and %+v", editor.Text(), plain, parts)
			}
			for i, part := range parts {
				if part.At != 0 || part.Spec.Text != tc.labels[i] || part.Spec.Value != i {
					t.Fatalf("element %d lost position or value: %+v", i, part)
				}
			}
			editor.ResetContent(plain, parts)
			if editor.Text() != tc.shown || len(editor.Elements()) != len(parts) {
				t.Fatalf("round trip left %q with %v", editor.Text(), editor.Elements())
			}
			editor.RemoveElements(0)
			if editor.Text() != tc.plain {
				t.Fatalf("removal left %q", editor.Text())
			}
		})
	}
}

func TestInsertedSeparatorIsRemovedOnlyWhileOwned(t *testing.T) {
	for _, tc := range []struct{ side, want string }{{"before", "🇦 "}, {"after", " 🇦"}} {
		t.Run(tc.side, func(t *testing.T) {
			e := base.NewEditor(base.EditorConfig{Initial: "🇦"})
			if tc.side == "after" {
				e.SetCursor(text.Position{})
			}
			m := e.InsertElement(base.ElementSpec{Text: "🇧"})
			content := e.Snapshot().Content
			omit := func(base.ElementID, base.ElementKind, string) string { return "" }
			plain, parts := content.Split()
			if plain != "🇦" || content.Project(omit) != plain || len(parts) != 1 {
				t.Fatalf("split %q %+v, projected %q", plain, parts, content.Project(omit))
			}
			if !e.RemoveElement(m.ID) || e.Text() != plain {
				t.Fatalf("removal left %q", e.Text())
			}
			e.Undo()
			e.Replace(0, len("🇦"), len("🇦 "), " ")
			e.RemoveElement(m.ID)
			if e.Text() != tc.want {
				t.Fatalf("removal consumed a replacement separator: %q", e.Text())
			}
		})
	}
}

func TestCaptureClipsOwnedSeparatorsToItsRange(t *testing.T) {
	e := base.NewEditor(base.EditorConfig{Initial: "🇦x🇨"})
	item := e.ReplaceElement(0, len("🇦"), len("🇦x"), base.ElementSpec{Text: "🇧"})
	if e.Text() != "🇦 🇧 🇨" {
		t.Fatalf("unprotected label in %q", e.Text())
	}
	for _, span := range [][2]int{{item.Start, item.End}, {item.Start - 1, item.End}, {item.Start, item.End + 1}} {
		part := e.Session().Capture(span[0], span[1])
		plain, labels := part.Split()
		if plain != "" || len(labels) != 1 || labels[0].Spec.SpaceAfter != (span[1] > item.End) {
			t.Fatalf("split %q into %q and %+v", part.Text(), plain, labels)
		}
		e.SetContent(part)
		if !e.RemoveElement(item.ID) || e.Text() != "" {
			t.Fatalf("removing captured label left %q", e.Text())
		}
		e.Undo()
		e.Undo()
	}
}

func TestRemovingDisjointElementsMapsEveryViewAndPublishesOnce(t *testing.T) {
	s := base.NewEditSession(base.EditSessionConfig{})
	writer := base.NewEditor(base.EditorConfig{Session: s})
	reader := base.NewEditor(base.EditorConfig{Session: s})
	writer.ResetContent("abCDef", []base.InlineElement{
		{At: 1, Spec: base.ElementSpec{Text: "[a]"}},
		{At: 5, Spec: base.ElementSpec{Text: "[b]"}},
	})
	writer.SetCursor(text.Position{Byte: 6})
	reader.SetCursor(text.Position{Byte: 5})
	reader.Anchor()
	reader.MoveRight()
	var changes []base.ChangeMap
	defer s.Subscribe(func(c base.ChangeMap) { changes = append(changes, c) })()
	check := func(want string, at int) {
		t.Helper()
		if s.Text() != want || writer.Cursor().Byte != at || reader.Cursor().Byte != at || reader.Selected() != "C" {
			t.Fatalf("document %q, writer %v, reader %v, selection %q", s.Text(), writer.Cursor(), reader.Cursor(), reader.Selected())
		}
	}
	writer.RemoveElements(0)
	check("abCDef", 3)
	writer.Undo()
	check("a[a]bCDe[b]f", 6)
	writer.Redo()
	check("abCDef", 3)
	if len(changes) != 3 || changes[0].Position(6) != 3 || changes[1].Position(3) != 6 || changes[2].Position(6) != 3 {
		t.Fatalf("changes = %+v, want the edit, its undo and its redo", changes)
	}
}

func TestRemovingElementsNeedsNoPermissionToKeepExistingOnes(t *testing.T) {
	var proposals []string
	s := base.NewEditSession(base.EditSessionConfig{AcceptElements: func(content base.EditContent) bool {
		proposals = append(proposals, content.Text())
		return len(proposals) == 1
	}})
	e := base.NewEditor(base.EditorConfig{Session: s})
	e.ResetContent("\n", []base.InlineElement{
		{At: 0, Spec: base.ElementSpec{Text: "x", SpaceAfter: true}},
		{At: 1, Spec: base.ElementSpec{Text: "y", Kind: 1}},
	})
	kept := e.Elements()[1].ID
	e.RemoveElements(0)
	if !slices.Equal(proposals, []string{"x \ny"}) || e.Text() != "\ny" || len(e.Elements()) != 1 || e.Elements()[0].ID != kept {
		t.Fatalf("proposals %q, document %q, elements %+v", proposals, e.Text(), e.Elements())
	}
}

func TestAdjacentAndMultilineRemovalPreservesEveryUnchangedBoundary(t *testing.T) {
	s := base.NewEditSession(base.EditSessionConfig{})
	e := base.NewEditor(base.EditorConfig{Session: s})
	peer := base.NewEditor(base.EditorConfig{Session: s})
	e.ResetContent("start\nA界B\nend", []base.InlineElement{
		{At: 0, Spec: base.ElementSpec{Text: "x"}},
		{At: 0, Spec: base.ElementSpec{Text: "y", SpaceAfter: true}},
		{At: 6, Spec: base.ElementSpec{Text: "z"}},
		{At: 7, Spec: base.ElementSpec{Text: "!", Kind: 1}},
		{At: 11, Spec: base.ElementSpec{Text: "last"}},
	})
	const before = "xy start\nzA!界Blast\nend"
	const after = "start\nA!界B\nend"
	kept := e.Elements()[3].ID
	peer.SetCursor(text.Position{Line: 1, Byte: 2})
	peer.Anchor()
	peer.SetCursor(text.Position{Line: 2, Byte: 2})
	selected := "!界B\nen"
	e.RemoveElements(0)
	forward := s.LastChange()
	if s.Text() != after || peer.Selected() != selected || len(e.Elements()) != 1 || e.Elements()[0].ID != kept {
		t.Fatalf("removed into %q, selected %q, kept %+v", s.Text(), peer.Selected(), e.Elements())
	}
	e.Undo()
	inverse := s.LastChange()
	if s.Text() != before || peer.Selected() != "!界Blast\nen" {
		t.Fatalf("undo restored %q, selected %q", s.Text(), peer.Selected())
	}
	for i, j := range []int{3, 4, 5, 6, 7, 8, 10, 11, 12, 13, 14, 15, 20, 21, 22, 23, 24} {
		if inverse.Position(i) != j || forward.Position(j) != i {
			t.Errorf("mapped %d to %d (want %d), reverse %d", i, inverse.Position(i), j, forward.Position(j))
		}
	}
}
