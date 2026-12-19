package latex_test

import (
	"slices"
	"testing"

	"github.com/Tangerg/oolong/extensions/latex"
)

func TestSpaceBelongsToTheClassesOfNeighbouringAtoms(t *testing.T) {
	for _, test := range []struct{ source, want string }{
		{`\sin x`, "sin x"},
		{`\sin(x)`, "sin(x)"},
		{`\sin\alpha`, "sin α"},
		{`x\log y`, "x log y"},
		{`\operatorname{foo} x`, "foo x"},
		{`-x`, "−x"},
		{`a = -b`, "a = −b"},
		{`(-1)`, "(−1)"},
		{`a - b`, "a − b"},
		{`x + = y`, "x+ = y"},
		{`f(x, y)`, "f(x, y)"},
		{`3.14`, "3.14"},
		{`(n!)`, "(n!)"},
		{`f\colon A \to B`, "f: A → B"},
		{`1 + \cdots + n`, "1 + ⋯ + n"},
		{`1 + \dots + n`, "1 + … + n"},
		{`{+}x`, "+x"},
	} {
		if got := rendered(t, test.source); !slices.Equal(got, []string{test.want}) {
			t.Errorf("Render(%q) = %q, want %q", test.source, got, test.want)
		}
	}
}

func TestScriptsDropTheSpacesOfUnscriptedLists(t *testing.T) {
	for _, test := range []struct {
		source string
		want   []string
	}{
		{`x_{i=0}`, []string{"x", " i=0"}},
		{`x^{a+b}`, []string{" a+b", "x"}},
		{`x^{-1}`, []string{" −1", "x"}},
		// An operator keeps its thin space even in a script.
		{`x_{\sin y}`, []string{"x", " sin y"}},
		{`\sqrt[i=1]{x}`, []string{"i=1 ─", "   √x"}},
		{`a \stackrel{x=y}{=} b`, []string{"  x=y", "a  =  b"}},
	} {
		if got := rendered(t, test.source); !slices.Equal(got, test.want) {
			t.Errorf("Render(%q) = %q, want %q", test.source, got, test.want)
		}
	}
}

func TestExplicitSpaceAddsToTheSpaceBetweenClasses(t *testing.T) {
	for _, test := range []struct{ source, want string }{
		{`a\,b`, "a b"},
		{`a\,+b`, "a  + b"},
		{`a\quad b`, "a  b"},
		{`a\qquad b`, "a    b"},
		{`a\!b`, "ab"},
		{`\sin\!x`, "sinx"},
		{`\quad x`, "  x"},
		{`x\ y`, "x y"},
	} {
		if got := rendered(t, test.source); !slices.Equal(got, []string{test.want}) {
			t.Errorf("Render(%q) = %q, want %q", test.source, got, test.want)
		}
	}
}

func TestASCIISpellingsStayApartFromNeighbouringLetters(t *testing.T) {
	for _, test := range []struct {
		source  string
		unicode string
		ascii   string
	}{
		{`\alpha\beta`, "αβ", "alpha beta"},
		{`\alpha x`, "αx", "alpha x"},
		{`x\alpha`, "xα", "x alpha"},
		{`2\pi r`, "2πr", "2 pi r"},
		{`\infty\pi`, "∞π", "infinity pi"},
		{`\alpha\!\beta`, "αβ", "alpha beta"},
		{`{\alpha}x`, "αx", "alpha x"},
		{`\mathbf{\alpha}x`, "αx", "alpha x"},
		{`\alpha(x)`, "α(x)", "alpha(x)"},
		{`\alpha-\beta`, "α − β", "alpha - beta"},
		{`\sin x`, "sin x", "sin x"},
	} {
		for _, look := range []struct {
			glyphs latex.Glyphs
			want   string
		}{{latex.Unicode(), test.unicode}, {latex.ASCII(), test.ascii}} {
			formula := latex.Render(test.source, latex.Look{Glyphs: look.glyphs})
			if err := formula.Err(); err != nil {
				t.Fatalf("Render(%q): %v", test.source, err)
			}
			if got := formulaRows(t, formula, 40); !slices.Equal(got, []string{look.want}) {
				t.Errorf("Render(%q) plain=%t = %q, want %q", test.source, look.glyphs.Plain, got, look.want)
			}
		}
	}
	formula := latex.Render(`x\sqrt{y}`, latex.Look{Glyphs: latex.ASCII()})
	if got, want := formulaRows(t, formula, 40), []string{"      -", "x sqrty"}; !slices.Equal(got, want) {
		t.Fatalf("an ASCII radical after a letter = %q, want %q", got, want)
	}
}

func TestOnlyPreparedGlyphsContributeSpacingAndHeight(t *testing.T) {
	for _, g := range []string{"\x1bsqrt", "s\x00qrt", "sqrt\xff"} {
		f := latex.Render(`x\sqrt{y}`, latex.Look{Glyphs: latex.Glyphs{Radical: g}})
		if got := formulaRows(t, f, 40); f.Err() != nil || !slices.Equal(got, []string{"      ─", "x sqrty"}) || f.Width() != 7 {
			t.Errorf("radical %q: width %d, rows %q, error %v", g, f.Width(), got, f.Err())
		}
	}
	tall := latex.Render(`x\sqrt{\frac{a}{b}}`, latex.Look{Glyphs: latex.Glyphs{Radical: "sqrt", Vertical: "|||||"}})
	if got := formulaRows(t, tall, 40); tall.Err() != nil || !slices.Equal(got, []string{"      ───", " ||||| a", "x sqrt───", "       b"}) {
		t.Errorf("radical with a wider stem = %q, error %v", got, tall.Err())
	}
	for _, g := range []string{"\x1b", "\xff"} {
		empty := latex.Delimiter{Top: g, Middle: g, Bottom: g}
		look := latex.Look{Glyphs: latex.Glyphs{Radical: g, Left: empty, Right: empty}}
		for _, source := range []string{`x^{\sqrt{}}`, `x\binom{}{}`, `\binom{}{}x`} {
			f := latex.Render(source, look)
			if got := formulaRows(t, f, 40); f.Err() != nil || !slices.Equal(got, []string{"x"}) || f.HeightForWidth(40) != 1 {
				t.Errorf("filtered glyph %q in %q left rows %q, error %v", g, source, got, f.Err())
			}
		}
	}
}
