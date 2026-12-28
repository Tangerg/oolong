package latex_test

import (
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Tangerg/oolong/extensions/latex"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/layout"
)

func TestFallbackRowsAreThePreparedDisplay(t *testing.T) {
	for _, source := range []string{"bad\x1b[31m", "bad\x00", "bad\xff"} {
		f := latex.Render(source, latex.Look{})
		if f.Err() == nil || f.Source() != source {
			t.Fatalf("fallback source=%q, err=%v", f.Source(), f.Err())
		}
		for _, width := range []int{3, 40} {
			drawn := formulaRows(t, f, width)
			rows := f.Rows(width)
			if len(rows) != len(drawn) {
				t.Fatalf("Rows=%d Draw=%d", len(rows), len(drawn))
			}
			for i, row := range rows {
				if got := strings.Repeat(" ", row.Offset) + row.Content.String(); got != drawn[i] {
					t.Fatalf("source=%q width=%d: Rows=%q Draw=%q", source, width, got, drawn[i])
				}
			}
		}
		if line := f.Lines()[0]; strings.ContainsAny(line.String(), "\x1b\x00") || !utf8.ValidString(line.String()) || line.Width() != f.Width() {
			t.Fatalf("unprepared fallback: %+v", line)
		}
	}
}

func BenchmarkRenderBackslashes(b *testing.B) {
	for _, size := range []int{4096, 8192, 16384, 32768, 65536} {
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			source := strings.Repeat(`\`, size)
			b.SetBytes(int64(size))
			b.ReportAllocs()
			for b.Loop() {
				if f := latex.Render(source, latex.Look{}); f.Err() == nil {
					b.Fatal("Render accepted an unknown macro")
				}
			}
		})
	}
}

func formulaRows(t *testing.T, formula *latex.Formula, width int) []string {
	t.Helper()
	height := formula.HeightForWidth(width)
	surface := grid.NewSurface(width, height)
	formula.Draw(surface.View())
	rows := make([]string, height)
	for y := range height {
		var row strings.Builder
		for x := range width {
			cell, ok := surface.CellAt(x, y)
			if !ok || cell.Width() == 0 {
				continue
			}
			if cell.Content() == "" {
				row.WriteByte(' ')
			} else {
				row.WriteString(cell.Content())
			}
		}
		rows[y] = strings.TrimRight(row.String(), " ")
	}
	return rows
}

func TestFormulaUsesOneLayoutForMeasureDrawAndRows(t *testing.T) {
	formula := latex.Render(`x = \frac{a+b}{c}`, latex.Look{})
	if err := formula.Err(); err != nil {
		t.Fatalf("Render: %v", err)
	}

	drawn := formulaRows(t, formula, 40)
	selected := formula.Rows(40)
	if len(drawn) != formula.HeightForWidth(40) || len(selected) != len(drawn) {
		t.Fatalf("measure=%d, drawn=%d, selected=%d", formula.HeightForWidth(40), len(drawn), len(selected))
	}
	for i, row := range selected {
		if got := strings.Repeat(" ", row.Offset) + row.Content.String(); got != drawn[i] {
			t.Fatalf("row %d selection %q != drawing %q", i, got, drawn[i])
		}
	}
	if !slices.Equal(drawn, []string{"     a + b", "x = ───────", "       c"}) {
		t.Fatalf("fraction:\n%s", strings.Join(drawn, "\n"))
	}
}

func TestFormulaRendersSymbolsRootsAndScripts(t *testing.T) {
	formula := latex.Render(`\sqrt{x_1^2 + \alpha} \leq \infty`, latex.Look{})
	if err := formula.Err(); err != nil {
		t.Fatalf("Render: %v", err)
	}
	text := strings.Join(formulaRows(t, formula, 80), "\n")
	for _, want := range []string{"√", "α", "≤", "∞", "1", "2"} {
		if !strings.Contains(text, want) {
			t.Errorf("rendering %q does not contain %q", text, want)
		}
	}
}

func TestScriptsOccupyOnlyTheirOwnRows(t *testing.T) {
	tests := []struct {
		source string
		want   []string
	}{
		{`x^2`, []string{" 2", "x"}},
		{`x_2`, []string{"x", " 2"}},
		{`\frac{x^2}{y}`, []string{"  2", " x", "────", " y"}},
	}
	for _, test := range tests {
		t.Run(test.source, func(t *testing.T) {
			formula := latex.Render(test.source, latex.Look{})
			if err := formula.Err(); err != nil {
				t.Fatalf("Render: %v", err)
			}
			if got := formulaRows(t, formula, 20); !slices.Equal(got, test.want) {
				t.Fatalf("rows = %q, want %q", got, test.want)
			}
		})
	}
}

func TestUnbracedScriptsCanAppearInEitherOrder(t *testing.T) {
	want := []string{" 2", "x", " 1"}
	for _, source := range []string{`x^2_1`, `x_1^2`} {
		formula := latex.Render(source, latex.Look{})
		if err := formula.Err(); err != nil {
			t.Fatalf("Render(%q): %v", source, err)
		}
		if got := formulaRows(t, formula, 20); !slices.Equal(got, want) {
			t.Errorf("Render(%q) = %q, want %q", source, got, want)
		}
	}
}

func TestDuplicateScriptsAreRejectedEvenWhenOneIsEmpty(t *testing.T) {
	for _, source := range []string{`x^{}^2`, `x_{}_2`} {
		if err := latex.Render(source, latex.Look{}).Err(); err == nil {
			t.Errorf("Render(%q).Err is nil", source)
		}
	}
}

func TestLookStylesTextRulesAndFallbackIndependently(t *testing.T) {
	textStyle := grid.Style{Attr: grid.Bold}
	ruleStyle := grid.Style{Attr: grid.Underline}
	errorStyle := grid.Style{Attr: grid.Strike}
	look := latex.Look{Text: textStyle, Rule: ruleStyle, Error: errorStyle}

	lines := latex.Render(`\frac{x}{y}`, look).Lines()
	if len(lines) != 3 || len(lines[0]) < 2 || lines[0][1].Text != "x" || lines[0][1].Style != textStyle {
		t.Fatalf("numerator style = %+v", lines)
	}
	if len(lines[1]) == 0 || lines[1][0].Style != ruleStyle {
		t.Fatalf("rule style = %+v", lines[1])
	}
	fallback := latex.Render(`\frac{`, look).Lines()
	if len(fallback) != 1 || len(fallback[0]) != 1 || fallback[0][0].Style != errorStyle {
		t.Fatalf("fallback style = %+v", fallback)
	}
}

func TestAlignmentIsSharedByDrawingAndRows(t *testing.T) {
	formula := latex.Render("x", latex.Look{Align: layout.End})
	rows := formula.Rows(5)
	if len(rows) != 1 || rows[0].Offset != 4 {
		t.Fatalf("Rows(5) = %+v", rows)
	}
	if got := formulaRows(t, formula, 5); !slices.Equal(got, []string{"    x"}) {
		t.Fatalf("drawing = %q", got)
	}
}

func TestUnsupportedFormulaStaysReadable(t *testing.T) {
	const source = `\frac{`
	formula := latex.Render(source, latex.Look{})
	if formula.Err() == nil {
		t.Fatal("Err is nil for incomplete input")
	}
	if got := formulaRows(t, formula, 40); !slices.Equal(got, []string{source}) {
		t.Fatalf("fallback = %q, want source", got)
	}
	if formula.Source() != source {
		t.Fatalf("Source = %q", formula.Source())
	}
}

func TestHostileSourceCannotReachFormulaLayout(t *testing.T) {
	for _, source := range []string{
		string([]byte{'x', 0}),
		string([]byte{'x', 0xff}),
		strings.Repeat("{", 257) + strings.Repeat("}", 257),
		strings.Repeat("^", 257) + "x",
		"x}",
	} {
		if err := latex.Render(source, latex.Look{}).Err(); err == nil {
			t.Errorf("Render(%q).Err is nil", source)
		}
	}
}

func TestEscapedBracesAreSymbolsRatherThanGroups(t *testing.T) {
	formula := latex.Render(`\{x\}`, latex.Look{})
	if err := formula.Err(); err != nil {
		t.Fatalf("Render: %v", err)
	}
	if got := strings.Join(formulaRows(t, formula, 20), "\n"); got != "{x}" {
		t.Fatalf("braces = %q", got)
	}
}

func TestASCIIContainsOnlyASCII(t *testing.T) {
	formula := latex.Render(`\frac{\alpha_1}{\beta^2} \leq \infty`, latex.Look{Glyphs: latex.ASCII()})
	if err := formula.Err(); err != nil {
		t.Fatalf("Render: %v", err)
	}
	for _, line := range formula.Lines() {
		for _, r := range line.String() {
			if r >= utf8.RuneSelf {
				t.Fatalf("ASCII rendering contains %q in %q", r, line.String())
			}
		}
	}
}

func TestLinesReturnsAnOwnedSnapshot(t *testing.T) {
	formula := latex.Render("x", latex.Look{})
	first := formula.Lines()
	first[0][0].Text = "changed"
	if got := formula.Lines()[0].String(); got != "x" {
		t.Fatalf("formula changed through Lines to %q", got)
	}
}

func TestAnIncompleteEscapeCannotConsumeTheParserDelimiter(t *testing.T) {
	for _, source := range []string{`\`, `x\`, `x^\`} {
		formula := latex.Render(source, latex.Look{})
		rows := formula.Rows(20)
		if formula.Err() == nil || len(rows) != 1 || rows[0].Content.String() != source {
			t.Fatalf("Render(%q) = %v, %v", source, rows, formula.Err())
		}
	}
	if got := rendered(t, `x\$y`); !slices.Equal(got, []string{"x$y"}) {
		t.Fatalf("explicitly escaped dollar = %q", got)
	}
}

func TestPhysicalLineEndingsAgreeInCommentsAndFallback(t *testing.T) {
	for _, source := range []string{"x% ignored\n+2", "bad\x00\nnext"} {
		want := latex.Render(source, latex.Look{})
		for _, newline := range []string{"\r\n", "\r"} {
			original := strings.ReplaceAll(source, "\n", newline)
			got := latex.Render(original, latex.Look{})
			if got.Source() != original || (got.Err() == nil) != (want.Err() == nil) || !reflect.DeepEqual(got.Rows(20), want.Rows(20)) {
				t.Errorf("Render(%q) = %+v, %v; want %+v", original, got.Rows(20), got.Err(), want.Rows(20))
			}
		}
	}
}

func TestAlignmentMovesTheFormulaAsOneBlock(t *testing.T) {
	const width = 40
	for _, source := range []string{`x^2`, `\sqrt{x^2}`, `x = \frac{-b \pm \sqrt{b^2 - 4ac}}{2a}`, "bad\x00\nlonger line"} {
		start := formulaRows(t, latex.Render(source, latex.Look{}), width)
		for _, align := range []layout.Align{layout.Center, layout.End} {
			formula := latex.Render(source, latex.Look{Align: align})
			shift := strings.Repeat(" ", align.Offset(width, formula.Width()))
			for y, row := range formulaRows(t, formula, width) {
				if want := strings.TrimRight(shift+start[y], " "); row != want {
					t.Fatalf("Render(%q) align=%v row %d = %q, want %q", source, align, y, row, want)
				}
			}
			for y, row := range formula.Rows(width) {
				if row.Offset != len(shift) {
					t.Fatalf("Render(%q) align=%v Rows[%d].Offset = %d, want %d", source, align, y, row.Offset, len(shift))
				}
			}
		}
	}
}
