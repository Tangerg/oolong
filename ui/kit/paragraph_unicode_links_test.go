package kit_test

import (
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/link"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/kit"
)

func TestParagraphPaintingAndHitTestingShareEveryLinkRange(t *testing.T) {
	const first, second = "https://a.test", "https://b.test"
	p := kit.NewParagraph(first+" gap "+second, grid.Style{})
	p.Indent = 1
	p.SetLinks(kit.LinkConfig{Enabled: true})
	for _, width := range []int{7, 48} {
		height := p.HeightForWidth(width)
		surface := grid.NewSurface(width, height)
		p.Draw(surface.View())
		linked := map[string]int{}
		for y := range height {
			for x := range width {
				cell := gridtest.CellAt(surface.View(), x, y)
				destination, ok := p.LinkAt(x, y, width)
				if ok != (cell.Link != "") || destination.Target != cell.Link {
					t.Fatalf("width %d cell (%d,%d) paints %q and hits %+v", width, x, y, cell.Link, destination)
				}
				if ok {
					linked[destination.Target]++
				}
			}
		}
		if len(linked) != 2 || linked[first] != len(first) || linked[second] != len(second) {
			t.Fatalf("width %d linked columns = %v", width, linked)
		}
	}
}

func TestParagraphKeepsAUnicodeFileIdentityAcrossWrapping(t *testing.T) {
	const target = "/tmp/目录/报告.go"
	const source = target + ":42"
	const hyperlink = "file:///tmp/%E7%9B%AE%E5%BD%95/%E6%8A%A5%E5%91%8A.go"
	paragraph := kit.NewParagraph(source, grid.Style{})
	paragraph.SetLinks(kit.LinkConfig{Enabled: true, Exists: func(path string) bool {
		t.Fatalf("absolute path caused a filesystem lookup for %q", path)
		return false
	}})
	for _, width := range []int{8, 40} {
		height := paragraph.HeightForWidth(width)
		surface := grid.NewSurface(width, height)
		paragraph.Draw(surface.View())
		linked := 0
		for y := range height {
			for x := range width {
				destination, ok := paragraph.LinkAt(x, y, width)
				cell := gridtest.CellAt(surface.View(), x, y)
				if !ok {
					if cell.Link != "" {
						t.Fatalf("unaddressable hyperlink at (%d,%d): %q", x, y, cell.Link)
					}
					continue
				}
				linked++
				if destination.Kind != link.File || destination.Target != target || destination.Line != 42 || destination.Text(source) != source || cell.Link != hyperlink {
					t.Fatalf("width=%d at (%d,%d): destination=%+v hyperlink=%q", width, x, y, destination, cell.Link)
				}
			}
		}
		if linked == 0 {
			t.Fatalf("width=%d lost every file link", width)
		}
	}
}

func TestParagraphLinkFollowsTheVisiblePartOfAWrappedTab(t *testing.T) {
	const target = "/a.c"
	p := kit.NewParagraph("\t"+target, grid.Style{})
	p.SetLinks(kit.LinkConfig{Enabled: true})
	const width = 6
	surface := grid.NewSurface(width, p.HeightForWidth(width))
	p.Draw(surface.View())
	for x := range width {
		cell := gridtest.CellAt(surface.View(), x, 1)
		got, ok := p.LinkAt(x, 1, width)
		if x < 2 {
			if ok || cell.Link != "" {
				t.Errorf("tab cell %d claimed link %q, hit %+v", x, cell.Link, got)
			}
		} else if !ok || got.Target != target || cell.Link != "file:///a.c" {
			t.Errorf("visible %q at x=%d, painted %q, hit %+v", cell.Content(), x, cell.Link, got)
		}
	}
}
