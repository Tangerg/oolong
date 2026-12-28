package layout_test

import (
	"image"
	"math"
	"slices"
	"testing"

	"github.com/Tangerg/oolong/ui/core/layout"
)

type wants struct {
	give   int
	across int
	asked  bool
}

func (w *wants) Measure(_ layout.Axis, across int) int {
	w.across, w.asked = across, true
	return w.give
}

func sizes(rects []image.Rectangle, vertical bool) []int {
	out := make([]int, len(rects))
	for i, r := range rects {
		if vertical {
			out[i] = r.Dy()
		} else {
			out[i] = r.Dx()
		}
	}
	return out
}

func equal(t *testing.T, got, want []int) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("extents = %v, want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("extents = %v, want %v", got, want)
		}
	}
}

func TestFixedSlotsAreHonoredBeforeAnythingElse(t *testing.T) {
	views := (layout.Flow{Axis: layout.Down}).Rects(image.Pt(10, 10), []layout.Slot{
		{Size: layout.Fixed(2)},
		{Size: layout.Flex(1)},
		{Size: layout.Fixed(3)},
	})
	equal(t, sizes(views, true), []int{2, 5, 3})
}

func TestFlexSlotsSplitWhatIsLeftInProportion(t *testing.T) {
	views := (layout.Flow{Axis: layout.Down}).Rects(image.Pt(4, 9), []layout.Slot{
		{Size: layout.Flex(1)},
		{Size: layout.Flex(2)},
	})
	equal(t, sizes(views, true), []int{3, 6})
}

func TestTheRoundingRemainderIsNotLost(t *testing.T) {
	views := (layout.Flow{Axis: layout.Down}).Rects(image.Pt(4, 10), []layout.Slot{
		{Size: layout.Flex(1)},
		{Size: layout.Flex(2)},
	})
	total := 0
	for _, n := range sizes(views, true) {
		total += n
	}
	if total != 10 {
		t.Fatalf("slots add up to %d units, want all 10", total)
	}
}

func TestAMeasuredSlotIsAskedAcrossTheOtherAxis(t *testing.T) {
	w := &wants{give: 3}
	views := (layout.Flow{Axis: layout.Down}).Rects(image.Pt(12, 10), []layout.Slot{
		{Size: layout.Measured(0, 0), Of: w},
		{Size: layout.Flex(1)},
	})
	if !w.asked {
		t.Fatal("the measurer was never asked")
	}
	if w.across != 12 {
		t.Fatalf("measured across %d, want the width of 12", w.across)
	}
	equal(t, sizes(views, true), []int{3, 7})
}

func TestMeasuringWorksAcrossBothAxes(t *testing.T) {
	w := &wants{give: 4}
	views := (layout.Flow{Axis: layout.Across}).Rects(image.Pt(30, 5), []layout.Slot{
		{Size: layout.Measured(0, 0), Of: w},
		{Size: layout.Flex(1)},
	})
	if w.across != 5 {
		t.Fatalf("measured across %d, want the height of 5", w.across)
	}
	equal(t, sizes(views, false), []int{4, 26})
}

func TestAMeasuredSlotIsHeldBetweenItsFloorAndItsCap(t *testing.T) {
	for _, tc := range []struct {
		name       string
		give       int
		min, max   int
		wantHeight int
	}{
		{"below the floor", 1, 3, 0, 3},
		{"above the cap", 9, 0, 4, 4},
		{"between the two", 5, 3, 8, 5},
		{"no cap at all", 9, 0, 0, 9},
	} {
		t.Run(tc.name, func(t *testing.T) {
			views := (layout.Flow{Axis: layout.Down}).Rects(image.Pt(10, 20), []layout.Slot{
				{Size: layout.Measured(tc.min, tc.max), Of: &wants{give: tc.give}},
				{Size: layout.Flex(1)},
			})
			if got := sizes(views, true)[0]; got != tc.wantHeight {
				t.Fatalf("measured slot = %d units, want %d", got, tc.wantHeight)
			}
		})
	}
}

