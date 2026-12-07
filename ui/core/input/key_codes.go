package input

import "github.com/Tangerg/oolong/ui/core/ansi"

const (
	kittyFunctionKeysFrom = 0xe000
	kittyFunctionKeysTo   = 0xf8ff
	kittyF1               = 57364
	kittyKeypadBegin      = kittyF1 + int(KeypadBegin-F1)
)

// A key report names these keys by the control character each one sends.
var controlCharacterKeys = map[rune]Code{
	'\b': Backspace, ansi.Delete: Backspace,
	'\t': Tab, '\r': Enter, esc: Esc,
}

// Kitty also assigns private-use numbers to the same keys and to keys that send
// no character. Keep the wire numbers beside the events they emit.
var kittyKeyNumbers = map[int]Code{
	57344: Esc,
	57345: Enter,
	57346: Tab,
	57347: Backspace,
	57348: Insert,
	57349: Delete,
	57350: Left,
	57351: Right,
	57352: Up,
	57353: Down,
	57354: PageUp,
	57355: PageDown,
	57356: Home,
	57357: End,
}

// SS3 and CSI share final-byte identities, except for cursor-position replies.
var finalByteKeys = map[byte]Code{
	'A': Up, 'B': Down, 'C': Right, 'D': Left,
	'H': Home, 'F': End, 'E': KeypadBegin,
	'P': F1, 'Q': F2, 'R': F3, 'S': F4,
}

// CSI tilde numbers have gaps in the function row and alternate encodings for Home and End.
var tildeKeyNumbers = map[int]Code{
	1: Home,
	2: Insert,
	3: Delete,
	4: End,
	5: PageUp,
	6: PageDown,
	7: Home,
	8: End,

	11: F1,
	12: F2,
	13: F3,
	14: F4,
	15: F5,
	17: F6,
	18: F7,
	19: F8,
	20: F9,
	21: F10,
	23: F11,
	24: F12,

	kittyKeypadBegin: KeypadBegin,
}
