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
	// mathBlockPriority comes before Goldmark's paragraph parser, which would take the
	// opening line.
	mathBlockPriority = 650
)

var ErrBlockNestingLimit = fmt.Errorf("markdown: more than %d simultaneously open blocks", maxBlockNesting)

type blockNestingExceeded struct{}

// blockContext records where blocks open. Goldmark splits a paragraph into definitions,
// text and a table only later, and a parse cannot resume between those.
type blockContext struct {
	gparser.Context
	reader gtext.Reader
	starts []int
	prior  referenceSet
}

// referenceSet has copies of the link definitions. Goldmark's own point into the syntax
// tree and would keep it in memory.
type referenceSet map[string]gparser.Reference

func detachReferences(refs []gparser.Reference) referenceSet {
	resolved := make(referenceSet, len(refs))
	for _, ref := range refs {
		key := util.ToLinkReference(ref.Label())
		resolved[key] = gparser.NewReference(bytes.Clone(ref.Label()), bytes.Clone(ref.Destination()), bytes.Clone(ref.Title()))
	}
	return resolved
}

// Reference also finds the definitions of earlier renders, without registering all of them
// again.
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
		// After a quotation marker Goldmark can count the padding of a tab as bytes. The
		// position is then past the line.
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
	// Goldmark's callbacks cannot return an error, so exceeding the nesting limit unwinds
	// with a panic.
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

// parser is shared, because all state of a parse is in its context.
var parser = sync.OnceValue(func() gparser.Parser {
	return goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithParserOptions(gparser.WithBlockParsers(
			util.Prioritized(&mathBlockParser{}, mathBlockPriority),
		)),
	).Parser()
})
