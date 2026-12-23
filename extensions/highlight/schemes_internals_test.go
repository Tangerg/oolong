package highlight

import (
	"slices"
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v2/styles"
)

func TestTheSchemesOnOfferAreTheOnesThatWork(t *testing.T) {
	names := Schemes()
	if !slices.IsSorted(names) {
		t.Fatalf("schemes are not sorted: %v", names)
	}
	if want := styles.Names(); len(names) != len(want) {
		t.Fatalf("%d schemes on offer, the dependency registers %d", len(names), len(want))
	}
	for _, name := range names {
		renderer, err := New(name)
		if err != nil {
			t.Fatalf("scheme %q on offer was refused: %v", name, err)
		}
		// Chroma registers schemes by lower-cased name.
		if got := renderer.resolved().Name; !strings.EqualFold(got, string(name)) {
			t.Errorf("scheme %q resolved to %q", name, got)
		}
	}
	if renderer, err := New(""); err != nil || renderer.resolved() != styles.Fallback {
		t.Errorf("the empty scheme gave %v, %v; want the fallback", renderer.resolved().Name, err)
	}
}
