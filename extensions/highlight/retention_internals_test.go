package highlight

import (
	"reflect"
	"strings"
	"testing"
	"unsafe"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/styles"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
)

func TestHighlightedTextDoesNotRetainItsSource(t *testing.T) {
	source := strings.Repeat("// discarded\n", 1<<12) + "var kept = 1\n"
	lines := Renderer{}.Lines("go", source)
	assertDetachedText(t, source, lines)
}

func TestPlainFallbackDoesNotRetainItsSource(t *testing.T) {
	source := strings.Repeat("discarded\n", 1<<12) + "kept"
	assertDetachedText(t, source, Renderer{}.Lines("text", source))
}

func assertDetachedText(t *testing.T, source string, lines []text.Line) {
	t.Helper()
	sourceStart := uintptr(unsafe.Pointer(unsafe.StringData(source))) //nolint:gosec // Test compares allocation identity and never dereferences the address.
	sourceEnd := sourceStart + uintptr(len(source))
	for row, line := range lines {
		for column, span := range line {
			if span.Text == "" {
				continue
			}
			at := uintptr(unsafe.Pointer(unsafe.StringData(span.Text))) //nolint:gosec // Test compares allocation identity and never dereferences the address.
			if at >= sourceStart && at < sourceEnd {
				t.Fatalf("line %d span %d still shares the source allocation", row, column)
			}
		}
	}
}

type interruptedLexer struct{ chroma.Lexer }

func (interruptedLexer) Tokenise(*chroma.TokeniseOptions, string) (chroma.Iterator, error) {
	first := true
	return func() chroma.Token {
		if !first {
			panic("lexer interrupted")
		}
		first = false
		return chroma.Token{Type: chroma.Comment, Value: "one\n"}
	}, nil
}

func TestInterruptedLexerFallsBackToEverySourceRow(t *testing.T) {
	lines := highlight(interruptedLexer{}, "one\ntwo\n", styles.Fallback)
	want := []text.Line{text.Of("one", grid.Style{}), text.Of("two", grid.Style{}), nil}
	if !reflect.DeepEqual(lines, want) {
		t.Fatalf("interrupted highlight lost source: %v", lines)
	}
}

func TestTokenStylesMayOnlyCoverTheSource(t *testing.T) {
	for _, tokens := range [][]chroma.Token{
		{{Type: chroma.Name, Value: "a"}},
		{{Type: chroma.Name, Value: "ac"}},
		{{Type: chroma.Name, Value: "abx"}},
	} {
		if got := sourceLines(chroma.Literator(tokens...), "ab", styles.Fallback); got != nil {
			t.Fatalf("published incomplete or altered source: %v", got)
		}
	}
}

func TestPlaintextAndFallbackKeepTheSchemeTextStyle(t *testing.T) {
	r := Renderer{scheme: styles.Get("github-dark")}
	style := styleOf(r.scheme.Get(chroma.Text))
	want := []text.Line{text.Of("first", style), text.Of("last", style), nil}
	for _, language := range []string{"plain", "text", "no-highlight", "file.txt", "no-such-lexer"} {
		lines := r.Lines(language, "first\r\nlast\n")
		if !reflect.DeepEqual(lines, want) {
			t.Errorf("%s = %v, want two Text rows and an empty row", language, lines)
		}
	}
}

func TestMultilineTokensOnlyStyleSourceBytes(t *testing.T) {
	next := chroma.Literator(
		chroma.Token{Type: chroma.Keyword, Value: "ab"},
		chroma.Token{Type: chroma.Keyword, Value: "c\n\n"},
		chroma.Token{Type: chroma.Comment, Value: "d\ne\n"},
	)
	lines := sourceLines(next, "abc\n\nd\ne", styles.Fallback)
	keyword := styleOf(styles.Fallback.Get(chroma.Keyword))
	comment := styleOf(styles.Fallback.Get(chroma.Comment))
	want := []text.Line{text.Of("abc", keyword), nil, text.Of("d", comment), text.Of("e", comment)}
	if !reflect.DeepEqual(lines, want) {
		t.Fatalf("source rows = %v", lines)
	}
	lines[3][0].Text = "changed"
	if lines[2][0].Text != "d" || lines[0][0].Text != "abc" {
		t.Fatal("editing the final line changed an earlier row")
	}
}
