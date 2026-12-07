package text

import (
	"iter"
	"strings"
	"unicode/utf8"
)

// Printable cleans one logical line before layout so measurement, byte offsets,
// and drawing agree. Tabs remain for layout; other controls, including newlines,
// are removed. Each malformed UTF-8 byte becomes a replacement rune.
func Printable(s string) string {
	if utf8.ValidString(s) && !strings.ContainsFunc(s, droppedRune) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if !droppedRune(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

var (
	lineEndings        = strings.NewReplacer("\r\n", "\n", "\r", "\n")
	lineEndingsAsSpace = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ")
)

// NormalizeLineEndings turns CRLF and lone CR into LF. Every source format reads
// lines the same way, so a document written on any platform splits into the same
// lines everywhere it is parsed or edited. Source without CR is returned as is:
// a replacer with two patterns copies its whole input even when nothing matches.
func NormalizeLineEndings(s string) string {
	if strings.IndexByte(s, '\r') < 0 {
		return s
	}
	return lineEndings.Replace(s)
}

// LogicalLines splits plain source at LF, CRLF and CR. Empty source yields one
// empty line, and a final line ending leaves an empty line after it.
func LogicalLines(s string) iter.Seq[string] {
	return strings.SplitSeq(NormalizeLineEndings(s), "\n")
}

// SingleLine turns each line ending into one space, so text from several source
// lines reads as one line without joining the words on either side of a break.
func SingleLine(s string) string {
	if !strings.ContainsAny(s, "\n\r") {
		return s
	}
	return lineEndingsAsSpace.Replace(s)
}
