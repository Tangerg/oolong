package text_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
)

func TestFillOwnsTerminalColumnPadding(t *testing.T) {
	for _, test := range []struct {
		name, pattern string
		width         int
		want          string
	}{
		{"negative", "x", -1, ""},
		{"zero", "x", 0, ""},
		{"empty", "", 3, "   "},
		{"zero width", "\u0301", 3, "   "},
		{"whole pattern", "ab", 5, "abab "},
		{"independent pattern", "🇺🇸ा🇨", 6, "🇺🇸ा🇨🇺🇸ा🇨"},
		{"wide", "界", 5, "界界 "},
		{"wide remainder", "界", 1, " "},
		{"tab", "a\tb", 19, "a       ba       b "},
		{"controls", "a\nb\x1b", 5, "abab "},
		{"malformed UTF-8", "a\xffb", 5, "abab "},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := text.Of(test.pattern, grid.Style{}).Fill(test.width)
			if got.String() != test.want {
				t.Errorf("Fill = %q, want %q", got, test.want)
			}
			if measured := got.Width(); measured != max(0, test.width) {
				t.Errorf("Fill uses %d columns, want %d", measured, max(0, test.width))
			}
		})
	}
}

func FuzzFillUsesExactlyTheRequestedColumns(f *testing.F) {
	for _, pattern := range []string{"", "─", "界", "a\tb", "\u0301", "🇺", "\ufe0f❤", "👨\u200d", "\u0600", "A\xff\u0301B"} {
		f.Add(pattern, uint8(19))
	}
	f.Add("🇺🇸ा🇨", uint8(6))
	f.Fuzz(func(t *testing.T, pattern string, extent uint8) {
		if len(pattern) > 128 {
			return
		}
		width := int(extent) % 64
		filled := text.Of(pattern, grid.Style{}).Fill(width)
		if got := filled.Width(); got != width {
			t.Fatalf("pattern %q, width %d: %q occupies %d columns", pattern, width, filled, got)
		}
		if !utf8.ValidString(filled.String()) || text.Printable(filled.String()) != filled.String() || strings.ContainsRune(filled.String(), '\t') {
			t.Fatalf("pattern %q produced non-normalized output %q", pattern, filled)
		}
		if pattern != "" && text.Printable(pattern) == pattern && !strings.ContainsRune(pattern, '\t') {
			remainder := filled.String()
			for strings.HasPrefix(remainder, pattern) {
				remainder = strings.TrimPrefix(remainder, pattern)
			}
			if strings.Trim(remainder, " ") != "" {
				t.Fatalf("pattern %q was cut inside a copy: %q", pattern, filled)
			}
		}
	})
}

func TestFillKeepsEachPatternAndPaddingIndependent(t *testing.T) {
	pattern := text.Line{{Text: "界", Style: grid.Style{Attr: grid.Bold}, Link: "https://example.test"}}
	filled := pattern.Fill(5)
	if len(filled) != 3 || filled[0] != filled[1] || !filled[0].BreakBefore || filled[2] != (text.Span{Text: " ", BreakBefore: true}) {
		t.Fatalf("filled line = %+v", filled)
	}
	filled[0].Text = "changed"
	if pattern[0].Text != "界" || pattern[0].BreakBefore || filled[1].Text != "界" || filled[1].Link != pattern[0].Link || filled[1].Style != pattern[0].Style {
		t.Fatal("editing one repetition changed another or the input")
	}
}
