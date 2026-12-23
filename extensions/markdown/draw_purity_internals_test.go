package markdown

import (
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/uitest/drawtest"
)

func TestLayoutAndDrawAreObservationallyPure(t *testing.T) {
	drawtest.RunPackage(t, markdownDrawPurityCases())
}

// blockMeaning is one block reduced to values that cannot alias the document.
type blockMeaning struct {
	text     string
	table    string
	marker   string
	rail     string
	indent   int
	rule     text.Span
	gap      bool
	children []blockMeaning
}

type docMeaning struct{ blocks []blockMeaning }

// meaningOfDoc projects a document's semantic state into values of its own.
//
// A shallow copy would share child storage, so a Draw that changed a
// block in place would compare equal to itself and prove nothing. Rendering the
// meaning into fresh strings removes that possibility.
func meaningOfDoc(doc *Snapshot) docMeaning {
	meaning := docMeaning{}
	for _, block := range doc.Blocks() {
		var body strings.Builder
		for _, line := range block.lines() {
			body.WriteString(line.String())
			body.WriteByte('\n')
		}
		var tableBody strings.Builder
		if table := block.table(); table != nil {
			for _, tableRow := range table.rows {
				for _, cell := range tableRow {
					tableBody.WriteString(cell.String())
					tableBody.WriteByte('\t')
				}
				tableBody.WriteByte('\n')
			}
		}
		var rule text.Span
		if glyph := block.rule(); glyph != nil {
			rule = *glyph
		}
		value := blockMeaning{
			text:   body.String(),
			table:  tableBody.String(),
			rail:   markText(block.prefix.rails),
			indent: block.prefix.indent,
			rule:   rule,
			gap:    block.blankBefore,
		}
		if item := block.item(); item != nil {
			value.marker = markText(item.marker)
			value.rail = markText(item.prefix.rails)
			value.indent = item.prefix.indent
			value.children = meaningOfDoc(item.body).blocks
		}
		meaning.blocks = append(meaning.blocks, value)
	}
	return meaning
}

func markText(mark *prefixMark) string {
	var out strings.Builder
	for ; mark != nil; mark = mark.next {
		out.WriteString(mark.span.Text)
	}
	return out.String()
}

func plain(s string) text.Line { return text.Of(s, grid.Style{}) }

func markdownDrawPurityCases() []drawtest.Case {
	block := Block{body: textBody{plain("passive block")}}
	cases := []drawtest.Case{{
		Name: "Block", Width: 14, Height: 2, Draw: block.Draw, Measure: block.HeightForWidth,
	}}

	// One document carrying every shape Draw computes from a width rather than reads
	// from a block: wrapping, a marker, a rail, an indent, and a rule stretched to
	// the room it is drawn in. The view is shorter than the wrapped rows, so drawing
	// also stops part way through — the path that would tempt an implementation to
	// trim the memo it just built.
	item := &listItem{
		body: &Snapshot{blocks: sequenceOf(Block{
			body:   textBody{plain("an item long enough to wrap twice over")},
			prefix: blockPrefix{indent: 2},
		})},
		prefix: blockPrefix{indent: 2},
		marker: &prefixMark{span: text.Span{Text: "- "}},
	}
	prepared := &Snapshot{blocks: sequenceOf(
		Block{body: textBody{plain("a heading")}},
		Block{body: item, blankBefore: true},
		Block{
			body:   textBody{plain("a quotation that also wraps")},
			prefix: blockPrefix{indent: 2, rails: &prefixMark{span: text.Span{Text: "| "}}}, blankBefore: true,
		},
		Block{body: ruleBody{glyph: text.Span{Text: "-"}}, blankBefore: true},
		Block{
			body: &table{
				rows: [][]text.Line{
					{plain("name"), plain("description")},
					{plain("one"), plain("a value long enough to wrap")},
				},
				aligns: []layout.Align{layout.Start, layout.Start}, separator: plain(" | "), divider: plain("-"),
			},
			blankBefore: true,
		},
		Block{body: textBody{plain("after the rule")}, blankBefore: true},
	)}
	projection := prepared.arrange(14)
	return append(cases, drawtest.Case{
		Name: "*Snapshot", Width: 14, Height: 6,
		Draw: prepared.Draw, Measure: prepared.HeightForWidth,
		State: func() any { return meaningOfDoc(prepared) },
	}, drawtest.Case{
		Name: "*documentLayout", Width: 14, Height: 6,
		Draw: projection.Draw, Measure: projection.HeightForWidth,
		State: func() any {
			return struct {
				meaning       docMeaning
				width, height int
			}{meaningOfDoc(prepared), projection.width, projection.height}
		},
	})
}
