package base

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/text"
)

// Trigger is what opens a completion: the characters that begin a token, and where
// they count as beginning one.
type Trigger struct {
	Prefix  string
	AtStart bool
}

// Token is the run of text a completion is being offered for.
type Token struct {
	// Line distinguishes identical ranges in a multiline editor. TokenAt reads one line.
	Line int
	// Start and End are the byte range in the line that accepting a candidate
	// replaces: everything after the prefix, through the end of the token. The prefix
	// itself stays where it is — it is what the user typed to ask for the completion,
	// not part of the answer.
	Start, End int
	// Query is that range up to the cursor, which is what candidates are matched
	// against. What is after the cursor is replaced but not matched: a cursor put back
	// into the middle of a word is a request to reconsider its beginning.
	Query string
	// Trigger is what opened the token, so that a caller offering several can tell
	// which kind of thing is being asked for.
	Trigger Trigger
}

// TokenAt finds the token the cursor is inside, if any. The rightmost trigger before
// the cursor wins, so a file mentioned inside a command completes as a file.
//
// A token ends at the first space after it, which is the one rule general enough to
// be worth having: anything more — a path that may contain spaces, a quote that
// protects them — is the caller's grammar and not a terminal library's.
// Invalid UTF-8, out-of-range cursors and partial graphemes have no token. Both
// the query and replacement range must preserve the editor's text boundaries.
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

	// For repeated triggers, walk the graphemes once. Looking backwards
	// at every occurrence could repeatedly parse the same regional indicators.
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

// A confirmed grapheme boundary starts a fresh segmentation context.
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

// TokenAtCursor reads the token on the current line. Masked text and tokens intersecting atomic elements are never offered.
func (e *Editor) TokenAtCursor(triggers ...Trigger) (Token, bool) {
	s := e.Session()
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

// PrefixStart is the byte offset including the trigger, in the token's line.
func (t Token) PrefixStart() int { return t.Start - len(t.Trigger.Prefix) }

// EndsLine reports whether the replacement reaches the end of its logical line.
func (t Token) EndsLine(e *Editor) bool {
	lines := e.Session().lines
	return t.Line >= 0 && t.Line < len(lines) && t.End == len(lines[t.Line])
}

// clone owns every string a caller supplied, so an offer cannot retain a much
// larger buffer it was sliced from.
func (t Token) clone() Token {
	t.Query = strings.Clone(t.Query)
	t.Trigger.Prefix = strings.Clone(t.Trigger.Prefix)
	return t
}
