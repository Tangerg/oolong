package grid_test

import (
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
)

// The widths come from a dependency. An update that changes one would move columns in every
// interface.
func TestTheWidthTableHasNotChangedItsMind(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   string
		want int
	}{
		{"plain ascii", "a", 1},
		{"a space", " ", 1},

		{"han", "中", 2},
		{"hangul", "한", 2},
		{"kana", "あ", 2},

		// Ambiguous characters are narrow, whatever the locale says.
		{"ellipsis", "…", 1},
		{"plus minus", "±", 1},
		{"degree", "°", 1},
		{"arrow", "→", 1},

		{"precomposed e-acute", "é", 1},
		{"decomposed e-acute", "é", 1},
		{"han with a combining mark", "中́", 2},
		// A spacing mark that does not join takes a column of its own.
		{"han with a devanagari spacing mark", "中ा", 3},
		{"space with a skin tone modifier", " 🏻", 3},
		{"joined skin tone modifier", "👍🏻", 2},
		{"bidi isolate", "\u2066", 0},
		{"bidi isolate terminator", "\u2069", 0},

		// Unicode joins a halfwidth sound mark to its base, but a terminal gives it a
		// column of its own.
		{"halfwidth katakana", "ｶ", 1},
		{"halfwidth voiced mark", "ﾞ", 1},
		{"halfwidth semivoiced mark", "ﾟ", 1},
		{"both halfwidth sound marks", "ﾞﾟ", 2},
		{"voiced halfwidth katakana", "ｶﾞ", 2},
		{"wide base with halfwidth voiced mark", "あﾞ", 3},
		{"replacement character with a spacing mark", "\ufffdﾞ", 2},

		// Some symbols are text by default, and a variation selector makes them wide.
		{"emoji", "🙂", 2},
		{"thumbs up", "👍", 2},
		{"warning sign", "⚠", 1},
		{"warning sign asking to be emoji", "⚠️", 2},
		{"warning sign asking to be text", "⚠︎", 1},
		{"heart asking to be emoji", "❤️", 2},
		{"keycap", "#️⃣", 2},
		{"wide emoji asking to be emoji", "🙂️", 2},
		{"a selector with no base", "\ufe0f", 0},

		{"braille spinner", "⠋", 1},
		{"box side", "│", 1},
		{"box corner", "╭", 1},
		{"scrollbar thumb", "█", 1},

		{"a tab", "\t", 0},
		{"an escape", "\x1b", 0},
		{"a newline", "\n", 0},
		{"malformed UTF-8", "\xff", 0},
		{"malformed UTF-8 before a sound mark", "\xffﾞ", 0},
		{"malformed UTF-8 after a sound mark", "ﾞ\xff", 0},
		{"malformed UTF-8 between emoji and a sound mark", "⚠\ufe0f\xffﾞ", 0},
	} {
		if got := grid.ClusterWidth(tc.in); got != tc.want {
			t.Errorf("%s (%q) is %d columns, want %d", tc.name, tc.in, got, tc.want)
		}
	}
}
