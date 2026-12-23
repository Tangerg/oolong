package markdown

import (
	"context"
	"slices"
	"strings"

	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
)

// Format is the name of Markdown in a [content.Registry].
const Format content.Format = "markdown"

// IncrementalRenderer renders source like [Render]. The earlier snapshot may be nil.
type IncrementalRenderer func(context.Context, string, *Snapshot) (*Snapshot, error)

// Incremental returns a renderer for a document that grows. If source continues that of the
// earlier snapshot, the finished blocks keep their layout and only the rest is rendered.
// The cost then depends on the last block, and for an open fence on its new lines, but not
// on the length of the document. A new link definition, or a change in the numbers or the
// spacing of an open list, renders everything again. Later changes of look have no effect.
func (look Look) Incremental() IncrementalRenderer {
	frozen := cloneLook(look)
	return func(ctx context.Context, source string, earlier *Snapshot) (*Snapshot, error) {
		return render(ctx, source, &frozen, earlier)
	}
}

// Renderer is [Look.Incremental] for a [content.Registry].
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
