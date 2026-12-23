package base

import (
	"cmp"
	"errors"
	"image"
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/internal/identity"
)

// After one of these errors the window and its measurements are unchanged.
var (
	ErrVirtualLimit         = errors.New("base: virtual window resource budget exhausted")
	ErrVirtualSourceChanged = errors.New("base: virtual source changed during resolution")
)

// ItemKey identifies an item when the source is reordered.
type ItemKey string

// VirtualSource is the data of a [VirtualWindow]. Revision must change whenever the keys,
// their order or a height at the same width changes. Measure must be pure.
type VirtualSource interface {
	Revision() uint64
	Len() int
	Key(index int) ItemKey
	Measure(index, width int) int
}

// VirtualConfig describes a window. Measured heights are kept until the revision or the
// width changes. MaxItems and MaxKeyBytes limit the source, and MaxMeasurementsPerResolve
// limits the calls of Measure in one Resolve. Zero limits mean 100,000 items, 4 MiB of keys
// and 512 measurements. Build is called only for items in the window.
type VirtualConfig struct {
	Source                    VirtualSource
	Build                     func(ItemKey) scene.Element
	EstimatedHeight           int
	Overscan                  int
	MaxItems                  int
	MaxKeyBytes               int
	MaxMeasurementsPerResolve int
}

const (
	defaultVirtualItems                  = 100_000
	defaultVirtualKeyBytes               = 4 << 20
	defaultVirtualMeasurementsPerResolve = 512
)

// VirtualItem is an item in the window, with its rows in the whole list.
type VirtualItem struct {
	Key    ItemKey
	Index  int
	Top    int
	Height int
}

// VirtualRange is the resolved window. Total is an estimate unless Exact is set.
type VirtualRange struct {
	Items    []VirtualItem
	Offset   int
	Total    int
	Exact    bool
	Revision uint64
}

// VirtualWindow mounts only the items of a long list that are in view. Create it with
// [NewVirtualWindow]. Call [VirtualWindow.Resolve] before a frame is drawn, never while
// drawing. A VirtualWindow must not be copied after first use.
type VirtualWindow struct {
	_         identity.NoCopy
	cfg       VirtualConfig
	width     int
	keys      []ItemKey
	heights   *virtualRows
	window    VirtualRange
	group     *scene.Group
	resolving bool
}

// Validate returns an error for settings that [NewVirtualWindow] would panic for.
func (c VirtualConfig) Validate() error {
	if identity.IsNil(c.Source) || c.EstimatedHeight < 0 || c.Overscan < 0 || c.MaxItems < 0 || c.MaxKeyBytes < 0 || c.MaxMeasurementsPerResolve < 0 {
		return errors.New("base: invalid virtual window configuration")
	}
	return nil
}

// NewVirtualWindow panics for a configuration that [VirtualConfig.Validate] rejects.
func NewVirtualWindow(cfg VirtualConfig) *VirtualWindow {
	if err := cfg.Validate(); err != nil {
		panic(err)
	}
	cfg.EstimatedHeight = cmp.Or(cfg.EstimatedHeight, 1)
	cfg.MaxItems = cmp.Or(cfg.MaxItems, defaultVirtualItems)
	cfg.MaxKeyBytes = cmp.Or(cfg.MaxKeyBytes, defaultVirtualKeyBytes)
	cfg.MaxMeasurementsPerResolve = cmp.Or(cfg.MaxMeasurementsPerResolve, defaultVirtualMeasurementsPerResolve)
	v := &VirtualWindow{cfg: cfg}
	v.group = scene.NewGroup(scene.GroupConfig{Layout: func(size scene.Space, children []scene.Item) []image.Rectangle {
		rects := make([]image.Rectangle, len(children))
		for i := range children {
			item := v.window.Items[i]
			rects[i] = image.Rect(0, item.Top-v.window.Offset, size.X, item.Top-v.window.Offset+item.Height)
		}
		return rects
	}})
	return v
}

func (v *VirtualWindow) Element() scene.Element {
	return v.group.Element()
}

// Snapshot returns the window of the last [VirtualWindow.Resolve].
func (v *VirtualWindow) Snapshot() VirtualRange {
	out := v.window
	out.Items = slices.Clone(out.Items)
	return out
}

// Cached returns the number of measured items, including those out of view.
func (v *VirtualWindow) Cached() int {
	return v.heights.count()
}

