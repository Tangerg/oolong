package ptytest_test

import (
	"slices"
	"testing"

	"github.com/Tangerg/oolong/ui/internal/testcheck"
	"github.com/Tangerg/oolong/ui/uitest/ptytest"
)

func TestScreenGraphemesAreIndependentOfEveryByteBoundary(t *testing.T) {
	for _, source := range []string{"é", "👩‍💻", "🇦🇧", "ab☺️", "abc👩‍💻", "é\x1b[2;1Hend"} {
		full, _ := ptytest.NewScreen(ptytest.Size{Cols: 4, Rows: 3})
		testcheck.NoError(t, full.Apply([]byte(source)))
		testcheck.NoError(t, full.Flush())
		for at := 0; at <= len(source); at++ {
			screen, _ := ptytest.NewScreen(ptytest.Size{Cols: 4, Rows: 3})
			for _, part := range []string{source[:at], source[at:]} {
				testcheck.NoError(t, screen.Apply([]byte(part)))
			}
			testcheck.NoError(t, screen.Flush())
			if !slices.Equal(screen.Rows(), full.Rows()) {
				t.Fatalf("%q split %d: %q != %q", source, at, screen.Rows(), full.Rows())
			}
		}
	}
}
