package ansi

import "strconv"

const (
	CSI = escapeText + string(rune(ControlIntroducer))
	// ST is the string terminator. Its C1 form is a UTF-8 continuation byte, so it is
	// never emitted.
	ST = escapeText + string(rune(stringTerminatorFinal))
)

// Function is the final byte that selects a control function.
type Function byte

const (
	CUU     Function = 'A'
	CUD     Function = 'B'
	CUF     Function = 'C'
	CUB     Function = 'D'
	CHA     Function = 'G'
	CUP     Function = 'H'
	ED      Function = 'J'
	EL      Function = 'K'
	SU      Function = 'S'
	SD      Function = 'T'
	DA      Function = 'c'
	VPA     Function = 'd'
	HVP     Function = 'f'
	SM      Function = 'h'
	RM      Function = 'l'
	SGR     Function = 'm'
	DECSTBM Function = 'r'
)

// AppendCSI appends a control sequence. Omitted parameters take the function's
// protocol default.
func AppendCSI(dst []byte, function Function, params ...int) []byte {
	dst = append(dst, CSI...)
	for i, param := range params {
		if i > 0 {
			dst = append(dst, ';')
		}
		dst = strconv.AppendInt(dst, int64(param), 10)
	}
	return append(dst, byte(function))
}

// Mode is a DEC private mode.
type Mode uint16

const (
	// ModeAutoWrap is DECAWM.
	ModeAutoWrap Mode = 7
	// ModeCursorVisible is DECTCEM.
	ModeCursorVisible Mode = 25
	// ModeAnyEventMouse also reports motion without a button.
	ModeAnyEventMouse Mode = 1003
	ModeFocusReports  Mode = 1004
	// ModeSGRMouse is the only encoding of coordinates past column 223.
	ModeSGRMouse           Mode = 1006
	ModeAltScreen          Mode = 1049
	ModeBracketedPaste     Mode = 2004
	ModeSynchronizedOutput Mode = 2026
)

// Set is the sequence that turns m on.
func (m Mode) Set() string { return m.sequence(SM) }

// Reset is the sequence that turns m off.
func (m Mode) Reset() string { return m.sequence(RM) }

func (m Mode) sequence(function Function) string {
	return CSI + string(rune(DECPrivate)) + strconv.Itoa(int(m)) + string(function)
}

// DECPrivate begins the parameter section of a DEC private sequence.
const DECPrivate = '?'
