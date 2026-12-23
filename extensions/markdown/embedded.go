package markdown

import (
	"errors"

	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/persistent"
)

// Embedded returns what extensions have drawn, in source order and including lists. The
// drawables are shared and must not be changed.
func (d *Snapshot) Embedded() []grid.Drawable {
	var children []grid.Drawable
	d.visitEmbedded(func(child grid.Drawable) { children = append(children, child) })
	return children
}

func (d *Snapshot) visitEmbedded(visit func(grid.Drawable)) {
	if d == nil {
		return
	}
	for _, b := range d.blocks.From(0) {
		switch body := b.body.(type) {
		case embeddedBody:
			visit(body.child)
		case *listItem:
			body.body.visitEmbedded(visit)
		}
	}
}

// WithEmbedded returns a copy of the document with other drawables, one non-nil drawable
// for each of [Snapshot.Embedded]. Pass the original and not the copy to an
// [IncrementalRenderer], which can keep nothing of the copy.
func (d *Snapshot) WithEmbedded(children []grid.Drawable) (*Snapshot, error) {
	at := 0
	next, err := d.replaceEmbedded(func() (grid.Drawable, error) {
		if at >= len(children) {
			return nil, errors.New("markdown: missing embedded drawable")
		}
		child := children[at]
		at++
		if grid.IsNilDrawable(child) {
			return nil, content.ErrInvalidResult
		}
		return child, nil
	})
	if err != nil {
		return nil, err
	}
	if at != len(children) {
		return nil, errors.New("markdown: excess embedded drawables")
	}
	return next, nil
}

// The recursion is bounded, because the parser limits the nesting.
func (d *Snapshot) replaceEmbedded(next func() (grid.Drawable, error)) (*Snapshot, error) {
	if d == nil {
		return &Snapshot{}, nil
	}
	var blocks persistent.Builder[Block]
	for _, b := range d.blocks.From(0) {
		switch body := b.body.(type) {
		case embeddedBody:
			child, err := next()
			if err != nil {
				return nil, err
			}
			b.body = embeddedBody{child: child}
		case *listItem:
			children, err := body.body.replaceEmbedded(next)
			if err != nil {
				return nil, err
			}
			b.body = &listItem{body: children, prefix: body.prefix, marker: body.marker}
		}
		blocks.Append(b)
	}
	return &Snapshot{blocks: blocks.Sequence()}, nil
}
