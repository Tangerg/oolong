package markdown

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"testing"
	"unsafe"
	"weak"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
)

func TestWrappingReleasesRowsRemovedFromTheDocument(t *testing.T) {
	doc := &Snapshot{}
	doc.layout.Store(&documentLayout{width: 8, places: sequenceOf(placedBlock{layout: blockLayout{body: wrappedRows{{Line: text.Of("old", grid.Style{})}}, height: 1}})})
	if doc.arrange(10).places.len() != 0 {
		t.Fatal("removed block still retained")
	}
}

func TestRenderOwnsLookGlyphsAndHighlighterResults(t *testing.T) {
	source := strings.Repeat("discarded", 1<<12) + "kept"
	glyph := source[len(source)-len("kept"):]
	provided := []text.Line{text.Of(glyph, grid.Style{})}
	look := Look{Glyphs: Glyphs{Divider: glyph}}
	look.RenderCode = func(context.Context, string, string) (grid.Drawable, error) {
		return text.NewBlock(text.BlockConfig{Lines: provided}), nil
	}

	rule := mustRender(t, "---", look).blocks.at(0).rule()
	code := mustRender(t, "```go\nx\n```", look)
	provided[0][0].Text = "changed"
	if got := rule.Text; got != "kept" {
		t.Fatalf("rule glyph = %q, want owned kept", got)
	}
	if got := code.Rows(20)[0].Content.String(); got != "kept" {
		t.Fatalf("highlighted code = %q after callback storage changed, want owned kept", got)
	}

	// The highlighter's block owns its lines; text.NewBlock proves that release.
	// The rule glyph is Markdown's own storage, so it is checked where it is held.
	sourceStart := uintptr(unsafe.Pointer(unsafe.StringData(source))) //nolint:gosec // Test compares allocation identity and never dereferences the address.
	at := uintptr(unsafe.Pointer(unsafe.StringData(rule.Text)))       //nolint:gosec // Test compares allocation identity and never dereferences the address.
	if at >= sourceStart && at < sourceStart+uintptr(len(source)) {
		t.Error("the rule glyph still shares the caller's source allocation")
	}
}

func TestNestedListItemsOwnMarkersAndShareQuotationRails(t *testing.T) {
	const depth = 32
	indent := strings.Repeat("  ", depth)
	source := strings.Repeat("- ", depth) + "> first\n" + indent + ">\n" +
		indent + "> again\n" + indent + ">\n" + indent + "> - child\n" + indent + "> - next"
	blocks := mustRender(t, source, Look{Glyphs: Glyphs{Bullet: "-", Bar: "|"}}).Blocks()
	for level := range depth {
		if len(blocks) != 1 {
			t.Fatalf("level %d has %d blocks, want one nested item", level, len(blocks))
		}
		item := blocks[0].item()
		if item == nil || item.marker == nil || item.marker.next != nil {
			t.Fatalf("level %d does not own exactly its marker", level)
		}
		blocks = item.body.Blocks()
	}
	if len(blocks) != 4 || blocks[0].prefix.rails == nil {
		t.Fatalf("expected four quoted blocks, got %d", len(blocks))
	}
	for i, block := range blocks {
		prefix := block.prefix
		if item := block.item(); item != nil {
			prefix = item.prefix
			if item.marker == nil || item.marker.next != nil {
				t.Fatalf("quoted item %d retained another item's marker", i)
			}
		}
		if prefix.rails != blocks[0].prefix.rails {
			t.Fatalf("block %d copied the enclosing quotation", i)
		}
	}
}

func TestSettledPrefixReleasesSupersededExtensionErrors(t *testing.T) {
	type diagnostic struct{ error }
	var dropped weak.Pointer[diagnostic]
	const source = "~~~code\nshort"
	render := Look{RenderCode: func(_ context.Context, _, body string) (grid.Drawable, error) {
		if body == "short" {
			err := &diagnostic{error: errors.New("unfinished")}
			dropped = weak.Make(err)
			return nil, err
		}
		return nil, ErrUnhandled
	}}.Incremental()

	current := func() *Snapshot {
		previous, err := render(t.Context(), source, nil)
		if previous == nil || err == nil || !errors.Is(err, dropped.Value()) {
			t.Fatalf("provisional result: %v", err)
		}
		next, err := render(t.Context(), source+"er\n~~~\n", previous)
		if err != nil || next == nil {
			t.Fatalf("revised result: %v", err)
		}
		return next
	}()
	runtime.GC()
	if dropped.Value() != nil {
		t.Fatal("revised snapshot kept a superseded extension error alive")
	}
	runtime.KeepAlive(current)
}
