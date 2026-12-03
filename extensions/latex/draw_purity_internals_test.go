package latex

import (
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/layout"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/uitest/drawtest"
)

func TestFormulaMeasurementAndDrawingAreObservationallyPure(t *testing.T) {
	formula := Render(`x = \frac{-b \pm \sqrt{b^2 - 4ac}}{2a}`, Look{})
	drawtest.RunPackage(t, []drawtest.Case{{
		Name: "*Formula", Width: 24, Height: 8,
		Draw: formula.Draw, Measure: formula.HeightForWidth,
		State: func() any { return formulaMeaningOf(formula) },
	}})
}

type formulaMeaning struct {
	source   string
	align    layout.Align
	ellipsis string
	lines    []text.Line
	width    int
	err      string
}

func formulaMeaningOf(formula *Formula) formulaMeaning {
	err := ""
	if formula.err != nil {
		err = formula.err.Error()
	}
	return formulaMeaning{
		source: strings.Clone(formula.source), align: formula.align, ellipsis: strings.Clone(formula.ellipsis),
		lines: text.CloneLines(formula.lines), width: formula.width, err: err,
	}
}
