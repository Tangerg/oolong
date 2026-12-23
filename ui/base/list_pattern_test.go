package base_test

import (
	"fmt"
	"image"
	"slices"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/fuzzy"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/internal/scenetest"
)

func BenchmarkPatternOverFilePaths(b *testing.B) {
	paths := make([]string, 10_000)
	for i := range paths {
		paths[i] = fmt.Sprintf("src/project-%05d/main.go", i)
	}
	paths[0] = "src/@tag/main.go"
	for _, tc := range []struct {
		name, query, next string
		matches           int
	}{
		{"absent", "#", "%", 0},
		{"absent-letters", "z", "x", 0},
		{"selective", "@", "@g", 1},
		{"dense", "ma", "mai", len(paths)},
	} {
		b.Run(tc.name, func(b *testing.B) {
			list := base.NewList(base.ListConfig[string]{Items: paths, Text: itself})
			query, next := tc.query, tc.next
			b.ReportAllocs()
			for b.Loop() {
				list.SetPattern(query)
				query, next = next, query
			}
			if list.Shown() != tc.matches {
				b.Fatalf("matched %d paths, want %d", list.Shown(), tc.matches)
			}
		})
	}
}

func sources() *base.List[string] {
	return base.NewList(base.ListConfig[string]{
		Items: []string{"core/term/pty.go", "core/grid/inline.go", "README.md"}, Text: itself,
	})
}

func TestAPatternNarrowsTheListAndRanksWhatIsLeft(t *testing.T) {
	list := sources()
	if list.Shown() != 3 {
		t.Fatalf("with no pattern %d of three items showed", list.Shown())
	}

	list.SetPattern("inline")
	if got := shownItems(list); !slices.Equal(got, []string{"core/grid/inline.go"}) {
		t.Fatalf("the matches are %q", got)
	}
	if got := list.Pattern(); got != "inline" {
		t.Fatalf("the list says it is narrowed by %q", got)
	}

	list.SetPattern("go")
	if list.Shown() != 2 || list.Len() != 3 {
		t.Fatalf("%d of %d items matched, want the two that are Go files", list.Shown(), list.Len())
	}

	list.SetPattern("zzz")
	if list.Shown() != 0 || list.Selected() != -1 {
		t.Fatalf("%d items matched a pattern nothing answers, with the cursor on %d", list.Shown(), list.Selected())
	}
	if _, ok := list.Current(); ok {
		t.Fatal("something was under the cursor with nothing matching")
	}

	list.SetPattern("")
	if got := shownItems(list); !slices.Equal(got, list.Items()) {
		t.Fatalf("an empty pattern left %q, want every item in its own place", got)
	}
}

func TestTheCursorGoesToTheTopWhenThePatternChanges(t *testing.T) {
	scenes := scenetest.For(t)

	// After a keystroke the rows under the cursor are different rows. Staying on the
	// third one would leave it on whatever landed there, which is how a reader picks
	// something they did not mean.
	list := sources()
	scenes.Paint(30, 1, list)
	list.Select(2)
	scenes.Paint(30, 1, list)
	list.SetPattern("o")
	if got, offset := list.Selected(), list.Scroll().Offset(); got != 0 || offset != 0 {
		t.Fatalf("after narrowing, the cursor is on row %d of a window scrolled to %d", got, offset)
	}
}

func TestARowIsToldWhichCharactersAnsweredThePattern(t *testing.T) {
	scenes := scenetest.For(t)

	// Without it a narrowed list cannot show why something matched, which is most of
	// what makes one usable.
	var seen base.Row[string]
	list := sources()
	list.SetRow(func(_ base.RowView, row base.Row[string]) { seen = row })
	list.SetPattern("pty")
	scenes.Paint(30, 1, list)
	want, _ := fuzzy.Score("pty", "core/term/pty.go")
	if seen.Text != "core/term/pty.go" || seen.Match.Score != want.Score || !slices.Equal(seen.Match.At, want.At) {
		t.Fatalf("the row was told %+v, want the match %+v", seen, want)
	}
}

func TestAPatternMatchesOnlyWhatAListCanRead(t *testing.T) {
	list := base.NewList(base.ListConfig[string]{Items: []string{"a", "b"}})
	if list.Shown() != 2 {
		t.Fatalf("%d items showed with nothing to narrow them", list.Shown())
	}
	list.SetPattern("a")
	if list.Shown() != 0 {
		t.Fatalf("%d items matched with no way to read them", list.Shown())
	}
}