func TestAMeasuredSlotWithNothingToAskGetsItsFloor(t *testing.T) {
	views := (layout.Flow{Axis: layout.Down}).Rects(image.Pt(10, 20), []layout.Slot{
		{Size: layout.Measured(2, 0)},
		{Size: layout.Flex(1)},
	})
	equal(t, sizes(views, true), []int{2, 18})
}

func TestNeverHandsOutMoreThanThereIs(t *testing.T) {
	views := (layout.Flow{Axis: layout.Down}).Rects(image.Pt(20, 10), []layout.Slot{
		{Size: layout.Flex(1).AtLeast(8)},
		{Size: layout.Flex(1).AtLeast(8)},
	})
	total := 0
	for _, r := range views {
		total += r.Dy()
	}
	if total != 10 {
		t.Fatalf("slots add up to %d units, want the 10 there are", total)
	}
}

func TestAZeroWeightFlexSlotStillKeepsItsFloor(t *testing.T) {
	slots := []layout.Slot{
		{Size: layout.Flex(0).AtLeast(3)},
		{Size: layout.Flex(1)},
	}
	flow := layout.Flow{}
	equal(t, flow.Divide(10, 1, slots), []int{3, 7})
	if got := flow.Wanted(1, slots); got != 3 {
		t.Fatalf("Wanted = %d, want the same three-unit floor Divide honors", got)
	}
}

func TestSizingConstructorsDoNotExpressNegativeExtents(t *testing.T) {
	got := (layout.Flow{}).Divide(12, 1, []layout.Slot{
		{Size: layout.Fixed(-1)},
		{Size: layout.Part(-1, 2)},
		{Size: layout.Flex(-1)},
		{Size: layout.Measured(-1, -1)},
	})
	equal(t, got, []int{0, 0, 0, 0})
}

func TestSizingDistinguishesOmissionFromAnExplicitZero(t *testing.T) {
	if !(layout.Sizing{}).IsZero() {
		t.Fatal("the omitted sizing policy is not its zero value")
	}
	if layout.Fixed(0).IsZero() {
		t.Fatal("Fixed(0) was mistaken for an omitted sizing policy")
	}
}

func TestExtentSumsStayNonnegativeAtIntegerLimits(t *testing.T) {
	if got := layout.Sum(-1, 2, math.MaxInt, 1); got != math.MaxInt {
		t.Fatalf("sum = %d, want saturation at %d", got, math.MaxInt)
	}
	if got := layout.Sum(-1, -2); got != 0 {
		t.Fatalf("negative extents summed to %d, want zero", got)
	}
	if got := layout.Remaining(math.MinInt, math.MaxInt); got != 0 {
		t.Fatalf("remaining negative room = %d, want zero", got)
	}
	if got := layout.Remaining(math.MaxInt, math.MaxInt, math.MaxInt); got != 0 {
		t.Fatalf("overdrawn room = %d, want zero", got)
	}
}

func TestCoordinateTranslationKeepsDirectionAtIntegerLimits(t *testing.T) {
	for _, tc := range []struct {
		at, delta, want int
	}{
		{math.MaxInt, 1, math.MaxInt},
		{math.MinInt, -1, math.MinInt},
		{math.MaxInt, -1, math.MaxInt - 1},
		{math.MinInt, 1, math.MinInt + 1},
		{-3, 5, 2},
	} {
		if got := layout.Translate(tc.at, tc.delta); got != tc.want {
			t.Errorf("Translate(%d, %d) = %d, want %d", tc.at, tc.delta, got, tc.want)
		}
	}
}

func TestRelativeCoordinateKeepsDirectionAtIntegerLimits(t *testing.T) {
	for _, tc := range []struct {
		at, origin, want int
	}{
		{math.MinInt, 1, math.MinInt},
		{math.MaxInt, -1, math.MaxInt},
		{math.MaxInt, math.MaxInt, 0},
		{math.MinInt, math.MinInt, 0},
		{2, -3, 5},
	} {
		if got := layout.Relative(tc.at, tc.origin); got != tc.want {
			t.Errorf("Relative(%d, %d) = %d, want %d", tc.at, tc.origin, got, tc.want)
		}
	}
}

