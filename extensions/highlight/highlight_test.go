package highlight_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/extensions/highlight"
	"github.com/Tangerg/oolong/ui/core/grid"
)

// renderer resolves a scheme the test knows is on offer.
func renderer(t *testing.T, scheme highlight.Scheme) highlight.Renderer {
	t.Helper()
	r, err := highlight.New(scheme)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestCodeComesBackAsStyledLines(t *testing.T) {
	lines := renderer(t, "github-dark").Lines("go", "func main() {\n\tprintln(\"hi\")\n}")
	if len(lines) != 3 {
		t.Fatalf("%d lines, want one per line of source", len(lines))
	}
	if got := lines[0].String(); got != "func main() {" {
		t.Fatalf("the first line reads %q", got)
	}
	// A line break is the boundary between lines and not a character in one:
	// everything above this lays a line out in columns.
	for i, line := range lines {
		if strings.Contains(line.String(), "\n") {
			t.Fatalf("line %d carries a line break", i)
		}
	}

	var styles []grid.Style
	for _, span := range lines[0] {
		styles = append(styles, span.Style)
	}
	if len(styles) < 2 {
		t.Fatalf("the line came to %d spans, want the parts coloured apart", len(styles))
	}
	same := true
	for _, style := range styles[1:] {
		same = same && style == styles[0]
	}
	if same {
		t.Fatal("every span of the line is drawn the same")
	}
}

func TestCodeNobodyCouldNameIsStillCode(t *testing.T) {
	// An unknown language is guessed at, and a guess that fails is plain text. The
	// whole cost of going wrong here is code that is not coloured.
	for _, language := range []string{"", "not-a-language", "COBOL"} {
		lines := renderer(t, "").Lines(language, "one\ntwo")
		if len(lines) != 2 || lines[0].String() != "one" || lines[1].String() != "two" {
			t.Fatalf("%q came out as %v", language, lines)
		}
	}
}

func TestZeroRendererUsesTheFallbackScheme(t *testing.T) {
	var renderer highlight.Renderer
	lines := renderer.Lines("go", "package main")
	if len(lines) != 1 || lines[0].String() != "package main" {
		t.Fatalf("zero renderer produced %v", lines)
	}
	if _, ok := renderer.Background(); !ok {
		t.Fatal("the fallback scheme did not expose its background")
	}
}

func TestASchemeSaysWhatItExpectsToSitOn(t *testing.T) {
	// A whole picture: light text from a dark scheme on a light terminal is
	// unreadable, and the pane belongs to the caller.
	dark, ok := renderer(t, "github-dark").Background()
	if !ok {
		t.Fatal("a scheme with a background did not say so")
	}
	if dark.Default() || !dark.RGB().Dark() {
		t.Fatalf("the dark scheme expects to sit on %v", dark.RGB())
	}
	if light, ok := renderer(t, "github").Background(); !ok || light.RGB().Dark() {
		t.Fatalf("the light scheme expects to sit on %v (said %v)", light.RGB(), ok)
	}
}

func TestHighlightPreservesEverySourceRow(t *testing.T) {
	for _, language := range []string{"go", "diff", "Bash Session"} {
		t.Run(language, func(t *testing.T) {
			for _, source := range []string{"", "x", "x\n", "x\n\n", "\n\n", "x\r\n\r", "x\ry"} {
				normalized := strings.ReplaceAll(strings.ReplaceAll(source, "\r\n", "\n"), "\r", "\n")
				lines := renderer(t, "").Lines(language, source)
				want := strings.Split(normalized, "\n")
				if len(lines) != len(want) {
					t.Fatalf("Lines(%q) returned %d rows, want %d", source, len(lines), len(want))
				}
				for i, row := range want {
					if lines[i].String() != row {
						t.Fatalf("Lines(%q)[%d] = %q, want %q", source, i, lines[i].String(), row)
					}
				}
			}
		})
	}
}

func TestStalledLexerReturnsTheCompleteSource(t *testing.T) {
	const source = "value ^"
	lines := renderer(t, "").Lines("jsonata", source)
	if len(lines) != 1 || lines[0].String() != source {
		t.Fatalf("incomplete highlighting of %q: %v", source, lines)
	}
}

// TestAMisspeltSchemeIsRefused: falling back would color every block with a
// scheme nobody chose and leave the configuration looking accepted.
func TestAMisspeltSchemeIsRefused(t *testing.T) {
	for _, scheme := range []highlight.Scheme{"github_dark", "GitHub-Dark", "no such scheme"} {
		if _, err := highlight.New(scheme); err == nil {
			t.Errorf("scheme %q was accepted", scheme)
		}
	}
}

func TestLanguageDetectionUsesTheSameLinesAsTokenization(t *testing.T) {
	const source = "// header\n#ifdef KEY\nint value;\n#endif\n"
	r := renderer(t, "github-dark")
	want := r.Lines("", source)
	if reflect.DeepEqual(want, r.Lines("text", source)) {
		t.Fatal("sample did not exercise language detection")
	}
	for _, ending := range []string{"\r", "\r\n"} {
		got := r.Lines("", strings.ReplaceAll(source, "\n", ending))
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("line endings %q changed highlighting: got %v, want %v", ending, got, want)
		}
	}
}

func TestMalformedBytesKeepTheOriginalSourceWithoutPartialStyles(t *testing.T) {
	const source = "ok\n\xff\nfinal"
	for _, language := range []string{"go", "text", ""} {
		lines := highlight.Renderer{}.Lines(language, source)
		want := strings.Split(source, "\n")
		if len(lines) != len(want) {
			t.Fatalf("%s = %v", language, lines)
		}
		for i, line := range lines {
			if len(line) != 1 || line[0].Text != want[i] || line[0].Style != (grid.Style{}) {
				t.Errorf("%s row %d = %v", language, i, line)
			}
		}
	}
}
