//go:build windows

package term

import (
	"errors"
	"os"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestTerminalOutputOwnsConsoleModeOnlyWhileActive(t *testing.T) {
	// An inactive screen buffer keeps the test away from the real display.
	create := windows.NewLazySystemDLL("kernel32.dll").NewProc("CreateConsoleScreenBuffer")
	const consoleTextmodeBuffer = 1
	h, _, err := create.Call(windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, 0, consoleTextmodeBuffer, 0)
	if windows.Handle(h) == windows.InvalidHandle {
		if errors.Is(err, windows.ERROR_INVALID_HANDLE) {
			t.Skip("a Windows console is required for a private screen buffer")
		}
		t.Fatalf("create.Call: %v", err)
	}
	file := os.NewFile(h, "private console buffer")
	t.Cleanup(func() { _ = file.Close() })
	const original = windows.ENABLE_WRAP_AT_EOL_OUTPUT
	testcheck.NoError(t, windows.SetConsoleMode(windows.Handle(h), original))
	o, err := newTerminalOutput(file)
	testcheck.NoError(t, err)
	assertMode := func(want uint32) {
		t.Helper()
		var mode uint32
		if err := windows.GetConsoleMode(windows.Handle(h), &mode); err != nil || mode != want {
			t.Fatalf("console mode = %#x, %v; want %#x", mode, err, want)
		}
	}
	const active = original | windows.ENABLE_PROCESSED_OUTPUT | windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING | windows.DISABLE_NEWLINE_AUTO_RETURN
	assertMode(active)
	testcheck.NoError(t, o.active(false))
	assertMode(original)
	testcheck.NoError(t, o.active(true))
	assertMode(active)
}
