package kit_test

import (
	"image"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
	"github.com/Tangerg/oolong/ui/kit"
)

type panelChild struct {
	focused bool
	focuses int
	across  int
	event   input.Event
	// deaf refuses every event, which is how a press that begins no interaction is
	// told apart from one that does.
	deaf bool
}

type callbackChild struct {
	panelChild
	on func(bool)
}

type passiveFocusBody struct{ calls int }

func (*passiveFocusBody) Draw(scene.Frame) {}
func (p *passiveFocusBody) Focus(bool)     { p.calls++ }

func TestPanelDoesNotFocusAPassiveBody(t *testing.T) {
	scenes := scenetest.For(t)

	body := &passiveFocusBody{}
	panel := kit.NewPanel(kit.PanelConfig{Content: scenes.Element(body)})
	scenes.Focus(panel, true)
	scenes.Focus(panel, false)
	if body.calls != 0 {
		t.Fatal("a passive body received keyboard focus")
	}
}

func (c *callbackChild) Focus(has bool) {
	c.panelChild.Focus(has)
	if on := c.on; on != nil {
		c.on = nil
		on(has)
	}
}

func TestPanelReplacementCallbackOwnsTheFinalChild(t *testing.T) {
	scenes := scenetest.For(t)

	a, b, c := &callbackChild{}, &callbackChild{}, &callbackChild{}
	panel := kit.NewPanel(kit.PanelConfig{Content: scenes.Element(a)})
	root := scenes.Mount(panel)
	a.on = func(bool) { panel.SetContent(scenes.Element(c)) }
	panel.SetContent(scenes.Element(b))
	root.FlushNotifications()
	root.FlushNotifications()
	if panel.Content() != scenes.Element(c) || a.focused || b.focused || !c.focused {
		t.Fatalf("content=%v focus=%v/%v/%v", panel.Content(), a.focused, b.focused, c.focused)
	}
}

func (c *panelChild) Draw(frame scene.Frame) {
	frame.Text(0, 0, "inside", grid.Style{})
}

func (c *panelChild) HeightForWidth(across int) int {
	c.across = across
	return 2
}

func (c *panelChild) Focus(has bool) {
	c.focused = has
	c.focuses++
}

func (c *panelChild) Handle(event input.Event) bool {
	if c.deaf {
		return false
	}
	c.event = event
	return true
}

func TestPanelIsTheLiveCounterpartToBox(t *testing.T) {
	scenes := scenetest.For(t)

	child := &panelChild{}
	panel := kit.NewPanel(kit.PanelConfig{Scope: kit.Theme{Glyphs: kit.Unicode()}.Scope(), Content: scenes.Element(child)})
	panel.SetFrame(kit.Frame{Padding: layout.Uniform(1), Title: "pane"})

	rows := scenes.Paint(12, 5, panel)
	if !strings.Contains(rows[0], "pane") || !strings.Contains(rows[2], "inside") {
		t.Fatalf("panel drew:\n%s\nwant its title and child inside the frame", strings.Join(rows, "\n"))
	}
	if got := panel.HeightForWidth(12); got != 6 {
		t.Fatalf("HeightForWidth = %d, want child height 2 plus four rows of chrome", got)
	}
	if child.across != 8 {
		t.Fatalf("child measured at width %d, want the 12 columns minus four columns of chrome", child.across)
	}
}

// A popup sized around its candidates asks the panel, which adds its own frame,
// instead of adding the frame to the candidates' width by hand.
func TestPanelMeasuresAcrossAroundACompletion(t *testing.T) {
	completion := base.NewCompletion(base.CompletionConfig{})
	completion.Offer(base.Token{}, []base.Candidate{{Text: "short"}, {Text: "longest"}})
	hint := scene.NewElement(scene.ElementConfig{})
	body := scene.NewGroup(scene.GroupConfig{Axis: layout.Down, Items: []scene.Item{{Element: completion.Element(), Size: layout.Measured(0, 0)}, {Element: hint, Size: layout.Fixed(1)}}})
	box := kit.Box{Theme: kit.Theme{Glyphs: kit.Unicode()}, Padding: layout.Symmetric(0, 1)}
	panel := kit.NewPanel(kit.PanelConfig{Scope: box.Theme.Scope(), Frame: box.Frame, Content: body.Element()})
	if got, want := panel.Element().Measure(layout.Across, 10), completion.Width()+box.Overhead().X; got != want {
		t.Fatalf("panel across = %d, want the widest candidate plus the frame, %d", got, want)
	}
}

func TestPanelPreservesFocusAndTranslatesPointerCoordinates(t *testing.T) {
	scenes := scenetest.For(t)

	child := &panelChild{}
	panel := kit.NewPanel(kit.PanelConfig{Scope: kit.Theme{Glyphs: kit.Unicode()}.Scope(), Content: scenes.Element(child)})
	panel.SetFrame(kit.Frame{Padding: layout.Uniform(1)})
	root := scenes.Mount(panel)
	root.Draw(grid.NewSurface(12, 6).View())

	scenes.Focus(panel, true)
	if !child.focused {
		t.Fatal("panel did not pass keyboard ownership to its child")
	}
	if scenes.Mount(panel).Handle(input.Mouse{Pos: image.Pt(0, 0), Action: input.MouseDown}) {
		t.Fatal("panel passed a press on its border to its child")
	}
	if !scenes.Mount(panel).Handle(input.Mouse{Pos: image.Pt(3, 2), Action: input.MouseDown}) {
		t.Fatal("panel declined a press inside its content")
	}
	got, ok := child.event.(input.Mouse)
	if !ok || got.Pos != image.Pt(1, 0) {
		t.Fatalf("child received %#v, want a pointer at its local coordinate (1,0)", child.event)
	}
}

