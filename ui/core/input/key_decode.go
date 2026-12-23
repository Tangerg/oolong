package input

import (
	"unicode"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/ansi"
)

const (
	focusInFinal      = 'I'
	focusOutFinal     = 'O'
	cursorReportFinal = 'R'
	kittyKeyFinal     = 'u'
	numberedKeyFinal  = '~'
	backtabFinal      = 'Z'
	deviceReplyFinal  = byte(ansi.DA)
)

const ss3Introducer = 'O'

// rxvt reports a modified numbered key by replacing its tilde: '$' adds Shift, '^' Ctrl
// and '@' both. '$' is an intermediate byte, so a parser that does not know the key
// waits for a final byte that never comes.
const (
	rxvtShifted        = '$'
	rxvtControl        = '^'
	rxvtControlShifted = '@'
)

// decode consumes nothing while more bytes may change the result. A nil event with
// consumed bytes is input that produces none.
func (p *Parser) decode(b []byte, trigger parseTrigger) (n int, ev Event, done bool) {
	switch c := b[0]; {
	case c == esc:
		return p.decodeEscape(b, trigger)
	case c == '\r':
		return 1, Key{Code: Enter}, true
	case c == '\t':
		return 1, Key{Code: Tab}, true
	case c == ansi.Delete, c == '\b':
		return 1, Key{Code: Backspace}, true
	case ansi.C0(c):
		// The C0 codes that have keys of their own were matched above.
		return 1, Key{Code: Character, Rune: ctrlRune(c), Mods: Ctrl}, true
	default:
		if !utf8.FullRune(b) {
			return 0, nil, false
		}
		r, size := utf8.DecodeRune(b)
		if r == utf8.RuneError && size == 1 || unicode.IsControl(r) {
			// No key types invalid UTF-8, a C1 control or DEL.
			return size, nil, true
		}
		return size, Key{Code: Character, Rune: r}, true
	}
}

// ctrlRune names the key that sends the C0 code c with Ctrl. The code is the key's
// ASCII value without its upper bits. NUL is the space bar, which sends it more often
// than the at sign does.
func ctrlRune(c byte) rune {
	const ctrlBit = 0x40
	if c == 0 {
		return ' '
	}
	return unicode.ToLower(rune(c | ctrlBit))
}

func (p *Parser) decodeEscape(b []byte, trigger parseTrigger) (n int, ev Event, done bool) {
	if len(b) == 1 {
		return 0, nil, false
	}
	n, ev, done = p.decodeIntroduced(b)
	if done || trigger == inputAvailable {
		return n, ev, done
	}
	return p.expireIntroduced(b, trigger)
}

// expireIntroduced settles an introducer whose sequence did not complete. ESC [ on its
// own is Alt+[. Body bytes that arrived within the Escape wait belong to a sequence the
// transport split, so they are not replayed as typing: a control sequence is discarded
// through its final byte, a string introducer on its own. At the end of input there was
// no wait to tell the two apart, and the bytes are read as keys.
func (p *Parser) expireIntroduced(b []byte, trigger parseTrigger) (int, Event, bool) {
	switch second := b[1]; {
	case second == esc:
		return 1, Key{Code: Esc}, true
	case len(b) == introducerLen, trigger == inputEnded:
		return decodeAlt(b)
	case second == ansi.ControlIntroducer:
		p.frame = overrunFrame
		return len(b), nil, true
	case second == byte(ansi.OSC), second == byte(ansi.DCS), second == byte(ansi.APC):
		return len(b), nil, true
	default:
		return decodeAlt(b)
	}
}

func (p *Parser) decodeIntroduced(b []byte) (n int, ev Event, done bool) {
	switch second := b[1]; {
	case second == ansi.ControlIntroducer:
		return p.decodeControl(b)
	case second == byte(ansi.OSC):
		cmd, size := ansi.OSCHeader(b)
		return p.introduceString(b, ansi.OSC, cmd, size)
	case second == byte(ansi.DCS):
		return p.introduceString(b, ansi.DCS, 0, dcsHead(b))
	case second == byte(ansi.APC):
		return p.introduceString(b, ansi.APC, 0, graphicsHead(b))
	case second == ss3Introducer:
		return decodeSS3(b)
	case second == esc:
		return p.decodeMetaPrefixed(b)
	case ansi.C0(second), second == ansi.Delete:
		consumed, event, ready := p.decode(b[1:], inputAvailable)
		if key, ok := event.(Key); ok {
			key.Mods |= Alt
			event = key
		}
		return consumed + 1, event, ready
	default:
		return decodeAlt(b)
	}
}

