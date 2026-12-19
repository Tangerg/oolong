//go:build unix

package term_test

import (
	"image"
	"os"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestCellSizeRequiresTwoPositivePixelDimensions(t *testing.T) {
	_, replica := pty(t)
	fd := int(replica.Fd())
	tty, err := term.OpenOn(replica, replica, term.Config{}, nil)
	testcheck.NoError(t, err)
	t.Cleanup(func() { _ = tty.Close() })
	for _, tc := range []struct {
		width uint16
		want  image.Point
		known bool
	}{{width: 1}, {width: 800, want: image.Pt(10, 20), known: true}} {
		size := &unix.Winsize{Row: 24, Col: 80, Xpixel: tc.width, Ypixel: 480}
		testcheck.NoError(t, unix.IoctlSetWinsize(fd, unix.TIOCSWINSZ, size))
		if got, known := tty.CellSize(); got != tc.want || known != tc.known {
			t.Fatalf("terminal reports %+v: cell size %v, %v; want %v, %v", size, got, known, tc.want, tc.known)
		}
	}
}

func TestResizeReportsChangedPixelGeometryAtTheSameCellCount(t *testing.T) {
	_, replica := pty(t)
	fd := int(replica.Fd())
	size := unix.Winsize{Row: 24, Col: 80, Xpixel: 640, Ypixel: 384}
	testcheck.NoError(t, unix.IoctlSetWinsize(fd, unix.TIOCSWINSZ, &size))
	tty, err := term.OpenOn(replica, replica, term.Config{}, nil)
	testcheck.NoError(t, err)
	t.Cleanup(func() { testcheck.NoError(t, tty.Close()) })
	<-tty.Input().Events()
	for _, pixels := range []uint16{1280, 0, 640} {
		size.Xpixel = pixels
		testcheck.NoError(t, unix.IoctlSetWinsize(fd, unix.TIOCSWINSZ, &size))
		testcheck.NoError(t, unix.Kill(os.Getpid(), unix.SIGWINCH))
		select {
		case event := <-tty.Input().Events():
			if event != (input.Resize{Width: 80, Height: 24}) {
				t.Fatalf("resize at %d pixels = %#v", pixels, event)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("no resize after changing pixel width to %d", pixels)
		}
	}
}