// Resolve measures and mounts the items for a view of this size and offset. After an error
// nothing has changed. It panics if the source or Build calls it again.
func (v *VirtualWindow) Resolve(width, height, offset int) (VirtualRange, error) {
	if v.resolving {
		panic("base: reentrant virtual window resolution")
	}
	if err := v.group.Element().CheckMutation(); err != nil {
		return VirtualRange{}, err
	}
	if width <= 0 || height < 0 {
		return VirtualRange{}, errors.New("base: invalid virtual viewport")
	}
	v.resolving = true
	defer func() { v.resolving = false }()
	var candidate virtualCandidate
	var err error
	v.Element().ReadOnly(func() { candidate, err = v.prepare(width, height, offset) })
	if err != nil {
		return VirtualRange{}, err
	}
	children, err := v.materialize(candidate.window.Items)
	if err != nil {
		return VirtualRange{}, err
	}
	if !readProjection(v.Element(), func() bool { return v.sameSource(candidate.window.Revision, len(candidate.keys)) }) {
		return VirtualRange{}, ErrVirtualSourceChanged
	}
	err = v.group.Replace(func(_ func()) {
		v.keys, v.heights, v.width, v.window = candidate.keys, candidate.heights, width, candidate.window
	}, scene.GroupItems{Group: v.group, Items: children})
	if err != nil {
		return VirtualRange{}, err
	}
	return v.Snapshot(), nil
}

type virtualCandidate struct {
	keys    []ItemKey
	heights *virtualRows
	window  VirtualRange
}

func (v *VirtualWindow) prepare(width, height, offset int) (virtualCandidate, error) {
	revision, count := v.cfg.Source.Revision(), v.cfg.Source.Len()
	keys, err := v.sourceKeys(revision, count)
	if err != nil {
		return virtualCandidate{}, err
	}
	var heights *virtualRows
	if revision == v.window.Revision && width == v.width {
		heights = v.heights
	}
	measure := virtualMeasure{cfg: &v.cfg, keys: keys, width: width, remaining: v.cfg.MaxMeasurementsPerResolve}
	result, heights, err := measure.resolve(heights, height, offset)
	if err != nil {
		return virtualCandidate{}, err
	}
	result.Revision = revision
	if !v.sameSource(revision, count) {
		return virtualCandidate{}, ErrVirtualSourceChanged
	}
	return virtualCandidate{keys: keys, heights: heights, window: result}, nil
}

func (v *VirtualWindow) sameSource(revision uint64, count int) bool {
	return v.cfg.Source.Revision() == revision && v.cfg.Source.Len() == count
}

func (v *VirtualWindow) sourceKeys(revision uint64, count int) ([]ItemKey, error) {
	if count < 0 || count > v.cfg.MaxItems {
		return nil, ErrVirtualLimit
	}
	if revision == v.window.Revision && v.keys != nil {
		if len(v.keys) != count {
			return nil, ErrVirtualSourceChanged
		}
		return v.keys, nil
	}
	keys := make([]ItemKey, count)
	seen := make(map[ItemKey]bool, count)
	bytes := 0
	for index := range count {
		key := v.cfg.Source.Key(index)
		if key == "" || seen[key] {
			return nil, errors.New("base: empty or duplicate virtual item key")
		}
		if len(key) > v.cfg.MaxKeyBytes-bytes {
			return nil, ErrVirtualLimit
		}
		bytes += len(key)
		seen[key] = true
		keys[index] = ItemKey(strings.Clone(string(key)))
	}
	return keys, nil
}

func (v *VirtualWindow) materialize(items []VirtualItem) ([]scene.Item, error) {
	if v.cfg.Build == nil {
		return nil, nil
	}
	current := v.group.Items()
	mounted := make(map[ItemKey]scene.Element, len(current))
	for _, item := range current {
		mounted[ItemKey(item.Key)] = item.Element
	}
	children := make([]scene.Item, len(items))
	for index, item := range items {
		element := mounted[item.Key]
		if element.IsZero() {
			element = v.cfg.Build(item.Key)
		}
		if element.IsZero() {
			return nil, errors.New("base: virtual item builder returned no element")
		}
		children[index] = scene.Item{Key: string(item.Key), Element: element}
	}
	return children, nil
}