func TestPanelTransfersFocusWhenItsContentChanges(t *testing.T) {
	scenes := scenetest.For(t)

	first := &panelChild{}
	second := &panelChild{}
	panel := kit.NewPanel(kit.PanelConfig{Scope: kit.Theme{Glyphs: kit.Unicode()}.Scope(), Content: scenes.Element(first)})
	root := scenes.Mount(panel)
	if panel.Content() != scenes.Element(first) || !first.focused {
		t.Fatal("a new panel did not give its content the keyboard")
	}
	panel.SetContent(scenes.Element(first))
	root.FlushNotifications()
	if first.focuses != 1 {
		t.Fatalf("same panel content received %d focus transitions, want only construction", first.focuses)
	}

	scenes.Focus(panel, false)
	panel.SetContent(scenes.Element(second))
	if first.focused || second.focused {
		t.Fatal("content installed in a blurred panel received the keyboard")
	}

	scenes.Focus(panel, true)
	panel.SetContent(scenes.Element(first))
	scenes.Mount(panel).FlushNotifications()
	if second.focused || !first.focused {
		t.Fatal("replacing focused content did not transfer keyboard ownership")
	}
}

// TestPanelKeepsAGestureThatLeavesItsInterior is the rule a panel inherits rather
// than invents: a press decides who owns the interaction, and the drag and release
// that follow belong to that owner wherever the pointer goes. Testing the interior
// on every event would stop a selection at the frame and, worse, never deliver the
// release, leaving the child believing it is still being dragged.
func TestPanelKeepsAGestureThatLeavesItsInterior(t *testing.T) {
	scenes := scenetest.For(t)

	child := &panelChild{}
	panel := kit.NewPanel(kit.PanelConfig{Scope: kit.Theme{Glyphs: kit.Unicode()}.Scope(), Content: scenes.Element(child)})
	scenes.Mount(panel).Draw(grid.NewSurface(10, 6).View())

	press := input.Mouse{Pos: image.Pt(3, 3), Action: input.MouseDown}
	if !scenes.Mount(panel).Handle(press) {
		t.Fatal("panel declined a press inside its content")
	}
	for _, away := range []input.Mouse{
		{Pos: image.Pt(0, 3), Action: input.MouseDrag}, // onto the frame
		{Pos: image.Pt(4, 0), Action: input.MouseDrag}, // past it
	} {
		if !scenes.Mount(panel).Handle(away) {
			t.Fatalf("panel dropped a drag at %v that began inside it", away.Pos)
		}
	}
	release := input.Mouse{Pos: image.Pt(4, 0), Action: input.MouseUp}
	if !scenes.Mount(panel).Handle(release) {
		t.Fatal("panel dropped the release that ends the gesture")
	}
	// The gesture is over, so the interior decides again.
	if scenes.Mount(panel).Handle(input.Mouse{Pos: image.Pt(0, 3), Action: input.MouseDrag}) {
		t.Fatal("panel kept the gesture after its release")
	}
}

// TestPanelDoesNotTakeAGestureItsChildRefused keeps the hold honest: a press the
// child declined is not an interaction, and holding one would swallow the release
// belonging to whatever the pointer is really over.
func TestPanelDoesNotTakeAGestureItsChildRefused(t *testing.T) {
	scenes := scenetest.For(t)

	child := &panelChild{deaf: true}
	panel := kit.NewPanel(kit.PanelConfig{Scope: kit.Theme{Glyphs: kit.Unicode()}.Scope(), Content: scenes.Element(child)})
	scenes.Mount(panel).Draw(grid.NewSurface(10, 6).View())

	if scenes.Mount(panel).Handle(input.Mouse{Pos: image.Pt(3, 3), Action: input.MouseDown}) {
		t.Fatal("panel claimed a press its child refused")
	}
	if scenes.Mount(panel).Handle(input.Mouse{Pos: image.Pt(4, 0), Action: input.MouseDrag}) {
		t.Fatal("panel held a gesture its child never took")
	}
}

func TestPanelKeepsFocusedDescendantWhenReinstallingContent(t *testing.T) {
	focusable := func() bool { return true }
	first := scene.NewElement(scene.ElementConfig{Focusable: focusable})
	second := scene.NewElement(scene.ElementConfig{Focusable: focusable})
	child := scene.NewGroup(scene.GroupConfig{Items: []scene.Item{{Element: first}, {Element: second}}}).Element()
	panel := kit.NewPanel(kit.PanelConfig{Content: child})
	root, err := scene.NewRoot(scene.RootConfig{Element: panel.Element()})
	testcheck.NoError(t, err)
	defer root.Close()
	testcheck.NoError(t, second.RequestFocus())
	before := root.Progress().ModelRevision
	panel.SetContent(child)
	if root.Progress().ModelRevision != before {
		t.Fatal("unchanged panel content published a new model revision")
	}
	if !second.Focused() {
		t.Fatal("unchanged panel content moved focus away from its selected descendant")
	}
}

func TestPanelProjectsCurrentEdgeLabels(t *testing.T) {
	label := "old"
	p := kit.NewPanel(kit.PanelConfig{Scope: kit.Theme{Glyphs: kit.Unicode()}.Scope(), Title: func() string { return label }, Footer: func() string { return label }})
	root := scenetest.For(t).Mount(p.Element())
	v := grid.NewSurface(20, 4).View()
	root.Draw(v)
	label = "new"
	p.Element().Invalidate()
	root.Draw(v)
	for _, y := range []int{0, 3} {
		var row strings.Builder
		for x := range 20 {
			row.WriteString(gridtest.CellAt(v, x, y).Content())
		}
		if !strings.Contains(row.String(), label) {
			t.Fatalf("stale edge %q", row.String())
		}
	}
}
