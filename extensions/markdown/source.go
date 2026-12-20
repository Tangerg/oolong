package markdown

import (
	"bytes"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/text"
)

// A stream resumes only at complete lines. The raw prefix is the proof
// that it can resume. Only the remaining input needs normalization.
type sourceWindow struct {
	raw      string
	start    int // first raw byte after the prefix
	replayed int // bytes from the prefix at the front of the parser input
}

func (w *sourceWindow) after(prefix *settledPrefix) []byte {
	rest := w.raw[len(prefix.source):]
	// The LF of a CRLF pair can arrive in the following chunk.
	if strings.HasSuffix(prefix.source, "\r") {
		rest = strings.TrimPrefix(rest, "\n")
	}
	w.start = len(w.raw) - len(rest)
	w.replayed = len(prefix.opening)
	tail := normalizeSource(rest)
	input := make([]byte, 0, w.replayed+len(tail))
	input = append(input, prefix.opening...)
	return append(input, tail...)
}

// through returns the original prefix up to a parser line boundary.
// Normalization preserves line count even when it changes byte lengths.
func (w *sourceWindow) through(parsed []byte) string {
	consumed := parsed[w.replayed:]
	rest := w.raw[w.start:]
	if len(rest) >= len(consumed) && rest[:len(consumed)] == string(consumed) {
		return w.raw[:w.start+len(consumed)]
	}
	for range bytes.Count(consumed, []byte{'\n'}) {
		end := strings.IndexAny(rest, "\r\n")
		if rest[end] == '\r' {
			rest = strings.TrimPrefix(rest[end+1:], "\n")
		} else {
			rest = rest[end+1:]
		}
	}
	return w.raw[:len(w.raw)-len(rest)]
}

// CommonMark normalization precedes parsing so code, references and
// extension bodies share the same characters and offsets.
func normalizeSource(source string) string {
	const replacement = string(utf8.RuneError)
	if !utf8.ValidString(source) {
		source = strings.ToValidUTF8(source, replacement)
	}
	if strings.IndexByte(source, 0) >= 0 {
		source = strings.ReplaceAll(source, "\x00", replacement)
	}
	return text.NormalizeLineEndings(source)
}
