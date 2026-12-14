package base_test

import (
	"maps"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
)

func TestCapturedRangePreservesTextAndOnlyCompleteElements(t *testing.T) {
	editor := base.NewEditor(base.EditorConfig{})
	editor.Insert("外 ")
	first := editor.InsertElement(1, "[a]")
	editor.Insert("\n")
	second := editor.InsertElement(2, "[b]")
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
	from.InsertElement(1, "x")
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
	mark := editor.InsertElement(1, "🇨")
	if mark.Start != len("🇦🇧") {
		t.Fatalf("element starts at %d", mark.Start)
	}
	part := editor.Session().Capture(len("🇦"), len(editor.Text()))
	if ids := maps.Collect(part.ElementIDs()); len(ids) != 0 {
		t.Fatalf("capture marked half of the new flag %q: %v", part.Text(), ids)
	}
}

func TestProjectOmittedElementsMatchesRemovalWithoutEditing(t *testing.T) {
	editor := new(base.Editor)
	editor.Insert("中 ")
	first := editor.InsertElement(1, "[one]")
	second := editor.InsertElement(1, "[two]")
	editor.Insert(" tail\n")
	last := editor.InsertElement(2, "[three]")
	capture := editor.Session().Capture(0, len(editor.Text()))
	revision := editor.Revision()
	got := capture.Project(func(id base.ElementID, kind base.ElementKind, body string) string {
		if kind == 1 {
			return ""
		}
		if id != last.ID || body != "[three]" {
			t.Fatalf("unexpected element %q", body)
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
