package markdown

import (
	"context"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/persistent"
	"github.com/Tangerg/oolong/ui/core/text"
)

// listItem has its own marker, because its first child can be an extension that takes no
// rows.
type listItem struct {
	body   *Snapshot
	prefix blockPrefix
	marker *prefixMark
}

func (i *listItem) layout(ctx context.Context, width int, _ placedBody) (placedBody, int, error) {
	body, err := i.body.prepareLayout(ctx, width)
	if err != nil {
		return nil, 0, err
	}
	return &listItemLayout{
		body: body, marker: i.marker, rails: i.prefix.rails,
		inset: min(i.prefix.indent, width-1),
	}, 0, nil
}

// listItemLayout keeps the layout of its children, because the snapshot of the item can
// replace its own with one for another width.
type listItemLayout struct {
	body          *documentLayout
	marker, rails *prefixMark
	inset         int
}

func (l *listItemLayout) height() int { return max(1, l.body.height) }

func (l *listItemLayout) draw(view grid.View) {
	if view.Empty() {
		return
	}
	l.body.Draw(view)
	inset := view.Sub(grid.Area(0, 0, l.inset, 1))
	if l.body.height == 0 {
		l.rails.draw(inset, 0)
	}
	l.marker.draw(inset, 0)
}

// project ignores left, because the children already have the indent of the item.
func (l *listItemLayout) project(ctx context.Context, from, _ int, rows *persistent.Builder[text.Row]) error {
	children, err := l.body.prepareRows(ctx)
	if err != nil {
		return err
	}
	if children.Len() == 0 {
		rows.Append(text.Row{Offset: l.inset})
		return nil
	}
	for _, row := range children.From(from) {
		rows.Append(row)
	}
	return nil
}
