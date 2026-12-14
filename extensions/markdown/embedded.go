package markdown

import (
	"errors"

	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
)

// Embedded returns the extension drawables in source order, including inside
// lists. The slice is detached. The drawables are shared and must stay immutable.
func (d *Snapshot) Embedded() []grid.Drawable {
	var children []grid.Drawable
	d.visitEmbedded(func(child grid.Drawable) { children = append(children, child) })
	return children
}

func (d *Snapshot) visitEmbedded(visit func(grid.Drawable)) {
	if d == nil {
		return
	}
	for _, b := range d.blocks.from(0) {
		switch body := b.body.(type) {
		case embeddedBody:
			visit(body.child)
		case *listItem:
			body.body.visitEmbedded(visit)
		}
	}
}

// WithEmbedded builds a presentation of the same document with one non-nil
// replacement per Embedded occurrence. It never parses or invokes a renderer.
// Keep the source snapshot as input to incremental rendering. The returned
// presentation has independent geometry and carries no source continuation.
func (d *Snapshot) WithEmbedded(children []grid.Drawable) (*Snapshot, error) {
	next := &Snapshot{}
	at := 0
	err := d.replaceEmbedded(next, func() (grid.Drawable, error) {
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

// The parser bounds list depth. Rebuild each enclosing item so no prepared
// layout or incremental prefix can point back to a replaced child.
func (d *Snapshot) replaceEmbedded(dst *Snapshot, next func() (grid.Drawable, error)) error {
	if d == nil {
		return nil
	}
	dst.blocks = sequenceFor[Block](d.blocks.len())
	for _, block := range d.blocks.from(0) {
		b := *block
		switch body := b.body.(type) {
		case embeddedBody:
			child, err := next()
			if err != nil {
				return err
			}
			b.body = embeddedBody{child: child}
		case *listItem:
			item := &listItem{prefix: body.prefix, marker: body.marker}
			if err := body.body.replaceEmbedded(&item.body, next); err != nil {
				return err
			}
			b.body = item
		}
		dst.blocks.push(b)
	}
	return nil
}