func TestSizingRejectsContradictoryConstraints(t *testing.T) {
	for name, makeSizing := range map[string]func() layout.Sizing{
		"measured bounds": func() layout.Sizing { return layout.Measured(3, 2) },
		"measured floor":  func() layout.Sizing { return layout.Measured(0, 2).AtLeast(3) },
		"fixed floor":     func() layout.Sizing { return layout.Fixed(2).AtLeast(1) },
		"zero floor":      func() layout.Sizing { return (layout.Sizing{}).AtLeast(1) },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("contradictory sizing did not panic")
				}
			}()
			makeSizing()
		})
	}
}

func TestASlotSqueezedToNothingStillGetsARectangle(t *testing.T) {
	rects := (layout.Flow{Axis: layout.Down}).Rects(image.Pt(10, 1), []layout.Slot{
		{Size: layout.Fixed(1)},
		{Size: layout.Fixed(5)},
	})
	if len(rects) != 2 {
		t.Fatalf("Rects gave %d rectangles, want one per slot", len(rects))
	}
	if h := rects[1].Dy(); h != 0 {
		t.Fatalf("the squeezed slot got %d units, want none", h)
	}
}

func TestDivideAnswersWithoutRectangles(t *testing.T) {
	got := (layout.Flow{}).Divide(10, 4, []layout.Slot{{Size: layout.Fixed(3)}, {Size: layout.Flex(1)}})
	equal(t, got, []int{3, 7})
}

func TestAlignPlacesContentInASpaceWiderThanItself(t *testing.T) {
	for _, tc := range []struct {
		align layout.Align
		want  int
	}{
		{layout.Start, 0},
		{layout.Center, 3},
		{layout.End, 6},
	} {
		if got := tc.align.Offset(10, 4); got != tc.want {
			t.Errorf("align %d: offset = %d, want %d", tc.align, got, tc.want)
		}
	}
}

func TestAlignNeverPlacesContentOutsideTheSpace(t *testing.T) {
	for _, align := range []layout.Align{layout.Start, layout.Center, layout.End} {
		if got := align.Offset(4, 10); got != 0 {
			t.Errorf("align %d: content wider than its space starts at %d, want 0", align, got)
		}
	}
}

func TestAlignTreatsNegativeExtentsAsEmpty(t *testing.T) {
	for _, align := range []layout.Align{layout.Start, layout.Center, layout.End} {
		if got := align.Offset(-4, -2); got != 0 {
			t.Errorf("align %d: offset = %d, want 0", align, got)
		}
	}
}

func TestInsetReportsWhatItTakesAndWhatItLeaves(t *testing.T) {
	in := layout.Symmetric(1, 2)
	if got := in.Size(); got != image.Pt(4, 2) {
		t.Fatalf("size = %+v, want horizontal 4 and vertical 2", got)
	}
	left := in.Apply(image.Rect(0, 0, 10, 6))
	if left != image.Rect(2, 1, 8, 5) {
		t.Fatalf("inner = %v, want the region less the inset", left)
	}
}

func TestAnInsetBiggerThanItsRegionLeavesNothing(t *testing.T) {
	if left := layout.Uniform(5).Apply(image.Rect(0, 0, 4, 4)); !left.Empty() {
		t.Fatalf("inner = %v, want nothing left", left)
	}
}

func TestNegativeInsetsDoNotExpandARegion(t *testing.T) {
	inset := layout.Inset{Top: -1, Right: -2, Bottom: -3, Left: -4}
	region := image.Rect(2, 3, 8, 9)
	if got := inset.Apply(region); got != region {
		t.Fatalf("inner = %v, want the original region", got)
	}
	if got := inset.Size(); got != (image.Point{}) {
		t.Fatalf("size = %v, want zero", got)
	}
}