// decodeSS3 reads ESC O <final>, or the older form with xterm's modifier digit before
// the final byte. Any other byte proves that ESC O was Alt+O.
func decodeSS3(b []byte) (n int, ev Event, done bool) {
	if len(b) <= introducerLen {
		return 0, nil, false
	}
	at, mods := introducerLen, Mods(0)
	if digit := b[at]; digit >= '1' && digit <= '9' {
		if len(b) <= at+1 {
			return 0, nil, false
		}
		modifiers, ok := XTermKeyboard.modifiers(int(digit - '1'))
		if !ok {
			return decodeAlt(b)
		}
		at, mods = at+1, modifiers
	}
	if !ansi.Final(b[at]) {
		return decodeAlt(b)
	}
	code, ok := finalByteKeys[b[at]]
	if !ok {
		return at + 1, nil, true
	}
	return at + 1, Key{Code: code, Mods: mods}, true
}

// decodeMetaPrefixed reads two Escapes in a row. Terminals that send Meta as an Escape
// prefix report Alt+Up as an Escape before ESC [ A. Without a CSI or SS3 introducer the
// first Escape is a key of its own.
func (p *Parser) decodeMetaPrefixed(b []byte) (n int, ev Event, done bool) {
	if len(b) <= introducerLen {
		return 0, nil, false
	}
	if b[introducerLen] != ansi.ControlIntroducer && b[introducerLen] != ss3Introducer {
		return 1, Key{Code: Esc}, true
	}
	consumed, event, ready := p.decodeIntroduced(b[1:])
	if !ready {
		return 0, nil, false
	}
	if key, ok := event.(Key); ok {
		key.Mods |= Alt
		event = key
	}
	return consumed + 1, event, true
}

func decodeAlt(b []byte) (n int, ev Event, done bool) {
	if !utf8.FullRune(b[1:]) {
		return 0, nil, false
	}
	r, size := utf8.DecodeRune(b[1:])
	if r == utf8.RuneError && size == 1 || unicode.IsControl(r) {
		return 1, Key{Code: Esc}, true
	}
	return 1 + size, Key{Code: Character, Rune: r, Mods: Alt}, true
}

func (p *Parser) decodeControl(b []byte) (n int, ev Event, done bool) {
	i := max(introducerLen, p.controlAt)
	for i < len(b) && ansi.Body(b[i]) {
		if b[i] == rxvtShifted && rxvtKeyNumber(b[introducerLen:i]) {
			return i + 1, parseParams(string(b[introducerLen:i])).numberedKey(p.keyboard, Shift), true
		}
		i++
	}
	if i-introducerLen > maxParameterBytes {
		// The limit must not depend on where reads split, so a final byte that is already
		// here does not save the sequence. [Parser.skipParams] drops the rest of it.
		p.frame = overrunFrame
		return i, nil, true
	}
	if i >= len(b) {
		p.controlAt = i
		return 0, nil, false
	}
	final := b[i]
	if !ansi.Final(final) {
		// The byte that broke the sequence starts the next one.
		return i, nil, true
	}
	n = i + 1
	switch string(b[:n]) {
	case pasteOpen:
		p.frame = pasteFrame
		return n, nil, true
	case x10MouseIntro:
		p.frame = x10MouseFrame
		return n, nil, true
	}
	piece, _, valid := ansi.Next(string(b[:n]))
	if !valid || piece.Kind != ansi.Control || piece.Intermediates != "" {
		return n, nil, true
	}
	ps := parseParams(piece.Parameters)

	return n, p.controlEvent(ps, final), true
}

