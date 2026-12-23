package scene_test

import (
	"image"
	"testing"

	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/scene"
)

// A popup is laid out from where the frame being painted shows its owner, wherever that
// is in the tree and however much of it an ancestor cuts off.
func TestALayoutFindsWhatThisFrameHasAlreadyPainted(t *testing.T) {
	block := scene.NewElement
	owner, hidden := block(scene.ElementConfig{}), block(scene.ElementConfig{})
	own, later, detached := block(scene.ElementConfig{}), block(scene.ElementConfig{}), block(scene.ElementConfig{})
	inner := scene.NewGroup(scene.GroupConfig{
		Items: []scene.Item{item("owner", owner), item("hidden", hidden)},
		Layout: func(scene.Space, []scene.Item) []image.Rectangle {
			return []image.Rectangle{image.Rect(2, 1, 9, 3), image.Rect(0, 8, 9, 9)}
		},
	})
	found := map[string]image.Rectangle{}
	var room image.Point
	popup := scene.NewGroup(scene.GroupConfig{
		Items: []scene.Item{item("own", own)},
		Layout: func(space scene.Space, _ []scene.Item) []image.Rectangle {
			room = space.Point
			clear(found)
			for name, element := range map[string]scene.Element{
				"owner": owner, "hidden": hidden, "own": own, "later": later, "detached": detached, "none": {},
			} {
				if area, ok := space.Area(element); ok {
					found[name] = area
				}
			}
			return []image.Rectangle{{}}
		},
	})
	page := scene.NewGroup(scene.GroupConfig{
		Items: []scene.Item{item("inner", inner.Element()), item("popup", popup.Element()), item("later", later)},
		Layout: func(space scene.Space, _ []scene.Item) []image.Rectangle {
			return []image.Rectangle{image.Rect(1, 1, 7, 5), image.Rect(2, 1, space.X, space.Y), {Max: space.Point}}
		},
	})
	r := root(t, scene.NewGroup(scene.GroupConfig{Axis: layout.Down, Items: []scene.Item{
		{Element: block(scene.ElementConfig{}), Size: layout.Fixed(1)}, {Element: page.Element(), Size: layout.Flex(1)},
	}}).Element())
	draw(t, r, 12, 8, 0)
	// The owner starts at 3,2 of the page and is cut off after column 6.
	want := image.Rect(1, 1, 5, 3)
	if len(found) != 1 || found["owner"] != want || room != image.Pt(10, 6) {
		t.Fatalf("in %v found %v, want the owner at %v", room, found, want)
	}
}
