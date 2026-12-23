package text

import (
	"iter"
	"strings"
	"unicode/utf8"
)

// Printable cleans one line of text that will be stored. It removes controls other than tabs,
// newlines included, and puts a replacement character for each malformed byte.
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

// NormalizeLineEndings turns CRLF and CR into LF.
func NormalizeLineEndings(s string) string {
	if strings.IndexByte(s, '\r') < 0 {
		return s
	}
	return lineEndings.Replace(s)
}

// LogicalLines splits s at LF, CRLF and CR. A final line ending leaves an empty line after it,
// so an empty s is one empty line.
func LogicalLines(s string) iter.Seq[string] {
	return strings.SplitSeq(NormalizeLineEndings(s), "\n")
}

// SingleLine puts one space for each line ending.
func SingleLine(s string) string {
	if !strings.ContainsAny(s, "\n\r") {
		return s
	}
	return lineEndingsAsSpace.Replace(s)
}