func TestPlacementAnchors(t *testing.T) {
	space := image.Pt(10, 6)
	for _, tc := range []struct {
		anchor layout.Anchor
		wantX  int
		wantY  int
	}{
		{layout.TopLeft, 0, 0},
		{layout.Top, 3, 0},
		{layout.TopRight, 6, 0},
		{layout.Left, 0, 2},
		{layout.Middle, 3, 2},
		{layout.Right, 6, 2},
		{layout.BottomLeft, 0, 4},
		{layout.Bottom, 3, 4},
		{layout.BottomRight, 6, 4},
	} {
		got := layout.Placement{Anchor: tc.anchor, Width: 4, Height: 2}.In(space)
		if got.Min.X != tc.wantX || got.Min.Y != tc.wantY {
			t.Errorf("anchor %d: at (%d,%d), want (%d,%d)",
				tc.anchor, got.Min.X, got.Min.Y, tc.wantX, tc.wantY)
		}
	}
}

func TestPlacementIsClampedToItsSpace(t *testing.T) {
	got := layout.Placement{Anchor: layout.Middle, Width: 100, Height: 100}.In(image.Pt(10, 6))
	if got != image.Rect(0, 0, 10, 6) {
		t.Fatalf("area = %v, want it clamped to the space", got)
	}
}

func TestPlacementWithNoSizeFillsWhatTheMarginLeaves(t *testing.T) {
	got := layout.Placement{Margin: 1}.In(image.Pt(10, 6))
	if got != image.Rect(1, 1, 9, 5) {
		t.Fatalf("area = %v, want the space less the margin", got)
	}
}

func TestPlacementWithNowhereToGo(t *testing.T) {
	if got := (layout.Placement{Margin: 10}).In(image.Pt(4, 4)); !got.Empty() {
		t.Fatalf("area = %v, want nothing", got)
	}
}

func TestPlacementNormalizesNegativeSpaceAndMargin(t *testing.T) {
	if got := (layout.Placement{Margin: -4, Width: 2, Height: 2}).In(image.Pt(5, 5)); got != image.Rect(1, 1, 3, 3) {
		t.Fatalf("negative margin placed at %v, want the zero-margin placement", got)
	}
	if got := (layout.Placement{}).In(image.Pt(-5, -5)); !got.Empty() {
		t.Fatalf("negative space produced %v, want an empty rectangle", got)
	}
}

func TestARowOfSlotsCanHaveRoomBetweenThem(t *testing.T) {
	flow := layout.Flow{Axis: layout.Across, Gap: 2}
	rects := flow.Rects(image.Pt(13, 1), []layout.Slot{
		{Size: layout.Flex(1)}, {Size: layout.Flex(1)}, {Size: layout.Flex(1)},
	})
	if len(rects) != 3 {
		t.Fatalf("divided into %d", len(rects))
	}
	for i, want := range []int{0, 5, 10} {
		if rects[i].Min.X != want || rects[i].Dx() != 3 {
			t.Fatalf("slot %d is %v, want width 3 at %d", i, rects[i], want)
		}
	}

	slots := []layout.Slot{{Size: layout.Fixed(3)}, {Size: layout.Fixed(3)}}
	if got := flow.Wanted(1, slots); got != 8 {
		t.Fatalf("two slots of three with two between them want %d", got)
	}
}

func TestTheRoomBetweenSlotsDoesNotDependOnWhatIsInThem(t *testing.T) {
	flow := layout.Flow{Axis: layout.Across, Gap: 1}
	full := flow.Rects(image.Pt(12, 1), []layout.Slot{
		{Size: layout.Fixed(4)}, {Size: layout.Fixed(3)}, {Size: layout.Fixed(2)},
	})
	empty := flow.Rects(image.Pt(12, 1), []layout.Slot{
		{Size: layout.Fixed(4)}, {Size: layout.Fixed(0)}, {Size: layout.Fixed(2)},
	})
	if full[2].Min.X != 9 {
		t.Fatalf("the third slot starts at %d", full[2].Min.X)
	}
	if empty[2].Min.X != 6 {
		t.Fatalf("with the middle slot empty the third starts at %d", empty[2].Min.X)
	}
}

