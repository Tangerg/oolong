// Package highlight isolates lexer dependencies so terminal-only consumers need not
// import them. Public values use core text and named schemes to keep Chroma private.
package highlight

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
)

// Scheme names a color scheme from [Schemes]. The empty name selects the
// dependency's fallback scheme.
type Scheme string

// Schemes lists the available scheme names in sorted order, so an application
// selection list stays deterministic.
func Schemes() []Scheme {
	names := styles.Names()
	available := make([]Scheme, len(names))
	for i, name := range names {
		available[i] = Scheme(name)
	}
	return available
}

// Renderer resolves an immutable scheme once to keep each fenced block independent of
// later configuration. The zero value uses the fallback scheme.
type Renderer struct{ scheme *chroma.Style }

// New resolves a scheme [Schemes] offers. Any other name is an error rather than
// the fallback, because a misspelt configuration would otherwise color every
// block with a scheme nobody chose.
func New(scheme Scheme) (Renderer, error) {
	if scheme == "" {
		return Renderer{}, nil
	}
	style, ok := styles.Registry[string(scheme)]
	if !ok {
		return Renderer{}, fmt.Errorf("highlight: unknown scheme %q", scheme)
	}
	return Renderer{scheme: style}, nil
}

// Lines keeps source readable when classification fails by falling back to plain text.
func (r Renderer) Lines(language, source string) []text.Line {
	source = text.NormalizeLineEndings(source)
	// Chroma tokenizes runes. A malformed byte cannot be classified without
	// changing the source, which must stay readable even on fallback.
	if !utf8.ValidString(source) {
		return plain(source, grid.Style{})
	}
	return highlight(lexerFor(language, source), source, r.resolved())
}

// Background belongs to the pane; applying it to every token would make
// source text impose page appearance on its container.
func (r Renderer) Background() (grid.Color, bool) {
	entry := r.resolved().Get(chroma.Background)
	if !entry.Background.IsSet() {
		return grid.Color{}, false
	}
	return colour(entry.Background), true
}

func (r Renderer) resolved() *chroma.Style {
	if r.scheme != nil {
		return r.scheme
	}
	return styles.Fallback
}

// Only these built-in lexers are known to emit Text for every byte.
// Applications can register replacements under the same names.
var (
	plaintext = lexers.Get("plaintext")
	fallback  = lexers.Fallback
)

func highlight(lexer chroma.Lexer, source string, scheme *chroma.Style) []text.Line {
	if lexer == plaintext || lexer == fallback {
		return plain(source, styleOf(scheme.Get(chroma.Text)))
	}
	if next := tokenize(lexer, source); next != nil {
		if lines := sourceLines(next, source, scheme); lines != nil {
			return lines
		}
	}
	return plain(source, grid.Style{})
}

// Chroma permits lexer failures to panic while iterating, after Tokenise returned
// successfully. Discard partial tokens so fallback renders the complete source.
func tokenize(lexer chroma.Lexer, source string) (next chroma.Iterator) {
	defer func() {
		if recover() != nil {
			next = nil
		}
	}()
	// The source already has canonical LF boundaries.
	read, err := lexer.Tokenise(&chroma.TokeniseOptions{State: "root"}, source)
	if err != nil {
		return nil
	}
	return func() (token chroma.Token) {
		defer func() {
			if recover() != nil {
				token = chroma.EOF
			}
		}()
		return read()
	}
}

func sourceLines(next chroma.Iterator, source string, scheme *chroma.Style) []text.Line {
	lines := make([]text.Line, 0, 1+strings.Count(source, "\n"))
	var line text.Line
	// Reuse the scratch line. Each returned row owns exactly its spans.
	finish := func() {
		lines = append(lines, append(text.Line(nil), line...))
		line = line[:0]
	}
	ok := sourceRuns(next, source, func(kind chroma.TokenType, value string) {
		style := styleOf(scheme.Get(kind))
		for value != "" {
			piece, tail, newline := strings.Cut(value, "\n")
			if piece != "" {
				line = append(line, text.Span{Text: strings.Clone(piece), Style: style})
			}
			if newline {
				finish()
			}
			value = tail
		}
	})
	if !ok {
		return nil
	}
	finish()
	return lines
}

// The lexer only classifies source bytes. Bound consecutive empty captures
// before merging adjacent runs so a stalled lexer cannot spin in a coalescer.
func sourceRuns(next chroma.Iterator, source string, emit func(chroma.TokenType, string)) bool {
	const maxEmptyTokens = 100
	var kind chroma.TokenType
	start := 0
	for at, empty := 0, 0; at < len(source); {
		token := next()
		if token == chroma.EOF {
			return false
		}
		if token.Value == "" {
			empty++
			if empty >= maxEmptyTokens {
				return false
			}
			continue
		}
		empty = 0
		remaining := source[at:]
		if len(token.Value) > len(remaining) {
			// A line-oriented lexer can supply its own final newline.
			token.Value, _ = strings.CutSuffix(token.Value, "\n")
		}
		if !strings.HasPrefix(remaining, token.Value) {
			return false
		}
		if at > start && kind != token.Type {
			emit(kind, source[start:at])
			start = at
		}
		kind = token.Type
		at += len(token.Value)
	}
	if start < len(source) {
		emit(kind, source[start:])
	}
	return true
}

func lexerFor(language, source string) chroma.Lexer {
	if language != "" {
		if lexer := lexers.Get(language); lexer != nil {
			return lexer
		}
	}
	if lexer := lexers.Analyse(source); lexer != nil {
		return lexer
	}
	return lexers.Fallback
}

// Token backgrounds describe the highlighter's page. The application owns the
// pane, so only foreground and text attributes cross this boundary.
func styleOf(entry chroma.StyleEntry) grid.Style {
	var style grid.Style
	if entry.Colour.IsSet() {
		style.FG = colour(entry.Colour)
	}
	if entry.Bold == chroma.Yes {
		style.Attr |= grid.Bold
	}
	if entry.Italic == chroma.Yes {
		style.Attr |= grid.Italic
	}
	if entry.Underline == chroma.Yes {
		style.Attr |= grid.Underline
	}
	return style
}

func colour(c chroma.Colour) grid.Color {
	return grid.RGBColor(c.Red(), c.Green(), c.Blue())
}

func plain(source string, style grid.Style) []text.Line {
	out := make([]text.Line, 0, 1+strings.Count(source, "\n"))
	for row := range strings.SplitSeq(source, "\n") {
		out = append(out, text.Of(strings.Clone(row), style))
	}
	return out
}