func TestAListOwnsItsItemsAndReturnsSnapshots(t *testing.T) {
	items := []string{"alpha", "beta"}
	list := base.NewList(base.ListConfig[string]{Items: items, Text: itself})
	items[0] = "changed input"
	list.SetPattern("alpha")
	if got, ok := list.Current(); !ok || got != "alpha" {
		t.Fatalf("current = %q, %v after caller mutation", got, ok)
	}

	snapshot := list.Items()
	snapshot[0] = "changed snapshot"
	if got := list.Items()[0]; got != "alpha" {
		t.Fatalf("first item = %q after snapshot mutation", got)
	}
}

func TestReplacedItemsAnswerThePatternInForce(t *testing.T) {
	list := base.NewList(base.ListConfig[string]{Items: []string{"alpha", "beta"}, Text: itself})
	list.SetPattern("et")
	list.SetItems([]string{"gamma", "eta", "theta"})
	if got := shownItems(list); !slices.Equal(got, []string{"eta", "theta"}) || list.Pattern() != "et" {
		t.Fatalf("pattern %q shows %q of the replacement", list.Pattern(), got)
	}
}

func TestHitUsesRankedRowsWithoutChangingSelectionOrScroll(t *testing.T) {
	scenes := scenetest.For(t)

	list := base.NewList(base.ListConfig[string]{Items: []string{"other", "a", "ab", "ac", "zz"}, Text: itself})
	list.SetPattern("a")
	list.Select(2)
	root := scenes.Mount(list)
	root.Draw(grid.NewSurface(4, 2).View())
	assertRowHit(t, list.Hit, image.Pt(0, 0), 1)
	if list.Selected() != 2 || list.Scroll().Offset() != 1 {
		t.Fatal("hit changed selection or scroll")
	}
	if got, _ := list.Current(); got != "ac" {
		t.Fatalf("selection identifies %q, want ac", got)
	}
	list.Scroll().ToTop()
	assertRowHit(t, list.Hit, image.Pt(0, 0), 1)
	if list.Scroll().Offset() != 0 || list.Selected() != 2 {
		t.Fatal("hit overrode pending manual scrolling")
	}
	root.Draw(grid.NewSurface(4, 2).View())
	assertRowHit(t, list.Hit, image.Pt(0, 0), 0)
}

func TestHitRejectsMatchesNoFrameHasShown(t *testing.T) {
	scenes := scenetest.For(t)

	for _, replaceItems := range []bool{false, true} {
		list := base.NewList(base.ListConfig[string]{Items: []string{"alpha", "beta"}, Text: itself})
		list.SetPattern("a")
		probe := &hitFrameProbe{child: list}
		root := scenes.Mount(probe)
		view := grid.NewSurface(4, 3).View()
		root.Draw(view)
		assertRowHit(t, list.Hit, image.Pt(0, 1), 1)
		if replaceItems {
			list.SetItems([]string{"gamma"})
		} else {
			list.SetPattern("beta")
		}
		assertRowHit(t, list.Hit, image.Pt(0, 0), -1)
		probe.inspect = func() {
			assertRowHit(t, list.Hit, image.Pt(0, 0), -1)
		}
		root.Draw(view)
		assertRowHit(t, list.Hit, image.Pt(0, 0), 0)
		assertRowHit(t, list.Hit, image.Pt(0, 1), -1)
	}
}

func TestObserversFollowTheCurrentMatch(t *testing.T) {
	list := base.NewList(base.ListConfig[string]{Text: itself})
	var seen []string
	stop := list.Subscribe(func() {
		item, _ := list.Current()
		seen = append(seen, item)
	})
	list.SetItems([]string{"red", "green"})
	list.Select(1)
	list.SetPattern("r")
	list.SetPattern("z")
	stop()
	list.SetPattern("")
	if !slices.Equal(seen, []string{"red", "green", "red", ""}) {
		t.Fatalf("current matches %q", seen)
	}
}

