package latex

import (
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"

	"codeberg.org/go-latex/latex/drawtex"
	"codeberg.org/go-latex/latex/font"
	"codeberg.org/go-latex/latex/font/ttf"
	"codeberg.org/go-latex/latex/mtex/symbols"

	"github.com/Tangerg/oolong/ui/core/grid"
)

const (
	defaultSymbolFont = "default"
	romanSymbolFont   = "rm"
	symbolFontSize    = 12
	symbolDPI         = 72
)

func (p *formulaParser) namedMacro(name string, context formulaContext) (item, error) {
	// Repertoire chooses spelling only after support has been established; otherwise
	// the ASCII path would silently accept unknown commands as their bare names.
	symbol, err := symbolsForTerminal.resolve(name)
	spelled := false
	switch {
	case err != nil:
		if !symbols.FunctionNames.Has(strings.TrimPrefix(name, `\`)) {
			return item{}, fmt.Errorf("unsupported macro %q", name)
		}
		symbol = strings.TrimPrefix(name, `\`)
	case grid.ClusterWidth(symbol) == 0:
		return item{}, fmt.Errorf("unsupported combining accent %q", name)
	case p.look.Glyphs.Plain:
		symbol = asciiSymbol(name, symbol)
		spelled = true
	}
	return symbolItem(context.mode.glyph(name, symbol, p.look.Glyphs.Plain), context.mode.class(name), spelled, context.cell), nil
}

func (mode formulaMode) glyph(name, value string, plain bool) string {
	if name == "-" && !plain && !mode.textSymbol(name) {
		return "−"
	}
	return value
}

func (mode formulaMode) class(name string) class {
	if mode.textSymbol(name) {
		return ord
	}
	return classOf(name)
}

func (mode formulaMode) textSymbol(name string) bool {
	if mode == textMode {
		return true
	}
	if mode == operatorMode {
		// Operator names keep mathematical structure while these punctuation marks
		// have their text meaning, as in amsopn's newmcodes.
		switch name {
		case "*", "-", "/", ":", "'", ".":
			return true
		}
	}
	return false
}

// symbolResolver memoises only symbols the dependency successfully resolves.
// Unknown macro names come from untrusted formula source and are deliberately not
// retained: caching failures would turn distinct invalid inputs into process-lifetime
// global state.
type symbolResolver struct {
	mu    sync.RWMutex
	cache map[string]string
}

var symbolsForTerminal symbolResolver

func (r *symbolResolver) resolve(name string) (string, error) {
	r.mu.RLock()
	cached, ok := r.cache[name]
	r.mu.RUnlock()
	if ok {
		return cached, nil
	}
	value, err := resolveSymbol(name)
	if err != nil {
		return "", err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if cached, ok := r.cache[name]; ok {
		return cached, nil
	}
	if r.cache == nil {
		r.cache = make(map[string]string)
	}
	// A cached macro must not keep the formula's source allocation alive.
	r.cache[strings.Clone(name)] = value
	return value, nil
}

func resolveSymbol(name string) (value string, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			value, err = "", fmt.Errorf("symbol lookup failed: %v", recovered)
		}
	}()
	if name == `\|` {
		// go-latex reads \| as a single bar; TeX's \| is the double bar \Vert.
		name = `\Vert`
	}
	canvas := drawtex.New()
	backend := ttf.New(canvas)
	backend.RenderGlyph(0, 0, font.Font{Name: defaultSymbolFont, Type: romanSymbolFont, Size: symbolFontSize}, name, symbolDPI)
	for _, operation := range canvas.Ops() {
		glyph, ok := operation.(drawtex.GlyphOp)
		if ok && glyph.Glyph.Symbol != "" {
			return glyph.Glyph.Symbol, nil
		}
	}
	return "", fmt.Errorf("no terminal glyph for %s", name)
}

// asciiGlyphs spells the glyphs that have an ASCII form. It is keyed by glyph
// rather than macro, so aliases agree: \to spells as \rightarrow does.
var asciiGlyphs = spellingsByGlyph(map[string]string{
	"*":        "⋅∗⋆∙",
	"x":        "×",
	"/":        "÷",
	"+/-":      "±",
	"-/+":      "∓",
	"<=":       "≤",
	">=":       "≥",
	"!=":       "≠",
	"->":       "→⟶⇒⟹",
	"<-":       "←⟵⇐⟸",
	"<->":      "↔⟷⇔⟺",
	"in":       "∈",
	"notin":    "∉",
	"infinity": "∞",
	"|":        "∣",
	"||":       "‖",
	"<":        "⟨",
	">":        "⟩",
	"...":      "…⋯",
	"'":        "′",
})

func spellingsByGlyph(glyphsBySpelling map[string]string) map[string]string {
	spellings := make(map[string]string)
	for spelled, glyphs := range glyphsBySpelling {
		for _, glyph := range glyphs {
			spellings[string(glyph)] = spelled
		}
	}
	return spellings
}

// asciiSymbol keeps a glyph that is already ASCII and spells by name only a
// glyph without an ASCII form.
func asciiSymbol(name, glyph string) string {
	if isASCII(glyph) {
		return glyph
	}
	if spelled, ok := asciiGlyphs[glyph]; ok {
		return spelled
	}
	return strings.TrimPrefix(name, `\`)
}

func isASCII(value string) bool {
	for i := range len(value) {
		if value[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}
