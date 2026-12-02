package highlight

import (
	"slices"
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v2/styles"
)

// What a program offers a user is what will be accepted: every listed scheme is
// one the dependency registers, in sorted order, and New resolves it to itself
// rather than to the fallback an unknown name receives.
func TestTheSchemesOnOfferAreTheOnesThatWork(t *testing.T) {
	names := Schemes()
	if !slices.IsSorted(names) {
		t.Fatalf("schemes are not sorted: %v", names)
	}
	if want := styles.Names(); len(names) != len(want) {
		t.Fatalf("%d schemes on offer, the dependency registers %d", len(names), len(want))
	}
	for _, name := range names {
		// The registry keys schemes by lower-cased name.
		if got := New(name).resolved().Name; !strings.EqualFold(got, string(name)) {
			t.Errorf("scheme %q resolved to %q", name, got)
		}
	}
	if New("no such scheme").resolved() != styles.Fallback {
		t.Error("an unknown scheme did not select the fallback")
	}
}