func TestFlowNormalizesNegativeAndOversizedGaps(t *testing.T) {
	slots := []layout.Slot{{Size: layout.Flex(1)}, {Size: layout.Flex(1)}}
	without := (layout.Flow{Axis: layout.Across}).Rects(image.Pt(10, 1), slots)
	negative := (layout.Flow{Axis: layout.Across, Gap: -3}).Rects(image.Pt(10, 1), slots)
	if negative[0] != without[0] || negative[1] != without[1] {
		t.Fatalf("negative gap produced %v, want %v", negative, without)
	}

	bounded := (layout.Flow{Axis: layout.Across, Gap: 10}).Rects(image.Pt(3, 1), slots)
	for i, rect := range bounded {
		if rect.Min.X < 0 || rect.Max.X > 3 || rect.Min.Y < 0 || rect.Max.Y > 1 {
			t.Errorf("slot %d escaped its space: %v", i, rect)
		}
	}
	empty := (layout.Flow{Axis: layout.Down}).Rects(image.Pt(-3, -2), slots)
	for i, rect := range empty {
		if !rect.Empty() {
			t.Errorf("slot %d in negative space is %v, want empty", i, rect)
		}
	}

	huge := layout.Flow{Axis: layout.Across, Gap: math.MaxInt}
	for i, rect := range huge.Rects(image.Pt(3, 1), append(slots, layout.Slot{})) {
		if rect.Min.X < 0 || rect.Max.X > 3 {
			t.Errorf("slot %d escaped with a huge gap: %v", i, rect)
		}
	}
	if got := huge.Wanted(1, []layout.Slot{{Size: layout.Fixed(1)}, {Size: layout.Fixed(1)}, {Size: layout.Fixed(1)}}); got != math.MaxInt {
		t.Errorf("wanted = %d, want saturation at %d", got, math.MaxInt)
	}
}

func TestASlotSaysWhereContentNarrowerThanItSits(t *testing.T) {
	rects := (layout.Flow{Axis: layout.Down}).Rects(image.Pt(10, 3), []layout.Slot{
		{Size: layout.Fixed(1), Cross: layout.Cross{Size: 4, Align: layout.Center}},
		{Size: layout.Fixed(1), Cross: layout.Cross{Size: 4, Align: layout.End}},
		{Size: layout.Fixed(1)},
	})
	if got := rects[0]; got.Min.X != 3 || got.Dx() != 4 {
		t.Fatalf("centered content is at %v", got)
	}
	if got := rects[1]; got.Min.X != 6 || got.Dx() != 4 {
		t.Fatalf("content against the end is at %v", got)
	}
	if got := rects[2]; got.Min.X != 0 || got.Dx() != 10 {
		t.Fatalf("a slot that said nothing about the cross axis is %v", got)
	}

	across := (layout.Flow{Axis: layout.Across}).Rects(image.Pt(3, 8), []layout.Slot{
		{Size: layout.Fixed(1), Cross: layout.Cross{Size: 2, Align: layout.Center}},
	})
	if got := across[0]; got.Min.Y != 3 || got.Dy() != 2 {
		t.Fatalf("centered content is at %v", got)
	}
}

func TestAShareOfTheWholeIsNotAShareOfWhatIsLeft(t *testing.T) {
	half := layout.Slot{Size: layout.Part(1, 2)}
	rest := layout.Slot{Size: layout.Flex(1)}
	flow := layout.Flow{}
	equal(t, flow.Divide(20, 1, []layout.Slot{half, rest}), []int{10, 10})

	fixed := layout.Slot{Size: layout.Fixed(4)}
	equal(t, flow.Divide(20, 1, []layout.Slot{fixed, half, rest}), []int{4, 10, 6})

	third := layout.Slot{Size: layout.Flex(1)}
	equal(t, flow.Divide(20, 1, []layout.Slot{fixed, third, rest}), []int{4, 8, 8})
}

