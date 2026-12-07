package latex_test

import (
	"testing"

	"github.com/Tangerg/oolong/extensions/latex"
)

func TestGlyphsForFollowsTheDrivenTerminalEncoding(t *testing.T) {
	for _, test := range []struct {
		locale string
		plain  bool
	}{
		{"", false},
		{"en_US.UTF-8", false},
		{"C", true},
		{"en_US.ISO-8859-1", true},
	} {
		if got := latex.GlyphsFor(test.locale).Plain; got != test.plain {
			t.Errorf("GlyphsFor(%q).Plain = %t, want %t", test.locale, got, test.plain)
		}
	}
}

func TestASCIISpellsTheGlyphRatherThanItsMacro(t *testing.T) {
	for _, test := range []struct{ source, unicode, ascii string }{
		{`f\colon A \to B`, "f: A → B", "f: A -> B"},
		{`x \ne y`, "x ≠ y", "x != y"},
		{`|x\vert`, "|x|", "|x|"},
		{`\|x\|`, "‖x‖", "||x||"},
		{`\{x \mid x > 0\}`, "{x ∣ x > 0}", "{x | x > 0}"},
		{`\langle x, y \rangle`, "⟨x, y⟩", "<x, y>"},
		{`1 + \cdots + n`, "1 + ⋯ + n", "1 + ... + n"},
		{`a\backslash b`, `a\b`, `a\b`},
		{`\alpha \leq \infty`, "α ≤ ∞", "alpha <= infinity"},
	} {
		for _, look := range []struct {
			glyphs latex.Glyphs
			want   string
		}{{latex.Unicode(), test.unicode}, {latex.ASCII(), test.ascii}} {
			formula := latex.Render(test.source, latex.Look{Glyphs: look.glyphs})
			if err := formula.Err(); err != nil {
				t.Fatalf("Render(%q): %v", test.source, err)
			}
			if got := formula.Lines(); len(got) != 1 || got[0].String() != look.want {
				t.Errorf("Render(%q) plain=%t = %v, want %q", test.source, look.glyphs.Plain, got, look.want)
			}
		}
	}
}
