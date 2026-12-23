// Package highlight colors source code with Chroma. No Chroma type is part of its API.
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

// Scheme is a name from [Schemes]. An empty one means the default scheme of Chroma.
type Scheme string

// Schemes returns the available names in alphabetical order.
func Schemes() []Scheme {
	names := styles.Names()
	available := make([]Scheme, len(names))
	for i, name := range names {
		available[i] = Scheme(name)
	}
	return available
}

// Renderer colors code with one scheme. The zero value uses the default one.
type Renderer struct{ scheme *chroma.Style }

// New fails for a name that is not in [Schemes].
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

// Lines guesses the language if it is empty or unknown. It returns uncolored text if the
// lexer fails or if source is not valid UTF-8.
func (r Renderer) Lines(language, source string) []text.Line {
	source = text.NormalizeLineEndings(source)
	// Chroma works on runes and would replace the invalid bytes.
	if !utf8.ValidString(source) {
		return plain(source, grid.Style{})
	}
	return highlight(lexerFor(language, source), source, r.resolved())
}

// Background returns the background of the whole page, if the scheme has one.
// [Renderer.Lines] does not use it.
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

// These two return all source as text, so they need not run. Compare them by address,
// because an application can register another lexer under the same name.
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

// tokenize returns an iterator that ends early when the lexer panics, which Chroma's lexers
// can do while they iterate.
func tokenize(lexer chroma.Lexer, source string) (next chroma.Iterator) {
	defer func() {
		if recover() != nil {
			next = nil
		}
	}()
	// The options leave out EnsureLF, because the source has only LF.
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

// sourceRuns joins neighboring tokens of the same kind. It returns false if the tokens do
// not make up the source or if too many of them in a row are empty, because then the lexer
// may never end.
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
			// A lexer can add a line ending at the end.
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

// styleOf leaves out the background, which is that of the whole page.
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