func TestArithmeticSaturatesInsteadOfWrapping(t *testing.T) {
	flow := layout.Flow{}
	if got := flow.Wanted(1, []layout.Slot{{Size: layout.Fixed(math.MaxInt)}, {Size: layout.Fixed(1)}}); got != math.MaxInt {
		t.Fatalf("wanted = %d, want saturation at %d", got, math.MaxInt)
	}
	if got := (layout.Inset{Left: math.MaxInt, Right: math.MaxInt}).Size().X; got != math.MaxInt {
		t.Fatalf("inset width = %d, want saturation at %d", got, math.MaxInt)
	}
	extreme := image.Rectangle{Min: image.Pt(math.MinInt, math.MinInt), Max: image.Pt(math.MaxInt, math.MaxInt)}
	if got := (layout.Inset{Top: 1, Right: 1, Bottom: 1, Left: 1}).Apply(extreme); got != (image.Rectangle{Min: image.Pt(math.MinInt+1, math.MinInt+1), Max: image.Pt(math.MaxInt-1, math.MaxInt-1)}) {
		t.Fatalf("inset extreme rectangle = %v", got)
	}
	if got := (layout.Placement{Margin: math.MaxInt}).In(image.Pt(math.MaxInt, math.MaxInt)); got != (image.Rectangle{}) {
		t.Fatalf("huge margin produced %v, want an empty rectangle", got)
	}

	nearWhole := flow.Divide(math.MaxInt, 1, []layout.Slot{{Size: layout.Part(math.MaxInt-1, math.MaxInt)}})
	if nearWhole[0] != math.MaxInt-1 {
		t.Fatalf("near-whole fraction = %d, want %d", nearWhole[0], math.MaxInt-1)
	}
	weighted := flow.Divide(10, 1, []layout.Slot{
		{Size: layout.Flex(math.MaxInt)},
		{Size: layout.Flex(math.MaxInt)},
		{Size: layout.Flex(math.MaxInt)},
	})
	equal(t, weighted, []int{3, 3, 4})
	if plain := flow.Divide(10, 1, []layout.Slot{
		{Size: layout.Flex(1)},
		{Size: layout.Flex(1)},
		{Size: layout.Flex(1)},
	}); !slices.Equal(weighted, plain) {
		t.Fatalf("saturated weights divided %v, want the same as %v", weighted, plain)
	}
}

func TestScaleIsOverflowSafeAndBounded(t *testing.T) {
	for _, tc := range []struct {
		name               string
		total, part, whole int
		want               int
	}{
		{name: "half", total: 10, part: 1, whole: 2, want: 5},
		{name: "rounds down", total: 10, part: 2, whole: 3, want: 6},
		{name: "negative total", total: -1, part: 1, whole: 2},
		{name: "negative part", total: 10, part: -1, whole: 2},
		{name: "empty whole", total: 10, part: 1},
		{name: "past end", total: 10, part: 3, whole: 2, want: 10},
		{name: "near maximum", total: math.MaxInt, part: math.MaxInt - 1, whole: math.MaxInt, want: math.MaxInt - 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := layout.Scale(tc.total, tc.part, tc.whole); got != tc.want {
				t.Fatalf("Scale(%d, %d, %d) = %d, want %d", tc.total, tc.part, tc.whole, got, tc.want)
			}
		})
	}
}

