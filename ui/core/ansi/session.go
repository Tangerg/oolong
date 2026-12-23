package ansi

import "strconv"

const (
	// QueryPrimaryAttributes is DA1. Every terminal answers it, so its reply settles the
	// questions sent before it.
	QueryPrimaryAttributes = CSI + string(DA)
	// QuerySecondaryAttributes is DA2.
	QuerySecondaryAttributes = CSI + ">0" + string(DA)
	// QueryTerminalVersion is XTVERSION.
	QueryTerminalVersion = CSI + ">0q"
	// QueryKeyboard asks which kitty keyboard enhancements are in effect.
	QueryKeyboard = CSI + "?u"
	// PopKeyboard restores the enhancements in effect before the last PushKeyboard.
	PopKeyboard = CSI + "<u"
	// PushTitle and PopTitle save and restore the window title.
	PushTitle = CSI + "22;0t"
	PopTitle  = CSI + "23;0t"
	// DesignateG0 introduces the character set that text bytes select. DesignateASCII
	// completes the sequence for US-ASCII.
	DesignateG0    = escapeText + "("
	DesignateASCII = DesignateG0 + "B"
)

// PushKeyboard turns on kitty keyboard enhancement flags, saving the previous set
// for PopKeyboard.
func PushKeyboard(flags int) string { return CSI + ">" + strconv.Itoa(flags) + "u" }
