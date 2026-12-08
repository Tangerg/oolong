package grapheme

import (
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/clipperhouse/uax29/v2/graphemes"
)

func TestValidationWindowsPreserveUnicodeBoundaries(t *testing.T) {
	for _, sequence := range []string{
		"\r\n",
		"a\u0301",
		"👩‍💻",
		"🇨🇳🇬",
		"🇨🇳🇬🇧",
		"\u0600a",
		"\u0915\u094d\u0915",
		"a" + strings.Repeat("\u0301", initialValidationBytes*initialValidationBytes),
	} {
		for padding := 0; padding <= initialValidationBytes+utf8.UTFMax; padding++ {
			source := strings.Repeat("x", padding) + sequence + strings.Repeat("y", initialValidationBytes) + sequence + "z"
			assertUnicodeSegmentation(t, source)
		}
	}
}

func TestMalformedBytesCloseValidationWindows(t *testing.T) {
	for padding := 0; padding <= initialValidationBytes+utf8.UTFMax; padding++ {
		prefix := strings.Repeat("x", padding) + "👩‍💻"
		source := prefix + "\xe2\u0301\ufffdz"
		iterator := New(source)
		for iterator.Next() && iterator.Start() < len(prefix) {
			if !utf8.ValidString(iterator.Value()) {
				t.Fatalf("padding %d: valid prefix absorbed corruption: %q", padding, iterator.Value())
			}
		}
		offset := len(prefix)
		for _, want := range []string{"\xe2", "\u0301", "\ufffd", "z"} {
			if iterator.Start() != offset || iterator.Value() != want {
				t.Fatalf("padding %d: cluster = %q at %d, want %q at %d", padding, iterator.Value(), iterator.Start(), want, offset)
			}
			offset += len(want)
			if more := iterator.Next(); more != (offset < len(source)) {
				t.Fatalf("padding %d: Next at %d = %t", padding, offset, more)
			}
		}
	}
}

// The runes the fast path lets stand alone are checked against the segmentation
// tables rather than trusted: beside ASCII of every break class and beside each
// other, each must form a cluster of its own in either order, and each must have
// the encoding standaloneSize looks for.
func TestStandaloneRunesNeverJoinSimpleNeighbours(t *testing.T) {
	neighbours := []string{"a", " ", "\t", "\n", "\r", "\x01", "\x7f", "\u4e2d", "\u3400", "\uff0c", "\u3001"}
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if !Standalone(r) {
			continue
		}
		if encoded := string(r); len(encoded) != 3 || encoded[0] < 0xE2 || encoded[0] > 0xEF {
			t.Fatalf("standalone %U is not three bytes led by E2 through EF, so standaloneSize never sees it", r)
		}
		for _, neighbour := range append(neighbours, string(r)) {
			for _, pair := range []string{string(r) + neighbour, neighbour + string(r)} {
				clusters := graphemes.FromString(pair)
				count := 0
				for clusters.Next() {
					count++
				}
				if count != 2 {
					t.Fatalf("%q segments into %d clusters, want 2", pair, count)
				}
			}
		}
	}
}

func FuzzValidUTF8MatchesUnicodeSegmentation(f *testing.F) {
	for _, source := range []string{
		"", "plain ASCII", "中👩‍💻ｶﾞ", "\r\n", "🇨🇳🇬🇧", "\u0600a", "\u0915\u094d\u0915",
		"中文，标点。", "中\u0301文", "中\u200d文", "文\ufe0f", "、\u3099", "a中b\r\n文", "中\U000e0100",
		strings.Repeat("x", initialValidationBytes-1) + "a" + strings.Repeat("\u0301", initialValidationBytes),
	} {
		f.Add(source)
	}
	f.Fuzz(func(t *testing.T, source string) {
		assertUnicodeSegmentation(t, strings.ToValidUTF8(source, string(utf8.RuneError)))
	})
}

// Malformed bytes are clusters of their own and split the valid runs around them,
// each of which segments as uax29 segments it alone.
func FuzzMalformedBytesSplitValidRuns(f *testing.F) {
	for _, source := range []string{
		"\xe2\u0301\ufffdz", "\u4e2d\xff\u6587", "a\xe4\xb8\u4e2d", "\U0001f469\u200d\U0001f4bb\xe2\u0301\u4e2d",
		"\xff\xfe", "\u300a\xc0\u300b\r\xff\n", "\u4e2d\u0301\xe4\u6587\ufe0f",
	} {
		f.Add(source)
	}
	f.Fuzz(func(t *testing.T, source string) {
		var want []string
		for rest := source; rest != ""; {
			run := len(rest)
			for at, r := range rest {
				if r == utf8.RuneError && !strings.HasPrefix(rest[at:], "\ufffd") {
					run = at
					break
				}
			}
			for clusters := graphemes.FromString(rest[:run]); clusters.Next(); {
				want = append(want, clusters.Value())
			}
			if run < len(rest) {
				want = append(want, rest[run:run+1])
				run++
			}
			rest = rest[run:]
		}
		var got []string
		for iterator := New(source); iterator.Next(); {
			got = append(got, iterator.Value())
		}
		if !slices.Equal(got, want) {
			t.Fatalf("source %q: clusters %q, want %q", source, got, want)
		}
	})
}

func assertUnicodeSegmentation(t *testing.T, source string) {
	t.Helper()
	got := New(source)
	want := graphemes.FromString(source)
	for got.Next() {
		if !want.Next() || got.Start() != want.Start() || got.End() != want.End() || got.Value() != want.Value() {
			t.Fatalf("source %q: cluster = %q at [%d,%d), want %q at [%d,%d)",
				source, got.Value(), got.Start(), got.End(), want.Value(), want.Start(), want.End())
		}
	}
	if want.Next() {
		t.Fatalf("source %q: stopped before cluster %q at %d", source, want.Value(), want.Start())
	}
}
