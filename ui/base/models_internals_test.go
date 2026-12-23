package base

import (
	"image"
	"strconv"
	"strings"
	"testing"
	"unsafe"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

// Tests of what this package keeps to itself.
//
// The undo history's bound is a promise about memory in a long-lived process, not
// about behaviour a caller can see: an editor that kept every keystroke for a
// session that runs all day is a leak with a friendly name. Nothing outside can
// ask how many steps are held, so this asks from inside.

func TestEditorUndoHistoryIsBounded(t *testing.T) {
	// An unbounded history in a long-lived process is a leak with a friendly name.
	e := NewEditor(EditorConfig{})
	for i := range maxUndo + 50 {
		e.Insert("x")
		e.MoveLeft()
		_ = i
	}
	if len(e.Session().history.undo) > maxUndo {
		t.Fatalf("history holds %d steps, want at most %d", len(e.Session().history.undo), maxUndo)
	}
}

func TestEditorHistoryClearsPoppedSnapshots(t *testing.T) {
	editor := NewEditor(EditorConfig{})
	editor.InsertElement(ElementSpec{SpaceAfter: true, Kind: 1, Text: "file"})
	history := &editor.Session().history
	editor.Undo()
	if editor.Text() != "" {
		t.Fatal("undo did not restore the empty document")
	}
	for i, state := range history.undo[:cap(history.undo)] {
		if state.patch.lines != nil || state.patch.marks != nil {
			t.Fatalf("popped undo slot %d retained %+v", i, state)
		}
	}
	editor.Redo()
	if len(editor.Elements()) != 1 {
		t.Fatal("redo did not restore the element")
	}
	for i, state := range history.redo[:cap(history.redo)] {
		if state.patch.lines != nil || state.patch.marks != nil {
			t.Fatalf("popped redo slot %d retained %+v", i, state)
		}
	}
}

type retainedWidget struct{ payload []byte }

func (*retainedWidget) Draw(scene.Frame)       {}
func (*retainedWidget) HeightForWidth(int) int { return 1 }

type retainedField struct {
	retainedWidget
	element scene.Element
}

func (f *retainedField) Element() scene.Element {
	if f.element.IsZero() {
		f.element = scene.NewElement(scene.ElementConfig{Paint: f.Draw, Focusable: func() bool { return true }})
	}
	return f.element
}
func (*retainedField) Revision() uint64 { return 0 }

func (*retainedField) Handle(input.Event) bool { return false }
func (*retainedField) Focus(bool)              {}
func (*retainedField) Label() string           { return "" }
func (*retainedField) Validate() error         { return nil }
func (*retainedField) Validation() func() bool { return func() bool { return true } }
func (*retainedField) Error() error            { return nil }

type retainedModal struct{ retainedWidget }

func (*retainedModal) Handle(input.Event) bool            { return false }
func (*retainedModal) Place(image.Point) layout.Placement { return layout.Placement{} }

func TestComponentCachesReleaseRemovedChildren(t *testing.T) {
	scenes := scenetest.For(t)

	children := []*retainedWidget{{payload: []byte("one")}, {payload: []byte("two")}, {payload: []byte("three")}}
	tabs := NewTabs(TabsConfig{Items: makeTabs(scenes, children)})
	tabs.Set(Tab{Title: "one", Content: scenes.Element(children[0])})
	for i, part := range tabs.parts[:cap(tabs.parts)] {
		if i >= len(tabs.parts) && part != nil {
			t.Fatalf("tab %d retained removed part", i)
		}
	}
	fields := []*retainedField{{}, {}, {}}
	form := NewForm(FormConfig{Fields: []Field{fields[0], fields[1], fields[2]}})
	form.Set(fields[0])
	for i, field := range form.fields[:cap(form.fields)] {
		if i >= len(form.fields) && field != nil {
			t.Fatalf("field %d retained removed child", i)
		}
	}
	values := []int{1, 2, 3}
	list := NewList(ListConfig[*int]{Items: []*int{&values[0], &values[1], &values[2]}})
	list.SetItems(list.Items()[:1])
	for i, item := range list.items[:cap(list.items)] {
		if i >= len(list.items) && item != nil {
			t.Fatalf("list slot %d retained a removed item", i)
		}
	}
}

func TestOwnedCollectionsReleaseOversizedBackingStorage(t *testing.T) {
	scenes := scenetest.For(t)

	children := make([]*retainedWidget, 1024)
	for i := range children {
		children[i] = &retainedWidget{payload: []byte{byte(i)}}
	}
	tabs := NewTabs(TabsConfig{Items: makeTabs(scenes, children)})
	tabs.Set(Tab{Title: "one", Content: scenes.Element(children[0])})
	if cap(tabs.parts) > 2*len(tabs.parts)+16 {
		t.Fatalf("tabs retained %d slots", cap(tabs.parts))
	}
	list := NewList(ListConfig[*retainedWidget]{})
	list.SetItems(children)
	list.SetItems(children[:1])
	if cap(list.items) > 2*len(list.items)+16 {
		t.Fatalf("list retains capacity %d for %d item", cap(list.items), len(list.items))
	}

	fields := make([]Field, len(children))
	for i := range fields {
		field := &retainedField{}
		field.payload = []byte{byte(i)}
		fields[i] = field
	}
	form := NewForm(FormConfig{Fields: fields})
	form.HeightForWidth(10)
	form.Set(fields[0])
	form.HeightForWidth(10)
	if cap(form.fields) > 2*len(form.fields)+16 {
		t.Fatalf("form retains capacity %d for %d field", cap(form.fields), len(form.fields))
	}

	tree := NewTree(TreeConfig[*retainedWidget]{
		Items: children, Depth: func(child *retainedWidget) int { return min(int(child.payload[0]), 1) },
	})
	tree.Open(0)
	tree.Close(0)
	if cap(tree.order) > 2*len(tree.order)+16 {
		t.Fatalf("a closed branch retains capacity %d for %d row", cap(tree.order), len(tree.order))
	}
}

func TestLongLivedModelsDetachConcreteStrings(t *testing.T) {
	scenes := scenetest.For(t)

	backing := strings.Repeat("discarded ", 1024) + "owned"
	source := backing[len(backing)-len("owned"):]
	assertDetached := func(name, got string) {
		t.Helper()
		if unsafe.StringData(got) == unsafe.StringData(source) { //nolint:gosec // compare ownership; no pointer is dereferenced.
			t.Errorf("%s retained the caller's backing string", name)
		}
	}

	group := scene.NewGroup(scene.GroupConfig{Items: []scene.Item{{Key: source, Element: scene.NewElement(scene.ElementConfig{})}}})
	assertDetached("group key", group.Items()[0].Key)

	tabs := NewTabs(TabsConfig{Items: []Tab{{Title: source}}})
	assertDetached("tab title", tabs.Items()[0].Title)

	dialog := NewDialog(DialogConfig{Title: source, Content: scenes.Element(&retainedModal{})})
	assertDetached("dialog title", dialog.Title())
	dialog.SetDescription(source)
	assertDetached("dialog description", dialog.Description())

	transcript := NewTranscript(TranscriptConfig{Key: source, Name: source})
	t.Cleanup(transcript.Close)
	assertDetached("transcript key", transcript.Element().Key())
	assertDetached("transcript name", transcript.policy.name)

	slider := NewSlider(SliderConfig{Maximum: 1})
	slider.SetLabel(source)
	assertDetached("slider label", slider.Label())

	list := NewList(ListConfig[string]{})
	list.SetPattern(source)
	assertDetached("list pattern", list.Pattern())

	editor := NewEditor(EditorConfig{})
	editor.SetText(source)
	assertDetached("editor text", editor.Text())

	selectField := NewSelect(SelectConfig[string]{})
	selectField.SetOptions([]Option[string]{{Key: source, Label: source, Value: "value"}})
	assertDetached("option key", selectField.Options()[0].Key)
	assertDetached("option label", selectField.Options()[0].Label)
}

func makeTabs(scenes *scenetest.Scope, children []*retainedWidget) []Tab {
	tabs := make([]Tab, len(children))
	for i, child := range children {
		tabs[i] = Tab{Title: strconv.Itoa(i), Content: scenes.Element(child)}
	}
	return tabs
}
