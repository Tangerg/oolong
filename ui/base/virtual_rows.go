package base

import (
	"errors"
	"math"

	"github.com/Tangerg/oolong/ui/core/layout"
)

// A node covers a fixed interval of source indices at one revision and width.
// A missing subtree consists entirely of estimated heights. Measured nodes are
// immutable so a refused resolve can discard its root, including after Build.
type virtualRows struct {
	left, right *virtualRows
	rows, known int
}

func (n *virtualRows) extent(estimated int) int {
	if n == nil {
		return estimated
	}
	return n.rows
}

func (n *virtualRows) count() int {
	if n == nil {
		return 0
	}
	return n.known
}

type virtualMeasure struct {
	cfg       *VirtualConfig
	keys      []ItemKey
	width     int
	remaining int
	from, end int
	items     []VirtualItem
}

func (m *virtualMeasure) resolve(rows *virtualRows, height, offset int) (VirtualRange, *virtualRows, error) {
	count := len(m.keys)
	if count > math.MaxInt/m.cfg.EstimatedHeight {
		return VirtualRange{}, nil, ErrVirtualLimit
	}
	estimate := count * m.cfg.EstimatedHeight
	clamp := func(total int) int { return min(max(offset, 0), max(total-height, 0)) }
	at := clamp(rows.extent(estimate))
	for {
		m.from = max(at-m.cfg.Overscan, 0)
		m.end = layout.Sum(at, height, m.cfg.Overscan)
		m.items = m.items[:0]
		var err error
		rows, err = m.visit(rows, 0, count, 0)
		if err != nil {
			return VirtualRange{}, nil, err
		}
		total := rows.extent(estimate)
		if next := clamp(total); next != at {
			// Resolving the end of the document can move a clamped viewport.
			at = next
			continue
		}
		return VirtualRange{Items: m.items, Offset: at, Total: total, Exact: rows.count() == count}, rows, nil
	}
}

// visit skips intervals outside the viewport by their row totals. Measuring
// the left half establishes the right half's actual top in this same walk.
func (m *virtualMeasure) visit(node *virtualRows, lo, hi, top int) (*virtualRows, error) {
	extent := node.extent((hi - lo) * m.cfg.EstimatedHeight)
	if top >= m.end || extent <= m.from-top || m.from == m.end || extent == 0 {
		return node, nil
	}
	if hi-lo == 1 {
		return m.item(node, lo, top)
	}
	mid := lo + (hi-lo)/2
	var left, right *virtualRows
	if node != nil {
		left, right = node.left, node.right
	}
	left, err := m.visit(left, lo, mid, top)
	if err != nil {
		return nil, err
	}
	before := left.extent((mid - lo) * m.cfg.EstimatedHeight)
	right, err = m.visit(right, mid, hi, layout.Sum(top, before))
	if err != nil {
		return nil, err
	}
	if node != nil && left == node.left && right == node.right {
		return node, nil
	}
	after := right.extent((hi - mid) * m.cfg.EstimatedHeight)
	if after > math.MaxInt-before {
		return nil, ErrVirtualLimit
	}
	return &virtualRows{left: left, right: right, rows: before + after, known: left.count() + right.count()}, nil
}

func (m *virtualMeasure) item(node *virtualRows, index, top int) (*virtualRows, error) {
	if node == nil {
		if m.remaining == 0 {
			return nil, ErrVirtualLimit
		}
		height := m.cfg.Source.Measure(index, m.width)
		if height < 0 {
			return nil, errors.New("base: negative virtual item height")
		}
		m.remaining--
		node = &virtualRows{rows: height, known: 1}
	}
	if node.rows > 0 && node.rows > m.from-top {
		m.items = append(m.items, VirtualItem{Key: m.keys[index], Index: index, Top: top, Height: node.rows})
	}
	return node, nil
}
