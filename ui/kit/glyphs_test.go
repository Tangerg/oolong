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
	ascii := kit.ASCII()
	value := reflect.ValueOf(ascii)
	typeOf := value.Type()
	for i := range value.NumField() {
		name, field := typeOf.Field(i).Name, value.Field(i)
		switch field.Kind() {
		case reflect.String, reflect.Struct:
			assertASCII(t, name, glyphText(t, field))
		case reflect.Slice:
			if name == "BarSteps" {
				continue
			}
			if field.Len() == 0 {
				t.Errorf("%s has no fallback", name)
			}
			for at := range field.Len() {
				assertASCII(t, name, glyphText(t, field.Index(at)))
			}
		default:
			t.Fatalf("Glyphs.%s has unhandled kind %s", name, field.Kind())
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

func glyphText(t *testing.T, value reflect.Value) string {
	t.Helper()
	switch glyph := value.Interface().(type) {
	case string:
		return glyph
	case kit.CellGlyph:
		return glyph.String()
	default:
		t.Fatalf("unhandled glyph type %T", glyph)
		return ""
	}
}

// TestBuiltInFurnitureHasStableCellGeometry locks the other half of the Glyphs
// contract: components position these marks as furniture, so every built-in mark
// except the deliberately wider ASCII ellipsis must occupy exactly one cell.
func TestBuiltInFurnitureHasStableCellGeometry(t *testing.T) {
	for name, glyphs := range map[string]kit.Glyphs{
		"unicode": kit.Unicode(),
		"ASCII":   kit.ASCII(),
	} {
		t.Run(name, func(t *testing.T) {
			value := reflect.ValueOf(glyphs)
			typeOf := value.Type()
			for i := range value.NumField() {
				fieldName, field := typeOf.Field(i).Name, value.Field(i)
				switch field.Kind() {
				case reflect.String, reflect.Struct:
					width := text.Width(glyphText(t, field))
					if fieldName == "Ellipsis" {
						if width <= 0 {
							t.Errorf("%s occupies %d cells, want at least one", fieldName, width)
						}
						continue
					}
					if width != 1 {
						t.Errorf("%s occupies %d cells, want one", fieldName, width)
					}
				case reflect.Slice:
					for at := range field.Len() {
						if width := text.Width(glyphText(t, field.Index(at))); width != 1 {
							t.Errorf("%s[%d] occupies %d cells, want one", fieldName, at, width)
						}
					}
				default:
					t.Fatalf("Glyphs.%s has unhandled kind %s", fieldName, field.Kind())
				}
			}
		})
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
	kit.Box{Glyphs: kit.ASCII(), Border: kit.ASCII().Square()}.Draw(s.View())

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
	dark := kit.Suited(grid.Ground{BG: grid.RGBColor(0x1a, 0x1b, 0x26)})
	light := kit.Suited(grid.Ground{BG: grid.RGBColor(0xfd, 0xf6, 0xe3)})
	if dark == light {
		t.Fatal("a light and a dark terminal got the same theme")
	}
	if dark != kit.Dark() {
		t.Error("a dark terminal did not get the dark theme")
	}
	if light != kit.Light() {
		t.Error("a light terminal did not get the light theme")
	}

	// A terminal that said nothing gets dark: it is the commoner choice, and light is
	// the one that becomes unreadable when it is guessed wrong.
	if got := kit.Suited(grid.Ground{FG: grid.RGBColor(255, 255, 255)}); got != kit.Dark() {
		t.Error("a terminal that said nothing did not get the dark theme")
	}
}
