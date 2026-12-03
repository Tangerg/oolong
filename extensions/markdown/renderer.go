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

// Renderer captures this look for repeated whole-document preparation.
// Each result owns its immutable blocks and width cache. Blocks are rendered
// on the caller's goroutine and can be laid out later with Snapshot.PrepareWidth.
func (look Look) Renderer() content.Renderer {
	look = cloneLook(look)
	return func(ctx context.Context, source string) (grid.Drawable, error) {
		snapshot, err := render(ctx, source, look)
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
