package ansi

import (
	"strconv"
	"strings"
)

const (
	QueryCursorStyle = DCSIntroducer + "$q" + cursorStyleSelector + ST

	cursorStyleSelector  = string(cursorStyleIntermediate) + string(cursorStyleFinal)
	statusStringAccepted = "1$r"

	cursorStyleIntermediate = ' '
	cursorStyleFinal        = 'q'
)

// CursorStyle is a DECSCUSR selector. What CursorReset restores depends on the
// terminal.
type CursorStyle uint8

const (
	CursorReset CursorStyle = iota
	CursorBlinkingBlock
	CursorSteadyBlock
	CursorBlinkingUnderline
	CursorSteadyUnderline
	CursorBlinkingBar
	CursorSteadyBar
)

// Sequence panics for an unknown style.
func (s CursorStyle) Sequence() string {
	if s > CursorSteadyBar {
		panic("ansi: invalid cursor style")
	}
	return CSI + strconv.Itoa(int(s)) + cursorStyleSelector
}

// CursorStyle reads p as DECSCUSR. It reports false for another sequence or an
// unknown style.
func (p Piece) CursorStyle() (CursorStyle, bool) {
	if p.Kind != Control || p.Final != cursorStyleFinal || p.Intermediates != string(cursorStyleIntermediate) {
		return 0, false
	}
	if p.Parameters == "" {
		return CursorReset, true
	}
	return cursorStyleSelection(p.Parameters)
}

func cursorStyleSelection(value string) (CursorStyle, bool) {
	if len(value) != 1 || value[0] < '0' || value[0] > '0'+byte(CursorSteadyBar) {
		return 0, false
	}
	return CursorStyle(value[0] - '0'), true
}

// ParseCursorStyleReply reads a successful DECRQSS answer about the cursor style.
func ParseCursorStyleReply(body string) (CursorStyle, bool) {
	value, ok := strings.CutPrefix(body, statusStringAccepted)
	if !ok {
		return 0, false
	}
	value, ok = strings.CutSuffix(value, cursorStyleSelector)
	if !ok {
		return 0, false
	}
	return cursorStyleSelection(value)
}
