package text_test

import (
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
)

func TestWrapLimitReturnsAnExactPrefix(t *testing.T) {
	for _, line := range []text.Line{
		nil,
		{{Text: "\x00\x1b"}},
		{{Text: "a \t  "}},
		{{Text: "界界 \t界"}},
		{{Text: "\t \t", Style: grid.Style{Attr: grid.Italic}}, {Text: "one two three", Link: "https://example.test"}},
		{{Text: "hello 🇦\x00🇧"}, {Text: "🇨", BreakBefore: true}},
		{{Text: "abc de\x00🏽fg hijkl"}},
	} {
		for _, width := range []int{-1, 0, 1, 3, 8, 40, math.MaxInt} {
			full := line.Wrap(width)
			for _, limit := range []int{-1, 0, 1, 2, len(full) - 1, len(full), math.MaxInt} {
				want := full
				if limit > 0 && limit < len(full) {
					want = full[:limit]
				}
				rows, hidden := line.WrapLimit(width, limit)
				if hidden != (len(want) < len(full)) || !reflect.DeepEqual(rows, want) {
					t.Fatalf("%q at %d columns, limit %d: got %+v (hidden %t), full %+v", line, width, limit, rows, hidden, full)
				}
			}
		}
	}
}

func TestWrappingRetainsOnlyVisibleBlanksAndTheGapBeforeAWord(t *testing.T) {
	const tabs = 4096
	style := grid.Style{Attr: grid.Bold}
	separator := strings.Repeat("\t", tabs) + "\x1b"
	line := text.Line{{Text: "a"}, {Text: separator, Style: style}, {Text: "b", Link: "https://example.test"}}
	rows := line.Wrap(3)
	trailing := line[:2].Wrap(3)
	blank := line[1:2].Wrap(3)
	if len(rows) != 2 || rows[0].Line.String() != "a" || rows[0].To != 1 || !rows[1].Joined ||
		rows[1].Gap != strings.Repeat(" ", tabs*text.TabStop-1) || rows[1].Column != tabs*text.TabStop ||
		rows[1].From != 1+len(separator) || rows[1].To != line.ByteLen() || !slices.Equal(rows[1].Line, line[2:]) {
		t.Fatal("the word after a long separator lost its gap, coordinates or link")
	}
	if len(trailing) != 1 || trailing[0].Line.String() != "a  " || trailing[0].Line[1].Style != style ||
		len(blank) != 1 || blank[0].Line.String() != "   " || blank[0].Line[0].Style != style {
		t.Fatal("trailing spaces should keep the style and occupy only the available columns")
	}
}
