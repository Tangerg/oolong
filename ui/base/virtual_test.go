package base_test

import (
	"errors"
	"fmt"
	"image"
	"math"
	"reflect"
	"testing"

	"github.com/Tangerg/oolong/ui/base"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

type virtualSource struct {
	revision  uint64
	keys      []base.ItemKey
	calls     int
	mutate    bool
	heights   []int
	duplicate bool
}

func (s *virtualSource) Revision() uint64 { return s.revision }
func (s *virtualSource) Len() int         { return len(s.keys) }
func (s *virtualSource) Key(i int) base.ItemKey {
	if s.duplicate {
		return "duplicate"
	}
	return s.keys[i]
}

func (s *virtualSource) Measure(index, width int) int {
	s.calls++
	if s.mutate {
		s.revision++
	}
	if s.heights != nil {
		return s.heights[index]
	}
	return 1 + index%3 + 20/width
}

func virtualData(n int) *virtualSource {
	s := &virtualSource{revision: 1, keys: make([]base.ItemKey, n)}
	for i := range n {
		s.keys[i] = base.ItemKey(fmt.Sprintf("row-%d", i))
	}
	return s
}

func TestVirtualWindowRejectsATypedNilSourceAtConstruction(t *testing.T) {
	var source *virtualSource
	cfg := base.VirtualConfig{Source: source}
	if err := cfg.Validate(); err == nil {
		t.Fatal("typed nil source passed validation")
	}
	mustPanic(t, func() { base.NewVirtualWindow(cfg) })
}

func TestVirtualWindowMeasuresAndMountsOnlyBoundedWindow(t *testing.T) {
	data := virtualData(10000)
	builds := 0
	window := base.NewVirtualWindow(base.VirtualConfig{Source: data, EstimatedHeight: 2, Overscan: 2, MaxMeasurementsPerResolve: 32, Build: func(key base.ItemKey) scene.Element {
		builds++
		return scene.NewElement(scene.ElementConfig{Key: string(key), Paint: func(frame scene.Frame) { frame.Text(0, 0, string(key), grid.Style{}) }})
	}})
	first, err := window.Resolve(40, 10, 0)
	testcheck.NoError(t, err)
	if data.calls > 32 || builds > 32 || len(first.Items) > 32 || first.Exact {
		t.Fatalf("eager dataset rendering calls=%d builds=%d range=%+v", data.calls, builds, first)
	}
	root, err := scene.NewRoot(scene.RootConfig{Element: window.Element()})
	testcheck.NoError(t, err)
	defer root.Close()
	candidate, err := root.Prepare(grid.NewSurface(40, 10).View())
	testcheck.NoError(t, err)
	candidate.Commit(1)
	root.Wrote(1)
	firstTarget := window.Element().Target()
	for offset := range 100 {
		before := data.calls
		current, err := window.Resolve(40, 10, offset*50)
		testcheck.NoError(t, err)
		if data.calls-before > 32 || window.Cached() > data.Len() || len(current.Items) > 32 {
			t.Fatal("measurement work, dataset metadata or mounted window exceeded its bound")
		}
	}
	if window.Element().Target() != firstTarget {
		t.Fatal("window replaced its scene identity")
	}
}

func TestVirtualWindowDatasetChangeAndBudgetFailureAreAtomic(t *testing.T) {
	data := virtualData(10)
	window := base.NewVirtualWindow(base.VirtualConfig{Source: data, MaxItems: 12, MaxMeasurementsPerResolve: 32})
	before, err := window.Resolve(40, 3, 0)
	testcheck.NoError(t, err)
	data.keys = append(data.keys, "unversioned")
	if _, err = window.Resolve(40, 3, 0); !errors.Is(err, base.ErrVirtualSourceChanged) {
		t.Fatalf("unversioned dataset growth = %v", err)
	}
	data.keys = data.keys[:len(data.keys)-1]
	data.duplicate = true
	data.revision++
	if _, err := window.Resolve(40, 3, 0); err == nil {
		t.Fatal("duplicate keys accepted")
	}
	if got := window.Snapshot(); got.Revision != before.Revision || got.Total != before.Total {
		t.Fatal("failed data resolution replaced owner state")
	}
	data.duplicate = false
	data.mutate = true
	data.revision++
	if _, err := window.Resolve(10, 3, 0); !errors.Is(err, base.ErrVirtualSourceChanged) {
		t.Fatalf("changing source=%v", err)
	}
	if window.Snapshot().Revision != before.Revision {
		t.Fatal("mid-measure source changes committed")
	}
}

func TestVirtualWindowDoesNotPretendUnknownHeightsAreExact(t *testing.T) {
	data := virtualData(3)
	window := base.NewVirtualWindow(base.VirtualConfig{Source: data, MaxMeasurementsPerResolve: 8})
	complete, err := window.Resolve(40, 20, 0)
	testcheck.NoError(t, err)
	if !complete.Exact || complete.Total != 6 {
		t.Fatalf("fully measured range=%+v", complete)
	}
	snapshot := window.Snapshot()
	snapshot.Items[0].Top = 999
	if window.Snapshot().Items[0].Top == 999 {
		t.Fatal("snapshot mutated the window")
	}
}

func TestVirtualWindowResolveIsAnOwnerPhase(t *testing.T) {
	data := virtualData(1)
	window := base.NewVirtualWindow(base.VirtualConfig{Source: data, Build: func(key base.ItemKey) scene.Element { return scene.NewElement(scene.ElementConfig{Key: string(key)}) }})
	var err error
	if _, err = window.Resolve(20, 2, 0); err != nil {
		t.Fatalf("window.Resolve: %v", err)
	}
	element := scene.NewElement(scene.ElementConfig{Paint: func(scene.Frame) {
		if _, err = window.Resolve(20, 2, 0); !errors.Is(err, scene.ErrBusy) {
			t.Fatalf("resolve inside paint=%v", err)
		}
	}})
	group := scene.NewGroup(scene.GroupConfig{Layout: func(scene.Space, []scene.Item) []image.Rectangle {
		return []image.Rectangle{image.Rect(0, 0, 20, 2), image.Rect(0, 0, 20, 2)}
	}})
	if err = group.Set(scene.Item{Element: window.Element()}, scene.Item{Element: element}); err != nil {
		t.Fatalf("group.Set: %v", err)
	}
	root, err := scene.NewRoot(scene.RootConfig{Element: group.Element()})
	testcheck.NoError(t, err)
	defer root.Close()
	candidate, err := root.Prepare(grid.NewSurface(20, 2).View())
	testcheck.NoError(t, err)
	candidate.Commit(1)
}

func TestMeasuredVirtualWindowCanMountWithoutAnItemBuilder(t *testing.T) {
	window := base.NewVirtualWindow(base.VirtualConfig{Source: virtualData(3)})
	current, err := window.Resolve(20, 3, 0)
	if err != nil || len(current.Items) == 0 {
		t.Fatalf("range=%+v error=%v", current, err)
	}
	root, err := scene.NewRoot(scene.RootConfig{Element: window.Element()})
	testcheck.NoError(t, err)
	t.Cleanup(root.Close)
	candidate, err := root.Prepare(grid.NewSurface(20, 3).View())
	testcheck.NoError(t, err)
	candidate.Commit(1)
}

func TestVirtualChildFocusSeesItsPublishedRange(t *testing.T) {
	data := virtualData(3)
	var window *base.VirtualWindow
	var seen base.VirtualRange
	var err error
	window = base.NewVirtualWindow(base.VirtualConfig{Source: data, Build: func(key base.ItemKey) scene.Element {
		return scene.NewElement(scene.ElementConfig{Key: string(key), Focusable: func() bool { seen = window.Snapshot(); return true }})
	}})
	root, err := scene.NewRoot(scene.RootConfig{Element: window.Element()})
	testcheck.NoError(t, err)
	t.Cleanup(root.Close)
	got, err := window.Resolve(20, 1, 0)
	testcheck.NoError(t, err)
	if len(seen.Items) != 1 || seen.Items[0] != got.Items[0] || seen.Revision != got.Revision {
		t.Fatalf("newly attached child observed stale window %+v; want %+v", seen, got)
	}
}

func TestVirtualRefinementPreservesTheRequestedViewport(t *testing.T) {
	data := virtualData(1)
	data.heights = []int{7}
	window := base.NewVirtualWindow(base.VirtualConfig{Source: data})
	result, err := window.Resolve(20, 2, 100)
	testcheck.NoError(t, err)
	if !result.Exact || result.Offset != 5 {
		t.Errorf("refined end viewport = %+v; want offset 5", result)
	}
	result, err = window.Resolve(20, 0, 1)
	testcheck.NoError(t, err)
	if len(result.Items) != 0 {
		t.Errorf("zero-height viewport materialized %+v", result.Items)
	}
	data = virtualData(3)
	data.heights = []int{1, 0, 2}
	window = base.NewVirtualWindow(base.VirtualConfig{Source: data})
	result, err = window.Resolve(20, 8, 0)
	testcheck.NoError(t, err)
	if len(result.Items) != 2 || result.Items[0].Index != 0 || result.Items[1].Index != 2 {
		t.Errorf("visible range includes an empty item: %+v", result.Items)
	}
}

func TestVirtualWindowKeepsMeasuredPrefixGeometryUntilItsSourceChanges(t *testing.T) {
	data := virtualData(3)
	data.heights = []int{10, 10, 10}
	window := base.NewVirtualWindow(base.VirtualConfig{Source: data, MaxMeasurementsPerResolve: 1})
	var err error
	if _, err = window.Resolve(20, 1, 0); err != nil {
		t.Fatalf("window.Resolve: %v", err)
	}
	second, err := window.Resolve(20, 1, 10)
	testcheck.NoError(t, err)
	if second.Items[0].Top != 10 || second.Total != 21 || window.Cached() != 2 {
		t.Fatalf("measured prefix was lost: %+v, cached=%d", second, window.Cached())
	}
	calls := data.calls
	for range 3 {
		repeated, repeatErr := window.Resolve(20, 1, 10)
		if repeatErr != nil || !reflect.DeepEqual(repeated, second) || data.calls != calls {
			t.Fatalf("unchanged source and viewport changed geometry: %+v, calls=%d, error=%v", repeated, data.calls, repeatErr)
		}
	}
	if _, err = window.Resolve(20, 1, 20); err != nil {
		t.Fatalf("window.Resolve: %v", err)
	}
	if window.Cached() != data.Len() || !window.Snapshot().Exact {
		t.Fatalf("complete geometry was not retained: %+v, cached=%d", window.Snapshot(), window.Cached())
	}
	data.revision++
	data.heights = []int{2, 2, 2}
	changed, err := window.Resolve(20, 1, 0)
	if err != nil || changed.Total != 4 || window.Cached() != 1 {
		t.Fatalf("source revision retained stale geometry: %+v, cached=%d, error=%v", changed, window.Cached(), err)
	}
	data.heights[0] = 3
	resized, err := window.Resolve(10, 1, 0)
	if err != nil || resized.Total != 5 || window.Cached() != 1 {
		t.Fatalf("width retained stale geometry: %+v, cached=%d, error=%v", resized, window.Cached(), err)
	}
}

func TestVirtualMeasurementBudgetFailurePreservesGeometry(t *testing.T) {
	data := virtualData(3)
	data.heights = []int{2, 2, 2}
	window := base.NewVirtualWindow(base.VirtualConfig{Source: data, MaxMeasurementsPerResolve: 1})
	before, err := window.Resolve(20, 1, 0)
	testcheck.NoError(t, err)
	if _, err := window.Resolve(20, 6, 0); !errors.Is(err, base.ErrVirtualLimit) {
		t.Fatalf("measurement limit error = %v", err)
	}
	if !reflect.DeepEqual(window.Snapshot(), before) || window.Cached() != 1 {
		t.Fatal("failed resolution published partial geometry")
	}
}

func TestVirtualWindowMeasuresOnlyUntilTheViewportIsFull(t *testing.T) {
	data := virtualData(4)
	data.heights = []int{10, 1, 1, 1}
	window := base.NewVirtualWindow(base.VirtualConfig{Source: data, MaxMeasurementsPerResolve: 1})
	got, err := window.Resolve(40, 4, 0)
	testcheck.NoError(t, err)
	if data.calls != 1 || len(got.Items) != 1 || got.Items[0].Index != 0 || got.Total != 13 || got.Exact {
		t.Fatalf("first item fills viewport: range=%+v measurements=%d", got, data.calls)
	}
}

func TestVirtualWindowRefusesAnUnrepresentableRowTotalAtomically(t *testing.T) {
	data := virtualData(2)
	data.heights = []int{1, math.MaxInt}
	window := base.NewVirtualWindow(base.VirtualConfig{Source: data})
	before, err := window.Resolve(40, 1, 0)
	testcheck.NoError(t, err)
	if _, err = window.Resolve(40, 1, 1); !errors.Is(err, base.ErrVirtualLimit) {
		t.Fatalf("overflowing row total: %v", err)
	}
	if window.Cached() != 1 || !reflect.DeepEqual(window.Snapshot(), before) {
		t.Fatal("refused row total changed the accepted measurements or viewport")
	}
	data.revision++
	data.heights[0] = 0
	last, err := window.Resolve(40, 2, math.MaxInt)
	testcheck.NoError(t, err)
	if !last.Exact || last.Total != math.MaxInt || last.Offset != math.MaxInt-2 || len(last.Items) != 1 || last.Items[0].Index != 1 {
		t.Fatalf("last two rows of representable range: %+v", last)
	}
}

func BenchmarkVirtualWindowResolve(b *testing.B) {
	data := virtualData(100_000)
	for _, workload := range []string{"scroll", "seek", "resize"} {
		b.Run(workload, func(b *testing.B) {
			window := base.NewVirtualWindow(base.VirtualConfig{Source: data, EstimatedHeight: 2})
			_, err := window.Resolve(80, 24, 0)
			testcheck.NoError(b, err)
			width, offset := 80, 0
			b.ReportAllocs()
			for b.Loop() {
				switch workload {
				case "scroll":
					offset = (offset + 1) % 1024
				case "seek":
					offset = (offset + 7919) % 190_000
				case "resize":
					width = 161 - width
				}
				if _, err := window.Resolve(width, 24, offset); err != nil {
					b.Fatalf("window.Resolve: %v", err)
				}
			}
		})
	}
}

func BenchmarkVirtualWindowScrollFrame(b *testing.B) {
	const width, height = 80, 24
	built := 0
	window := base.NewVirtualWindow(base.VirtualConfig{
		Source: virtualData(100_000), EstimatedHeight: 2,
		Build: func(key base.ItemKey) scene.Element {
			built++
			return scene.NewElement(scene.ElementConfig{Key: string(key), Paint: func(frame scene.Frame) {
				_, h := frame.Size()
				for y := range h {
					frame.Text(0, y, string(key), grid.Style{})
				}
			}})
		},
	})
	root, err := scene.NewRoot(scene.RootConfig{Element: window.Element()})
	testcheck.NoError(b, err)
	b.Cleanup(root.Close)
	surface := grid.NewSurface(width, height)
	var sequence uint64
	draw := func(offset int) {
		if _, err := window.Resolve(width, height, offset); err != nil {
			b.Fatalf("window.Resolve: %v", err)
		}
		surface.Reset()
		frame, err := root.Prepare(surface.View())
		if err != nil {
			b.Fatalf("root.Prepare: %v", err)
		}
		sequence++
		frame.Commit(sequence)
		root.Wrote(sequence)
		root.FlushNotifications()
	}
	draw(0)
	initial, offset := built, 0
	b.ReportAllocs()
	for b.Loop() {
		offset = (offset + 1) % 1024
		draw(offset)
	}
	items := window.Snapshot().Items
	if built <= initial || len(items) == 0 || surface.Rows()[0] != string(items[0].Key) {
		b.Fatal("scroll did not materialize and draw the visible rows")
	}
}
