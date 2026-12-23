package base

import (
	"testing"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/text"
)

func TestEditSessionMapsCursorThroughDocumentReplacement(t *testing.T) {
	for _, tc := range []struct {
		name          string
		before, after string
		at, want      int
	}{
		{"same-length rewrite", "helloX world", "HELLOX WORLD", 6, 6},
		{"prefix insertion boundary", "world", "hello world", 0, 6},
		{"prefix inserted", "world", "hello world", 3, 9},
		{"suffix insertion boundary", "hello", "hello!", 5, 6},
		{"prefix removed", "hello world", "world", 9, 3},
		{"replacement shrinks", "abXXcd", "abYcd", 4, 3},
		{"combining form composed", "e\u0301x", "éx", len("e\u0301"), len("é")},
		{"changed interval lands inside a rune", "0000", "00˱", 3, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := mappedSessionOffset(tc.before, tc.after, tc.at); got != tc.want {
				t.Fatalf("reconciled offset = %d, want %d", got, tc.want)
			}
		})
	}
}

func FuzzEditSessionMapsCursorToRuneBoundary(f *testing.F) {
	f.Add("0000", "00˱", 3)
	f.Add("ab", "a👩‍💻b", 1)
	f.Add("e\u0301x", "éx", len("e\u0301"))

	f.Fuzz(func(t *testing.T, before, after string, at int) {
		const limit = 512
		if len(before) > limit {
			before = before[:limit]
		}
		if len(after) > limit {
			after = after[:limit]
		}
		session := NewEditSession(EditSessionConfig{})
		before = session.canonicalText(before)
		after = session.canonicalText(after)

		got := mappedSessionOffset(before, after, at)
		if got < 0 || got > len(after) {
			t.Fatalf("reconciled offset = %d, outside [0,%d]", got, len(after))
		}
		if got < len(after) && !utf8.RuneStart(after[got]) {
			t.Fatalf("reconciled offset = %d, inside UTF-8 encoding %q", got, after)
		}
	})
}

// Exercise the real shared-document path: a second editor observes the session
// replacement, maps its caret and snaps that caret through the text primitives.
func mappedSessionOffset(before, after string, at int) int {
	session := NewEditSession(EditSessionConfig{Initial: before})
	view := NewEditor(EditorConfig{Session: session})
	position := session.caretAt(min(max(at, 0), len(before)))
	view.SetCursor(text.Position{Line: position.Line, Byte: position.Byte})
	session.Reset(after)
	line, byteOffset := view.Cursor().Line, view.Cursor().Byte
	return session.offsetOf(text.Position{Line: line, Byte: byteOffset})
}
