package grid

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestEmojiPresentationMatchesUnicodeData(t *testing.T) {
	data, err := os.ReadFile("testdata/emoji-variation-sequences.txt")
	testcheck.NoError(t, err)
	bases := make(map[rune]bool)
	for line := range strings.SplitSeq(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || fields[1] != "FE0F" || fields[3] != "emoji" || fields[4] != "style;" {
			continue
		}
		value, parseErr := strconv.ParseInt(fields[0], 16, 32)
		if parseErr != nil || value < 0 || value > utf8.MaxRune {
			t.Fatalf("invalid Unicode base %q", fields[0])
		}
		base := rune(value)
		bases[base] = true
		if width := ClusterWidth(string(base) + "\ufe0f"); width != 2 {
			t.Errorf("Unicode emoji presentation %U has width %d, want 2", base, width)
		}
	}
	if len(bases) == 0 {
		t.Fatal("Unicode data supplied no emoji presentation sequences")
	}
	for base := rune(0); base <= utf8.MaxRune; base++ {
		if !utf8.ValidRune(base) || bases[base] {
			continue
		}
		plain := ClusterWidth(string(base))
		if got := ClusterWidth(string(base) + "\ufe0f"); got != plain {
			t.Fatalf("selector changed width of ineligible %U from %d to %d", base, plain, got)
		}
	}
}
