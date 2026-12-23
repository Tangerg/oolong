package base

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/text"
)

// Trigger is text that starts a completion, such as "@". With AtStart it counts only at the
// start of a line.
type Trigger struct {
	Prefix  string
	AtStart bool
}

// Token is the part of a line that a completion is offered for.
type Token struct {
	// Line is set by [Editor.TokenAtCursor]. [TokenAt] sees only one line.
	Line int
	// Start and End are the bytes that the completion replaces: everything behind the
	// prefix up to the end of the token.
	Start, End int
	// Query is the text between the prefix and the cursor.
	Query   string
	Trigger Trigger
}

// TokenAt returns the token that the cursor, a byte offset, is in. The last trigger before
// the cursor counts, unless it is inside a word. The token ends at the next space. Invalid
// UTF-8 and a cursor inside a grapheme cluster have no token.
func TokenAt(line string, cursor int, triggers ...Trigger) (Token, bool) {
	if len(triggers) == 0 || cursor <= 0 || cursor > len(line) {
		return Token{}, false
	}
	best, at := Token{}, -1
	for _, trigger := range triggers {
		if trigger.Prefix == "" {
			continue
		}
		opened := trigger.opening(line[:cursor])
		if opened < 0 || opened < at {
			continue
		}
		start := opened + len(trigger.Prefix)
		end := tokenEnd(line, start)
		if cursor > end || !text.IsClusterBoundary(line, end) {
			continue
		}
		best, at = Token{
			Start:   start,
			End:     end,
			Query:   line[start:cursor],
			Trigger: trigger,
		}, opened
	}
	if at < 0 || !utf8.ValidString(line) || !text.IsClusterBoundary(line, cursor) {
		return Token{}, false
	}
	return best, true
}

func (t Trigger) opening(before string) int {
	if t.AtStart {
		if strings.HasPrefix(before, t.Prefix) && text.IsClusterBoundary(before, len(t.Prefix)) {
			return 0
		}
		return -1
	}
	first := strings.Index(before, t.Prefix)
	if first < 0 {
		return -1
	}
	if !strings.Contains(before[first+1:], t.Prefix) {
		if text.IsClusterBoundary(before, first) && t.opens(before[text.PrevCluster(before, first):first], before[first:]) {
			return first
		}
		return -1
	}

	// Walk the clusters once. Checking each occurrence by itself could parse the same run
	// of regional indicators many times.
	best := -1
	var previous string
	for at, cluster := range text.Clusters(before) {
		if len(cluster) <= len(t.Prefix) && strings.HasPrefix(before[at:], t.Prefix) && t.opens(previous, before[at:]) {
			best = at
		}
		previous = cluster
	}
	return best
}

// opens relies on a cluster boundary before suffix, so that suffix can be checked alone.
func (t Trigger) opens(previous, suffix string) bool {
	return !text.ClassOf(previous).InWord() && text.IsClusterBoundary(suffix, len(t.Prefix))
}

func tokenEnd(line string, start int) int {
	for end := start; end < len(line); {
		r, size := utf8.DecodeRuneInString(line[end:])
		if unicode.IsSpace(r) {
			return end
		}
		end += size
	}
	return len(line)
}

// TokenAtCursor returns the token at the cursor. There is none with a selection, in masked
// text and where the token would touch an element.
func (e *Editor) TokenAtCursor(triggers ...Trigger) (Token, bool) {
	s := e.session
	if _, _, selected := e.Selection(); selected || e.Mask() != "" || e.caret.Line < 0 || e.caret.Line >= len(s.lines) {
		return Token{}, false
	}
	token, ok := TokenAt(s.lines[e.caret.Line], e.caret.Byte, triggers...)
	if !ok {
		return Token{}, false
	}
	token.Line = e.caret.Line
	if _, overlap := s.elementIn(token.Line, token.PrefixStart(), token.End); overlap {
		return Token{}, false
	}
	return token, true
}

// PrefixStart returns where the trigger starts in the line.
func (t Token) PrefixStart() int { return t.Start - len(t.Trigger.Prefix) }

// EndsLine reports whether the token reaches the end of its line in e.
func (t Token) EndsLine(e *Editor) bool {
	lines := e.session.lines
	return t.Line >= 0 && t.Line < len(lines) && t.End == len(lines[t.Line])
}

// clone keeps a short query from holding on to a long line.
func (t Token) clone() Token {
	t.Query = strings.Clone(t.Query)
	t.Trigger.Prefix = strings.Clone(t.Trigger.Prefix)
	return t
}
