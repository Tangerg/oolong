package markdown

import (
	"context"
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
)

// Format is the label a content.Registry binds to a Markdown renderer.
const Format content.Format = "markdown"

// IncrementalRenderer prepares snapshots with one frozen look. The earlier
// snapshot may be nil. An extension error can accompany a readable result.
type IncrementalRenderer func(context.Context, string, *Snapshot) (*Snapshot, error)

// Incremental captures this look for repeated preparation. Each result owns its
// immutable blocks and width cache. Blocks are rendered on the caller's goroutine
// and can be laid out later with Snapshot.PrepareWidth.
//
// Given a Snapshot it returned for a source the new one extends, it keeps the
// blocks that source had settled and renders only the rest, carrying the earlier
// layout forward at the width it was prepared at. A streamed document therefore
// costs about its last block per revision instead of its whole length, a fence
// still open about its newest lines, and a top-level list or quotation about its
// last item or block. A paragraph split into a table or definitions stays
// together. Later blocks can use settled definitions. A definition in the
// new input or a change to a continued list's shape requires a full parse.
func (look Look) Incremental() IncrementalRenderer {
	frozen := cloneLook(look)
	return func(ctx context.Context, source string, earlier *Snapshot) (*Snapshot, error) {
		return render(ctx, source, &frozen, earlier)
	}
}

// Renderer prepares Markdown for a content registry or stream document.
func (look Look) Renderer() content.Renderer {
	prepare := look.Incremental()
	return func(ctx context.Context, source string, earlier grid.Drawable) (grid.Drawable, error) {
		previous, _ := earlier.(*Snapshot)
		snapshot, err := prepare(ctx, source, previous)
		if snapshot == nil {
			return nil, err
		}
		return snapshot, err
	}
}

func cloneLook(look Look) Look {
	look.Headings = slices.Clone(look.Headings)
	look.Glyphs.Bullet = strings.Clone(look.Glyphs.Bullet)
	look.Glyphs.Bar = strings.Clone(look.Glyphs.Bar)
	look.Glyphs.Divider = strings.Clone(look.Glyphs.Divider)
	look.Glyphs.Checked = strings.Clone(look.Glyphs.Checked)
	look.Glyphs.Unchecked = strings.Clone(look.Glyphs.Unchecked)
	return look
}
