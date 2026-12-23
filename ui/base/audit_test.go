package base_test

import (
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

func TestYankPopOwnsInsertedBytesRatherThanSnappedCursor(t *testing.T) {
	e := base.NewEditor(base.EditorConfig{})
	for _, value := range []string{"X", "🇦"} {
		e.SetText(value)
		e.KillToStart()
	}
	e.SetText("🇧")
	e.SetCursor(text.Position{})
	e.Yank()
	e.YankPop()
	if got := e.Text(); got != "X🇧" {
		t.Fatalf("yank-pop lost original suffix: %q", got)
	}
	e.Undo()
	if e.Text() != "🇦🇧" {
		t.Fatalf("undo: %q", e.Text())
	}
}

func TestMaskedSpansUseDisplayedGeometry(t *testing.T) {
	e := base.NewEditor(base.EditorConfig{})
	e.SetText("中文")
	e.SetMask("*")
	spans := e.Spans(text.Position{}, text.Position{Byte: len("中文")}, 12)
	if len(spans) != 1 || spans[0].Width != 2 {
		t.Fatalf("masked spans: %#v", spans)
	}
}

func TestTreeAcceptsAcyclicSharedPrefix(t *testing.T) {
	nodes := make([]base.Node[string], 2)
	nodes[0].Item = "leaf"
	nodes[1] = base.Node[string]{Item: "branch", Children: nodes[:1]}
	tree := base.NewTree(base.TreeConfig[string]{Nodes: nodes})
	tree.Open(1)
	if len(tree.Rows()) != 3 {
		t.Fatalf("rows: %#v", tree.Rows())
	}
}

func TestElementPayloadReachabilityIncludesUndoAndRedo(t *testing.T) {
	e := base.NewEditor(base.EditorConfig{})
	element := e.InsertElement(base.ElementSpec{SpaceAfter: true, Kind: 1, Text: "label", Value: "original"})
	e.RemoveElement(element.ID)
	e.Undo()
	if got := e.Elements(); len(got) != 1 || got[0].ID != element.ID || got[0].ID.Value() != "original" {
		t.Fatalf("undo lost element: %v", got)
	}
	e.Redo()
	e.ForgetHistory()
	e.Undo()
	if len(e.Elements()) != 0 {
		t.Fatal("discarded history revived an element")
	}
}

func TestTabReflowRechecksCarriedText(t *testing.T) {
	scenes := scenetest.For(t)

	for _, test := range []struct {
		source string
		width  int
	}{{"abcd\tZ", 5}, {"a \tZ", 8}} {
		e := base.NewEditor(base.EditorConfig{})
		e.SetText(test.source)
		rows := scenes.Paint(test.width, e.HeightForWidth(test.width), e)
		if !strings.Contains(strings.Join(rows, ""), "Z") {
			t.Fatalf("%q: %q", test.source, rows)
		}
	}
}
