package kit_test

import (
	"reflect"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

// The caller owns the rows it asked for, so a producer must not hand out spans
// that it reads again.
func TestProjectedRowsBelongToTheirCaller(t *testing.T) {
	line := text.Of("start", grid.Style{})
	paragraph := kit.NewParagraph("one two three", grid.Style{})
	split := kit.Split{Start: line, End: text.Of("end", grid.Style{})}
	for name, producer := range map[string]text.Projector{
		"block":      text.NewBlock(text.BlockConfig{Lines: []text.Line{line}}),
		"code":       kit.NewCode([]text.Line{line}),
		"disclosure": kit.Disclosure{Summary: split, Details: paragraph, Open: true},
		"entry":      kit.Entry{Label: "label", Body: paragraph},
		"framed":     kit.Framed{Body: split},
		"label":      kit.Label{Text: "label"},
		"paragraph":  paragraph,
		"split":      split,
		"split cut":  kit.Split{Start: line, End: text.Of("a wide end", grid.Style{})},
		"stack":      kit.Stack{split, paragraph},
	} {
		const width = 9
		want := text.CloneRows(producer.Rows(width))
		for _, row := range producer.Rows(width) {
			clear(row.Content)
		}
		if got := producer.Rows(width); !reflect.DeepEqual(got, want) {
			t.Errorf("%s projects %+v after its caller edited earlier rows, want %+v", name, got, want)
		}
	}
}
