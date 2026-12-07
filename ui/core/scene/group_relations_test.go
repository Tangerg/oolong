package scene_test

import (
	"errors"
	"testing"

	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestSiblingRelationsRejectTheWholeChange(t *testing.T) {
	left, right, foreign := scene.NewGroup(scene.GroupConfig{}), scene.NewGroup(scene.GroupConfig{}), scene.NewGroup(scene.GroupConfig{})
	parent := scene.NewGroup(scene.GroupConfig{Items: []scene.Item{{Element: left.Element()}, {Element: right.Element()}}})
	r := root(t, parent.Element())
	_ = root(t, foreign.Element())
	original := scene.NewElement(scene.ElementConfig{})
	testcheck.NoError(t, left.Set(scene.Item{Element: original}))
	lease := original.Target()
	shared := scene.NewElement(scene.ElementConfig{})
	change := func(g *scene.Group, e scene.Element) scene.GroupItems {
		return scene.GroupItems{Group: g, Items: []scene.Item{{Element: e}}}
	}
	for _, tc := range []struct {
		name   string
		second scene.GroupItems
		want   error
	}{
		{"shared node", change(right, shared), scene.ErrDuplicate},
		{"repeated group", change(left, shared), scene.ErrDuplicate},
		{"late cycle", change(right, parent.Element()), scene.ErrCycle},
		{"foreign root", change(foreign, shared), scene.ErrInvalid},
		{"cross-parent transfer", change(right, original), scene.ErrMounted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changes := []scene.GroupItems{change(left, shared), tc.second}
			wake := r.Changes()
			if err := parent.Replace(func(func()) { t.Fatal("rejected edit settled its model") }, changes...); !errors.Is(err, tc.want) {
				t.Fatalf("replace=%v want %v", err, tc.want)
			}
			if original.Target() != lease || shared.Alive() || len(right.Items()) != 0 {
				t.Fatal("invalid sibling update altered an attachment")
			}
			select {
			case <-wake:
				t.Fatal("invalid sibling update woke the scene")
			default:
			}
		})
	}
}

func TestGroupPublishesOnlyWhenItsModelsHaveSettled(t *testing.T) {
	for _, mounted := range []bool{false, true} {
		g := scene.NewGroup(scene.GroupConfig{})
		child := scene.NewElement(scene.ElementConfig{})
		var owner *scene.Root
		if mounted {
			owner = root(t, g.Element())
		}
		var saved func()
		err := g.Replace(func(notify func()) {
			if item, ok := g.At(0); !ok || item.Element != child {
				t.Fatal("model settlement saw the previous relation")
			}
			if err := g.Set(); !errors.Is(err, scene.ErrBusy) {
				t.Fatalf("changed tree before publication: %v", err)
			}
			g.Element().ReadOnly(func() {
				defer func() {
					if err, _ := recover().(error); !errors.Is(err, scene.ErrBusy) {
						t.Errorf("nested observation released settlement: %v", err)
					}
				}()
				notify()
			})
			if err := child.CheckMutation(); !errors.Is(err, scene.ErrBusy) {
				t.Fatalf("nested refusal lost the outer borrow: %v", err)
			}
			notify()
			testcheck.NoError(t, child.CheckMutation())
			saved = notify
		}, scene.GroupItems{Group: g, Items: []scene.Item{{Element: child}}})
		testcheck.NoError(t, err)
		if mounted {
			wake := owner.Changes()
			saved()
			select {
			case <-wake:
				t.Fatal("a spent notification woke the scene again")
			default:
			}
		}
	}
}

func TestGroupPublishesAnInstalledRelationOnUnwind(t *testing.T) {
	g := scene.NewGroup(scene.GroupConfig{})
	r := root(t, g.Element())
	child := scene.NewElement(scene.ElementConfig{})
	wake := r.Changes()
	func() {
		defer func() {
			if recover() != "interrupted" {
				t.Fatal("lost settlement failure")
			}
		}()
		_ = g.Replace(func(func()) { panic("interrupted") }, scene.GroupItems{Group: g, Items: []scene.Item{{Element: child}}})
	}()
	testcheck.NoError(t, child.CheckMutation())
	if !child.Alive() {
		t.Fatal("installed relation lost its attachment")
	}
	select {
	case <-wake:
	default:
		t.Fatal("installed relation did not wake the scene")
	}
}
