package latex

import (
	"fmt"
	"runtime"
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
	// TeX functions display their names. Asking the symbol backend for
	// a function glyph panics even for ordinary input such as \sin.
	if function := name[1:]; symbols.FunctionNames.Has(function) {
		kind := op
		if context.mode == textMode {
			kind = ord
		}
		return symbolItem(function, kind, false, context.cell), nil
	}
	symbol, err := symbolsForTerminal.resolve(name)
	if err != nil {
		return item{}, fmt.Errorf("unsupported macro %q", name)
	}
	if grid.ClusterWidth(symbol) == 0 {
		return item{}, fmt.Errorf("unsupported combining accent %q", name)
	}
	spelled := p.look.Glyphs.Plain
	if spelled {
		symbol = asciiSymbol(name, symbol)
	}
	return symbolItem(symbol, context.mode.class(name), spelled, context.cell), nil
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
	if name == `\|` {
		// go-latex reads \| as a single bar; TeX's \| is the double bar \Vert.
		name = `\Vert`
	}
	canvas := drawtex.New()
	backend := ttf.New(canvas)
	// go-latex v0.3.0 reports unknown symbols by panicking with an
	// error. Do not turn a runtime fault into an unsupported macro.
	defer func() {
		switch failure := recover().(type) {
		case nil:
		case runtime.Error:
			panic(failure)
		case error:
			err = failure
		default:
			panic(failure)
		}
	}()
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
