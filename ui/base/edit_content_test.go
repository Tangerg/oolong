package base_test

import (
	"maps"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/text"
)

func TestCapturedRangePreservesTextAndOnlyCompleteElements(t *testing.T) {
	editor := base.NewEditor(base.EditorConfig{})
	editor.Insert("外 ")
	first := editor.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: 1, Text: "[a]"})
	editor.Insert("\n")
	second := editor.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: 2, Text: "[b]"})
	editor.Insert(" tail")
	session := editor.Session()
	part := session.Capture(first.Start+1, len(editor.Text())-len(" tail"))
	const want = "a] \n[b] "
	if got := maps.Collect(part.ElementIDs()); part.Text() != want || !maps.Equal(got, map[int]base.ElementID{len("a] \n"): second.ID}) {
		t.Fatalf("capture = %q, %v", part.Text(), got)
	}

	editor.SetText("unsent")
	editor.ForgetHistory()
	editor.SetSingleLine(true)
	stop := session.Subscribe(func(base.ChangeMap) {
		elements := editor.Elements()
		if editor.Text() != "a]  [b] " || len(elements) != 1 || elements[0].ID != second.ID || elements[0].Text() != "[b]" {
			t.Fatalf("published %q with %v", editor.Text(), elements)
		}
	})
	editor.SetContent(part)
	stop()
	revision := session.Revision()
	editor.SetContent(part)
	if session.Revision() != revision {
		t.Fatal("restoring identical text and identities created another edit")
	}
	editor.Undo()
	if editor.Text() != "unsent" || len(editor.Elements()) != 0 {
		t.Fatalf("undo restored %q, %v", editor.Text(), editor.Elements())
	}
	editor.Redo()
	editor.RemoveElement(second.ID)
	editor.SetContent(part)
	if elements := editor.Elements(); len(elements) != 1 || elements[0].ID != second.ID {
		t.Fatalf("an intervening edit mutated the saved elements: %v", elements)
	}
}

func TestCaptureBoundariesAndElementSessionOwnership(t *testing.T) {
	from := base.NewEditor(base.EditorConfig{})
	from.Insert("界")
	from.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: 1, Text: "x"})
	for _, bounds := range [][2]int{{0, 1}, {1, 3}, {-1, 0}, {3, 2}, {0, 100}} {
		if configurationFailure(func() { from.Session().Capture(bounds[0], bounds[1]) }) == nil {
			t.Errorf("capture accepted invalid bounds %v", bounds)
		}
	}
	other := base.NewEditor(base.EditorConfig{})
	other.SetText("current")
	before := other.Revision()
	full := from.Session().Capture(0, len(from.Text()))
	if configurationFailure(func() { other.SetContent(full) }) == nil || other.Text() != "current" || other.Revision() != before {
		t.Fatal("foreign element restore did not refuse atomically")
	}
	other.SetContent(from.Session().Capture(0, len("界")))
	if other.Text() != "界" || len(other.Elements()) != 0 {
		t.Fatalf("plain capture restored %q with %v", other.Text(), other.Elements())
	}
}

func TestCaptureKeepsOnlyElementBoundariesPresentInItsOwnText(t *testing.T) {
	editor := base.NewEditor(base.EditorConfig{})
	editor.Insert("🇦🇧")
	mark := editor.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: 1, Text: "🇨"})
	if mark.Start != len("🇦🇧") {
		t.Fatalf("element starts at %d", mark.Start)
	}
	part := editor.Session().Capture(len("🇦"), len(editor.Text()))
	if ids := maps.Collect(part.ElementIDs()); len(ids) != 0 {
		t.Fatalf("capture marked half of the new flag %q: %v", part.Text(), ids)
	}
}

func TestProjectOmittedElementsMatchesRemovalWithoutEditing(t *testing.T) {
	editor := base.NewEditor(base.EditorConfig{})
	editor.Insert("中 ")
	first := editor.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: 1, Text: "[one]"})
	second := editor.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: 1, Text: "[two]"})
	editor.Insert(" tail\n")
	last := editor.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: 2, Text: "[three]"})
	capture := editor.Session().Capture(0, len(editor.Text()))
	revision := editor.Revision()
	got := capture.Project(func(id base.ElementID, kind base.ElementKind, body string) string {
		if kind == 1 {
			return ""
		}
		if id != last.ID || body != "[three]" {
			t.Fatalf("Project offered element %v with %q, want only %v with [three]", id, body, last.ID)
		}
		return "三"
	})
	if got != "中  tail\n三 " || editor.Revision() != revision || editor.Text() != capture.Text() {
		t.Fatalf("projection %q changed document %q", got, editor.Text())
	}
	editor.RemoveElement(first.ID)
	editor.RemoveElement(second.ID)
	if plain := capture.Project(func(_ base.ElementID, kind base.ElementKind, body string) string {
		if kind == 1 {
			return ""
		}
		return body
	}); plain != editor.Text() {
		t.Fatalf("snapshot projection = %q, removal = %q", plain, editor.Text())
	}
}

func TestRestorePublishesBoundElementsAndCaretWithoutAnotherDocumentsUndo(t *testing.T) {
	e := base.NewEditor(base.EditorConfig{})
	e.Insert("first ")
	var seen text.Position
	stop := e.Session().Subscribe(func(base.ChangeMap) {
		if elements := e.Elements(); len(elements) != 1 || elements[0].ID.Value() != "opaque" {
			t.Fatalf("published without value: %v", elements)
		}
	})
	e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: 1, Text: "@name", Value: "opaque"})
	e.DeleteBack()
	if _, ok := e.TokenAtCursor(base.Trigger{Prefix: "@"}); ok {
		t.Fatal("atomic label opened a completion")
	}
	stop()
	e.SetCursor(text.Position{Byte: 2})
	snapshot := e.Snapshot()
	e.SetText("another")
	stop = e.Session().Subscribe(func(base.ChangeMap) { seen = e.Cursor() })
	e.Restore(snapshot)
	stop()
	e.Undo()
	if seen != snapshot.Cursor || e.Text() != "first @name" || e.Elements()[0].ID.Value() != "opaque" {
		t.Fatalf("restore at %v, undo gave %q", seen, e.Text())
	}
}