func TestScaleNearestRoundsHalvesUp(t *testing.T) {
	for _, tc := range []struct {
		name               string
		total, part, whole int
		want               int
	}{
		{name: "below half", total: 10, part: 1, whole: 3, want: 3},
		{name: "above half", total: 10, part: 2, whole: 3, want: 7},
		{name: "half", total: 5, part: 1, whole: 2, want: 3},
		{name: "exact", total: 10, part: 1, whole: 2, want: 5},
		{name: "negative part", total: 10, part: -1, whole: 2},
		{name: "empty whole", total: 10, part: 1},
		{name: "past end", total: 10, part: 3, whole: 2, want: 10},
		{name: "near maximum", total: math.MaxInt, part: math.MaxInt - 1, whole: math.MaxInt, want: math.MaxInt - 1},
		{name: "half of maximum", total: math.MaxInt, part: 1, whole: 2, want: math.MaxInt/2 + 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := layout.ScaleNearest(tc.total, tc.part, tc.whole); got != tc.want {
				t.Fatalf("ScaleNearest(%d, %d, %d) = %d, want %d", tc.total, tc.part, tc.whole, got, tc.want)
			}
		})
	}
}

func BenchmarkDivide(b *testing.B) {
	for _, tc := range []struct {
		name  string
		slots []layout.Slot
	}{
		{
			name: "ordinary weights",
			slots: []layout.Slot{
				{Size: layout.Fixed(4)},
				{Size: layout.Flex(1)},
				{Size: layout.Flex(2)},
				{Size: layout.Measured(2, 20), Of: layout.MeasureFunc(func(layout.Axis, int) int { return 8 })},
			},
		},
		{
			name: "saturated weights",
			slots: []layout.Slot{
				{Size: layout.Flex(int(^uint(0) >> 1))},
				{Size: layout.Flex(int(^uint(0) >> 1))},
				{Size: layout.Flex(int(^uint(0) >> 1))},
			},
		},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				(layout.Flow{}).Divide(160, 40, tc.slots)
			}
		})
	}
}

func TestMeasuredSlotUsesItsAssignedCrossSize(t *testing.T) {
	w := &wants{give: 3}
	rects := (layout.Flow{Axis: layout.Down}).Rects(image.Pt(40, 20), []layout.Slot{{Size: layout.Measured(0, 0), Cross: layout.Cross{Size: 8}, Of: w}})
	if w.across != 8 || rects[0].Dx() != 8 {
		t.Fatalf("measured %d, allocated %v", w.across, rects[0])
	}
}

func TestASatisfiableFloorSurvivesASlotBeforeIt(t *testing.T) {
	for _, tc := range []struct {
		name  string
		slots []layout.Slot
		want  []int
	}{
		{
			name: "floor after a weighted slot",
			slots: []layout.Slot{
				{Size: layout.Flex(1)},
				{Size: layout.Flex(0).AtLeast(3)},
			},
			want: []int{7, 3},
		},
		{
			name: "floor before a weighted slot",
			slots: []layout.Slot{
				{Size: layout.Flex(0).AtLeast(3)},
				{Size: layout.Flex(1)},
			},
			want: []int{3, 7},
		},
		{
			name: "a floor the weight already covers takes no more than its share",
			slots: []layout.Slot{
				{Size: layout.Flex(1).AtLeast(2)},
				{Size: layout.Flex(1)},
			},
			want: []int{5, 5},
		},
		{
			name: "floors that cannot all fit degrade in order",
			slots: []layout.Slot{
				{Size: layout.Flex(1).AtLeast(8)},
				{Size: layout.Flex(1).AtLeast(8)},
			},
			want: []int{8, 2},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := (layout.Flow{}).Divide(10, 1, tc.slots)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("Divide = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCrossWantedDoesNotAskForTheUnknownAxis(t *testing.T) {
	var widths []int
	probe := layout.MeasureFunc(func(axis layout.Axis, width int) int {
		if axis != layout.Down {
			t.Fatalf("cross measurement recursed into %v", axis)
		}
		widths = append(widths, width)
		return (12 + width - 1) / width
	})
	flow := layout.Flow{Axis: layout.Across, Gap: 1}
	got := flow.CrossWanted(14, []layout.Slot{
		{Size: layout.Fixed(4), Of: probe},
		{Size: layout.Measured(2, 7), Of: probe},
		{Size: layout.Flex(1), Of: probe},
	})
	if got != 3 || !slices.Equal(widths, []int{4, 7, 6}) {
		t.Fatalf("height %d, widths %v", got, widths)
	}
}
