package markdown

import (
	"bytes"
	"fmt"
	"slices"
	"sync"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	gparser "github.com/yuin/goldmark/parser"
	gtext "github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

const (
	maxBlockNesting = 256
	// Math must claim its opening delimiter before Goldmark's paragraph parser.
	mathBlockPriority = 650
)

// ErrBlockNestingLimit reports excessive block nesting in the source being parsed.
var ErrBlockNestingLimit = fmt.Errorf("markdown: more than %d simultaneously open blocks", maxBlockNesting)

type blockNestingExceeded struct{}

// Goldmark can split one paragraph into definitions, text and a table.
// Only openings observed before those transformations are parse boundaries.
type blockContext struct {
	gparser.Context
	reader gtext.Reader
	starts []int
	prior  referenceSet
}

// Goldmark has already selected the first definition of each label. Its
// references point into the AST, so only their values may outlive the parse.
type referenceSet map[string]gparser.Reference

func detachReferences(refs []gparser.Reference) referenceSet {
	resolved := make(referenceSet, len(refs))
	for _, ref := range refs {
		key := util.ToLinkReference(ref.Label())
		resolved[key] = gparser.NewReference(bytes.Clone(ref.Label()), bytes.Clone(ref.Destination()), bytes.Clone(ref.Title()))
	}
	return resolved
}

// Resolve settled labels without registering all of them on every append.
func (c *blockContext) Reference(label string) (gparser.Reference, bool) {
	if ref, ok := c.prior[label]; ok {
		return ref, true
	}
	return c.Context.Reference(label)
}

func (c *blockContext) SetOpenedBlocks(blocks []gparser.Block) {
	if len(blocks) > maxBlockNesting {
		panic(blockNestingExceeded{})
	}
	if n := len(blocks); n > len(c.OpenedBlocks()) {
		node := blocks[n-1].Node
		// A tab after a quotation marker contributes virtual padding.
		// Goldmark can count it as bytes past this line. Anchor the
		// opening on the actual line while the reader still knows it.
		if _, line := c.reader.Position(); node.Pos() >= line.Stop {
			node.SetPos(line.Stop - 1)
		}
		at := node.Pos()
		if at >= 0 && (len(c.starts) == 0 || at > c.starts[len(c.starts)-1]) {
			c.starts = append(c.starts, at)
		}
	}
	c.Context.SetOpenedBlocks(blocks)
}

func (c *blockContext) opening(node ast.Node) int {
	i, found := slices.BinarySearch(c.starts, node.Pos())
	if !found {
		i--
	}
	if i < 0 {
		return -1
	}
	return c.starts[i]
}

func (c *blockContext) parse(source []byte) (root ast.Node, err error) {
	// Goldmark exposes each opened block but no error return; only this private
	// unwind crosses its callback stack, before parsing another nesting level.
	defer func() {
		switch failure := recover().(type) {
		case nil:
		case blockNestingExceeded:
			err = ErrBlockNestingLimit
		default:
			panic(failure)
		}
	}()
	c.reader = gtext.NewReader(source)
	return parser().Parse(c.reader, gparser.WithContext(c)), nil
}

// Each parse has its own context, so one lazily initialized parser can safely
// serve full-source snapshots without rebuilding extension priorities per chunk.
var parser = sync.OnceValue(func() gparser.Parser {
	return goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithParserOptions(gparser.WithBlockParsers(
			util.Prioritized(&mathBlockParser{}, mathBlockPriority),
		)),
	).Parser()
})