func (p *Parser) controlEvent(ps params, final byte) Event {
	// A private marker makes this a report, such as CSI ? 31 u.
	if ps.Marker() != 0 {
		event := ps.report(final)
		if _, ok := event.(KeyboardFlags); ok {
			p.keyboard = KittyKeyboard
		}
		return event
	}

	// A keystroke nobody pressed is worse than none, so every parameter must be
	// readable, even one that this form of key ignores.
	if !ps.Valid() {
		return nil
	}

	switch {
	case ps.Len() == 0 && final == focusInFinal:
		return FocusIn{}
	case ps.Len() == 0 && final == focusOutFinal:
		return FocusOut{}
	}

	switch final {
	case cursorReportFinal:
		if p.keyboard != XTermKeyboard {
			return nil
		}
		return ps.legacyF3()
	case kittyKeyFinal:
		return ps.extendedKey()
	case numberedKeyFinal:
		return ps.tildeKey(p.keyboard)
	case rxvtControl, rxvtControlShifted:
		return ps.numberedKey(p.keyboard, rxvtModifiers(final))
	case backtabFinal:
		// The Kitty protocol reports the same keystroke as Tab with Shift.
		return ps.modifiedKey(Tab, Shift, p.keyboard)
	default:
		code, ok := finalByteKeys[final]
		if !ok {
			return nil
		}
		return ps.modifiedKey(code, 0, p.keyboard)
	}
}

func rxvtModifiers(final byte) Mods {
	if final == rxvtControlShifted {
		return Ctrl | Shift
	}
	return Ctrl
}

func rxvtKeyNumber(body []byte) bool {
	if len(body) == 0 {
		return false
	}
	for _, c := range body {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// tildeKey also reads modifyOtherKeys, which the rxvt finals do not carry.
func (ps params) tildeKey(dialect KeyboardDialect) Event {
	if ps.At(keyField) == otherKeyNumber {
		return ps.otherKey()
	}
	return ps.numberedKey(dialect, 0)
}

func (ps params) numberedKey(dialect KeyboardDialect, extra Mods) Event {
	code, ok := tildeKeyNumbers[ps.At(keyField)]
	if !ok || ps.Group(keyField).Len() != 1 {
		return nil
	}
	return ps.functionalKey(code, extra, dialect)
}

// xterm's modifyOtherKeys reports a modified key without a sequence of its own, such as
// Shift+Enter, as CSI 27 ; modifiers ; character ~. Terminals and multiplexers may send
// it unrequested, so both dialects decode it. Its modifiers are always xterm's, as those
// of CSI u are always Kitty's.
const (
	otherKeyNumber    = 27
	otherKeyCharacter = textField
	otherKeyFields    = keyReportFields
)

func (ps params) otherKey() Event {
	if !ps.scalars(otherKeyFields) {
		return nil
	}
	mods, _, ok := ps.keyMeta(XTermKeyboard)
	if !ok {
		return nil
	}
	code, r, ok := characterKey(ps.At(otherKeyCharacter))
	if !ok {
		return nil
	}
	key := Key{Code: code, Rune: r, Mods: mods}
	if code == Character && mods.Has(Shift) {
		// xterm reports the character Shift produced, Kitty the key and its shifted
		// character. Without the layout, only the unshifted key of a letter is known.
		key.Rune, key.ShiftedRune = unicode.ToLower(r), r
	}
	return key
}

func characterKey(cp int) (Code, rune, bool) {
	r, ok := codePoint(cp)
	if !ok {
		return 0, 0, false
	}
	if code, named := controlCharacterKeys[r]; named {
		return code, 0, true
	}
	if unicode.IsControl(r) {
		return 0, 0, false
	}
	return Character, r, true
}

// Unknown private-use numbers are refused, because they would insert glyphs nobody
// typed. Zero names no key, in a report that carries only text.
func extendedKeyCode(num int) (Code, rune, bool) {
	if code, ok := kittyKeyNumbers[num]; ok {
		return code, 0, true
	}
	switch {
	case num >= kittyF1 && num <= kittyKeypadBegin:
		// Kitty numbers the function row and then the keypad consecutively.
		return F1 + Code(num-kittyF1), 0, true
	case num >= kittyFunctionKeysFrom && num <= kittyFunctionKeysTo:
		return 0, 0, false
	case num == 0:
		return Character, 0, true
	default:
		return characterKey(num)
	}
}