func TestResetPublishesOnePatternOverItsOwnItemsFromTheTop(t *testing.T) {
	list := base.NewList(base.ListConfig[string]{Items: []string{"red", "green"}, Key: itself, Text: itself})
	list.Select(1)
	var seen []string
	list.Subscribe(func() {
		item, _ := list.Current()
		seen = append(seen, list.Pattern()+" "+item)
	})
	list.Reset("b", []string{"blue", "black"})
	list.Select(1)
	list.Reset("b", []string{"blue", "black"})
	list.SetItems([]string{"black", "blue"})
	if !slices.Equal(seen, []string{"b blue", "b black", "b blue", "b blue"}) {
		t.Fatalf("observed matches %q", seen)
	}
}

// The three tests below share one rule: what reads an item cannot take part in the
// change it is being read for.
func TestAFailedReadingLeavesThePublishedRowsIntact(t *testing.T) {
	for _, operation := range []string{"pattern", "items", "reset"} {
		t.Run(operation, func(t *testing.T) {
			fail := false
			list := base.NewList(base.ListConfig[string]{Items: []string{"alpha", "beta"}, Text: func(item string) string {
				if fail {
					panic("reading failed")
				}
				return item
			}})
			list.SetPattern("a")
			list.Select(1)
			fail = true
			if got := configurationFailure(func() { changeRows(list, operation, "b", "gamma") }); got != "reading failed" {
				t.Fatalf("reading panic = %v", got)
			}
			fail = false
			current, ok := list.Current()
			if !slices.Equal(list.Items(), []string{"alpha", "beta"}) || list.Pattern() != "a" ||
				list.Shown() != 2 || list.Selected() != 1 || !ok || current != "beta" {
				t.Fatalf("failed reading changed publication: items=%v pattern=%q rows=%d selected=%d current=%q",
					list.Items(), list.Pattern(), list.Shown(), list.Selected(), current)
			}
			list.SetPattern("b")
			if current, ok := list.Current(); !ok || current != "beta" || list.Shown() != 1 {
				t.Fatal("list could not be narrowed after a failure")
			}
		})
	}
}

func TestReadingAnItemCannotChangeTheList(t *testing.T) {
	for _, operation := range []string{"pattern", "items", "reset"} {
		t.Run(operation, func(t *testing.T) {
			var list *base.List[string]
			entered := false
			list = base.NewList(base.ListConfig[string]{Items: []string{"alpha", "beta"}, Text: func(item string) string {
				if !entered {
					entered = true
					changeRows(list, operation, "obsolete", "obsolete")
				}
				return item
			}})
			list.Select(1)
			if configurationFailure(func() { list.SetPattern("a") }) == nil {
				t.Error("reading an item changed the inputs it was read for")
			}
			current, ok := list.Current()
			if !slices.Equal(list.Items(), []string{"alpha", "beta"}) || list.Pattern() != "" ||
				list.Shown() != 2 || list.Selected() != 1 || !ok || current != "beta" {
				t.Fatalf("interrupted reading changed publication: items=%v pattern=%q rows=%d selected=%d current=%q",
					list.Items(), list.Pattern(), list.Shown(), list.Selected(), current)
			}
			list.SetPattern("b")
			if current, ok := list.Current(); !ok || current != "beta" || list.Shown() != 1 {
				t.Fatal("list could not be narrowed after interruption")
			}
		})
	}
}

func TestReadingAnItemSeesTheLastCompleteRows(t *testing.T) {
	for _, operation := range []string{"pattern", "items", "reset"} {
		t.Run(operation, func(t *testing.T) {
			var list *base.List[string]
			checking := false
			list = base.NewList(base.ListConfig[string]{Items: []string{"alpha", "beta"}, Text: func(item string) string {
				if checking && (!slices.Equal(list.Items(), []string{"alpha", "beta"}) || list.Pattern() != "a" || list.Shown() != 2) {
					t.Fatal("reading observed a partially published list")
				}
				return item
			}})
			list.SetPattern("a")
			checking = true
			changeRows(list, operation, "b", "gamma ab")
			checking = false
			want := "gamma ab"
			if operation == "pattern" {
				want = "beta"
			}
			if current, ok := list.Current(); !ok || current != want || list.Shown() != 1 {
				t.Fatalf("current=%q exists=%t rows=%d, want %s", current, ok, list.Shown(), want)
			}
		})
	}
}

func changeRows(list *base.List[string], operation, pattern, item string) {
	switch operation {
	case "pattern":
		list.SetPattern(pattern)
	case "items":
		list.SetItems([]string{item})
	case "reset":
		list.Reset(pattern, []string{item})
	}
}
