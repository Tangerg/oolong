package kit_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/gridtest"
	"github.com/Tangerg/oolong/ui/kit"
)

// TestGlyphsFollowTheLocale, because there is no way to ask a terminal whether it will
// draw a box character. Outside UTF-8 a multi-byte glyph arrives as bytes the terminal
// draws one at a time, and a panel in mojibake is worse than a panel in dashes.
func TestGlyphsFollowTheLocale(t *testing.T) {
	for _, tc := range []struct {
		name    string
		locale  string
		unicode bool
	}{
		{name: "nothing said", locale: "", unicode: true},
		{name: "a UTF-8 locale", locale: "en_US.UTF-8", unicode: true},
		{name: "spelled without the dash", locale: "en_US.utf8", unicode: true},
		{name: "the C locale", locale: "C", unicode: false},
		{name: "POSIX", locale: "POSIX", unicode: false},
		{name: "latin-1", locale: "en_US.ISO-8859-1", unicode: false},
		{name: "a language with no charset", locale: "en_US", unicode: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := kit.GlyphsFor(tc.locale)
			want := kit.ASCII()
			if tc.unicode {
				want = kit.Unicode()
			}
			if got.Horizontal != want.Horizontal || got.Ellipsis != want.Ellipsis {
				t.Errorf("got %q/%q, want %q/%q",
					got.Horizontal, got.Ellipsis, want.Horizontal, want.Ellipsis)
			}
		})
	}
}

func TestGlyphsWithNothingToAsk(t *testing.T) {
	if got := kit.GlyphsFor(""); got.Horizontal != kit.Unicode().Horizontal {
		t.Errorf("got %q, want the unicode set", got.Horizontal)
	}
}

// TestEveryGlyphHasAFallback. The set exists so that adding a glyph and forgetting its
// fallback is caught here rather than by somebody running in the C locale.
func TestEveryGlyphHasAFallback(t *testing.T) {
	for name, marks := range glyphMarks(t, kit.ASCII()) {
		if name == "BarSteps" { // An ASCII bar moves by whole cells.
			continue
		}
		for _, mark := range marks {
			assertASCII(t, name, mark)
		}
	}
}

func assertASCII(t *testing.T, name, value string) {
	t.Helper()
	if value == "" {
		t.Errorf("%s has no fallback", name)
	}
	for _, r := range value {
		if r > 0x7f {
			t.Errorf("%s falls back to %q, which is not ASCII", name, value)
		}
	}
}

// glyphMarks is every mark of a set by the name of its field: a spinner's frames one
// by one, and a rule or an ellipsis whole.
func glyphMarks(t *testing.T, glyphs kit.Glyphs) map[string][]string {
	t.Helper()
	marks := make(map[string][]string)
	value := reflect.ValueOf(glyphs)
	for i := range value.NumField() {
		name := value.Type().Field(i).Name
		switch field := value.Field(i).Interface().(type) {
		case string:
			if name != "Spinner" {
				marks[name] = []string{field}
				continue
			}
			for _, frame := range text.Clusters(field) {
				marks[name] = append(marks[name], frame)
			}
		case kit.CellGlyph:
			marks[name] = []string{field.String()}
		case [7]kit.CellGlyph:
			for _, step := range field {
				marks[name] = append(marks[name], step.String())
			}
		case [8]kit.CellGlyph:
			for _, height := range field {
				marks[name] = append(marks[name], height.String())
			}
		default:
			t.Fatalf("Glyphs.%s has unhandled type %T", name, field)
		}
	}
	return marks
}

// TestBuiltInFurnitureHasStableCellGeometry locks the other half of the Glyphs
// contract: components position these marks as furniture, so every built-in mark
// except the deliberately wider ASCII ellipsis must occupy exactly one cell.
func TestBuiltInFurnitureHasStableCellGeometry(t *testing.T) {
	for set, glyphs := range map[string]kit.Glyphs{
		"unicode": kit.Unicode(),
		"ASCII":   kit.ASCII(),
	} {
		for name, marks := range glyphMarks(t, glyphs) {
			if set == "ASCII" && (name == "Ellipsis" || name == "BarSteps") {
				continue
			}
			for _, mark := range marks {
				if width := text.Width(mark); width != 1 {
					t.Errorf("%s %s: %q occupies %d cells, want one", set, name, mark, width)
				}
			}
		}
	}
}

func TestBordersAreBuiltFromTheGlyphs(t *testing.T) {
	ascii := kit.ASCII()
	for _, b := range []kit.Border{ascii.Rounded(), ascii.Square()} {
		joined := b.Top.String() + b.Left.String() + b.TopLeft.String() + b.BottomRight.String()
		for _, r := range joined {
			if r > 0x7f {
				t.Errorf("an ASCII border is drawn with %q", joined)
			}
		}
	}
	// And a rounded ASCII border is square, because there is no rounded corner in
	// ASCII and pretending otherwise would draw something else.
	if ascii.Rounded() != ascii.Square() {
		t.Error("the two ASCII borders differ, but ASCII has only one corner")
	}
	if kit.Unicode().Rounded() == kit.Unicode().Square() {
		t.Error("the two unicode borders are the same")
	}
}

func TestBoxDrawsWithTheGlyphsItWasGiven(t *testing.T) {
	s := grid.NewSurface(8, 3)
	kit.Box{Theme: kit.Theme{Glyphs: kit.ASCII()}, Border: kit.Glyphs.Square}.Draw(s.View())

	row := rowOf(s.View(), 0, 8)
	if !strings.HasPrefix(row, "+") || !strings.Contains(row, "-") {
		t.Errorf("the top row is %q, want an ASCII border", row)
	}
	for _, r := range row {
		if r > 0x7f {
			t.Errorf("the box drew %q with an ASCII border", row)
			break
		}
	}
}

func rowOf(v grid.View, y, width int) string {
	var b strings.Builder
	for x := range width {
		if c := gridtest.CellAt(v, x, y); c.Content() != "" {
			b.WriteString(c.Content())
		} else {
			b.WriteByte(' ')
		}
	}
	return b.String()
}

func TestThemeFollowsWhatTheTerminalSaid(t *testing.T) {
	dark := kit.Suited(grid.Ground{BG: grid.RGBColor(0x1a, 0x1b, 0x26)}, "C")
	light := kit.Suited(grid.Ground{BG: grid.RGBColor(0xfd, 0xf6, 0xe3)}, "C")
	if dark == light {
		t.Fatal("a light and a dark terminal got the same theme")
	}
	if dark != kit.Dark(kit.ASCII()) {
		t.Error("a dark terminal did not get the dark theme")
	}
	if light != kit.Light(kit.ASCII()) {
		t.Error("a light terminal did not get the light theme")
	}

	// A terminal that said nothing gets dark: it is the commoner choice, and light is
	// the one that becomes unreadable when it is guessed wrong.
	if got := kit.Suited(grid.Ground{FG: grid.RGBColor(255, 255, 255)}, "C"); got != kit.Dark(kit.ASCII()) {
		t.Error("a terminal that said nothing did not get the dark theme")
	}
}
