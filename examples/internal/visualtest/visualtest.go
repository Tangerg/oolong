// Package visualtest runs an example and compares its screen with a file.
package visualtest

import (
	"bytes"
	"context"
	"flag"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/uitest"
	"github.com/Tangerg/oolong/ui/uitest/ptytest"
)

var update = flag.Bool("update", false, "update visual golden files")

const captureTimeout = 5 * time.Second

// Host is a [uitest.Host] that also reports the colors of the terminal.
type Host struct {
	*uitest.Host
	ground grid.Ground
}

// Config has the size in cells, which must be positive. Without Ground the colors of the
// terminal are unknown.
type Config struct {
	Width, Height int
	Ground        grid.Ground
}

func New(tb testing.TB, config Config) *Host {
	tb.Helper()
	return &Host{
		Host:   uitest.New(tb, uitest.Config{Width: config.Width, Height: config.Height}),
		ground: config.Ground,
	}
}

func (h *Host) Ground() grid.Ground { return h.ground }

// Capture is the screen as rows of text and the bytes that drew it.
type Capture struct {
	Rows     []string
	Encoding string
}

// Capture repaints and decodes all output so far, so that leftovers of earlier frames show
// up too.
func (h *Host) Capture(tb testing.TB) Capture {
	tb.Helper()
	ctx, cancel := context.WithTimeout(tb.Context(), captureTimeout)
	defer cancel()
	snapshot, err := h.Repaint(ctx)
	if err != nil {
		tb.Fatalf("visualtest: repaint: %v", err)
	}
	screen, err := ptytest.DecodeScreen(ptytest.Size{Cols: snapshot.Width, Rows: snapshot.Height}, snapshot.Frames)
	if err != nil {
		tb.Fatalf("visualtest: interpret frames: %v", err)
	}
	return Capture{Rows: screen.Rows(), Encoding: snapshot.Frame}
}

// Match ignores trailing spaces and trailing blank rows. With -update it writes the file
// instead.
func Match(tb testing.TB, path string, rows []string) {
	tb.Helper()
	if path == "" {
		tb.Fatal("visualtest: empty golden path")
	}
	got := format(rows)
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil { //nolint:gosec // Test-owned source fixture needs source permissions.
			tb.Fatalf("visualtest: update %s: %v", path, err)
		}
		tb.Logf("updated %s", path)
		return
	}
	want, err := os.ReadFile(path) //nolint:gosec // Golden path is test-owned source, not external input.
	if err != nil {
		tb.Fatalf("visualtest: read %s: %v", path, err)
	}
	if !bytes.Equal(got, want) {
		tb.Fatalf("visual screen differs from %s\n\ngot:\n%s\nwant:\n%s",
			path, got, want)
	}
}

func format(rows []string) []byte {
	rows = append([]string(nil), rows...)
	for i := range rows {
		rows[i] = strings.TrimRight(rows[i], " ")
	}
	for len(rows) > 0 && rows[len(rows)-1] == "" {
		rows = rows[:len(rows)-1]
	}
	if len(rows) == 0 {
		return nil
	}
	return []byte(strings.Join(rows, "\n") + "\n")
}
