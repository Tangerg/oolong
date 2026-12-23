package scene_test

import (
	"slices"
	"testing"

	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

// focusReports is a group of two controls beside a third, and what the group heard
// about focus since it settled on the first.
type focusReports struct {
	root            *scene.Root
	outer           *scene.Group
	inside, outside *routedControl
	heard           []bool
}

func newFocusReports(t *testing.T) *focusReports {
	t.Helper()
	first := control()
	f := &focusReports{inside: control(), outside: control()}
	inner := scene.NewGroup(scene.GroupConfig{
		Items:   []scene.Item{item("first", first.element), item("second", f.inside.element)},
		Element: scene.ElementConfig{FocusChanged: func(within bool) { f.heard = append(f.heard, within) }},
	})
	f.outer = scene.NewGroup(scene.GroupConfig{Items: []scene.Item{item("inner", inner.Element()), item("outside", f.outside.element)}})
	f.root = root(t, f.outer.Element())
	f.root.FlushNotifications()
	return f
}

func TestAGroupHearsFocusEnterAndLeaveWhatItHolds(t *testing.T) {
	f := newFocusReports(t)
	move := func(to *routedControl) {
		testcheck.NoError(t, to.element.RequestFocus())
		f.root.FlushNotifications()
	}
	move(f.inside)
	if !slices.Equal(f.heard, []bool{true}) {
		t.Fatalf("moving focus between two children was reported: %v", f.heard)
	}
	move(f.outside)
	move(f.inside)
	if !slices.Equal(f.heard, []bool{true, false, true}) {
		t.Fatalf("heard %v, want focus to enter, leave and enter", f.heard)
	}
}

func TestAFocusThatCameBackWasNotLost(t *testing.T) {
	f := newFocusReports(t)
	testcheck.NoError(t, f.outside.element.RequestFocus())
	testcheck.NoError(t, f.inside.element.RequestFocus())
	f.root.FlushNotifications()
	if !slices.Equal(f.heard, []bool{true}) || len(f.outside.focus) != 0 {
		t.Fatalf("group heard %v and the element passed over heard %v", f.heard, f.outside.focus)
	}
}

func TestADetachedGroupHearsItsFocusLeave(t *testing.T) {
	f := newFocusReports(t)
	testcheck.NoError(t, f.outer.Set(item("outside", f.outside.element)))
	f.root.FlushNotifications()
	if !slices.Equal(f.heard, []bool{true, false}) {
		t.Fatalf("heard %v, want the focus it took along to end", f.heard)
	}
}

func TestAGroupHearsItsFocusEndWithTheScene(t *testing.T) {
	f := newFocusReports(t)
	f.root.Close()
	if !slices.Equal(f.heard, []bool{true, false}) {
		t.Fatalf("heard %v, want the focus a closed scene had to end", f.heard)
	}
}
