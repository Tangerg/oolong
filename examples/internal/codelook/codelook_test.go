package codelook_test

import (
	"testing"

	"github.com/Tangerg/oolong/examples/internal/codelook"
	"github.com/Tangerg/oolong/ui/core/grid"
)

// A scheme's text is drawn on the terminal's own background, so its brightness
// has to match that background or the code is unreadable.
func TestCodeIsColoredForTheGroundItSitsOn(t *testing.T) {
	for _, test := range []struct {
		name   string
		ground grid.Ground
		light  bool
	}{
		{"undescribed", grid.Ground{}, false},
		{"dark", grid.Ground{BG: grid.RGBColor(0x10, 0x10, 0x10)}, false},
		{"light", grid.Ground{BG: grid.RGBColor(0xfa, 0xfa, 0xfa)}, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			code, err := codelook.New(test.ground)
			if err != nil {
				t.Fatal(err)
			}
			pane, ok := code.Background()
			if !ok || pane.RGB().Dark() == test.light {
				t.Fatalf("on a %s ground the scheme expects to sit on %v", test.name, pane.RGB())
			}
		})
	}
}
