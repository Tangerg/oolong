//go:build windows

package term

import (
	"context"
	"errors"
	"math"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
	xterm "golang.org/x/term"

	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestWakePrecedesReadyConsoleInput(t *testing.T) {
	input, err := windows.CreateEvent(nil, 1, 1, nil)
	testcheck.NoError(t, err)
	defer func() { _ = windows.CloseHandle(input) }()
	w, err := newInputReader(int(input))
	testcheck.NoError(t, err)
	defer w.close()
	testcheck.NoError(t, w.wake())
	testcheck.NoError(t, w.wake())
	if ready, waitErr := w.wait(); waitErr != nil || ready {
		t.Fatalf("input overtook a pending wake: ready=%t err=%v", ready, waitErr)
	}
	if ready, waitErr := w.wait(); waitErr != nil || !ready {
		t.Fatalf("input after wake: ready=%t err=%v", ready, waitErr)
	}
}

func TestNonConsoleInputCannotStartAnUninterruptibleRead(t *testing.T) {
	event, err := windows.CreateEvent(nil, 1, 0, nil)
	testcheck.NoError(t, err)
	defer func() {
		if closeErr := windows.CloseHandle(event); closeErr != nil {
			t.Error(closeErr)
		}
	}()
	w, err := newInputReader(int(event))
	testcheck.NoError(t, err)
	defer w.close()
	if result := w.read(nil); !errors.Is(result.err, errors.ErrUnsupported) {
		t.Fatalf("non-console read = %v, want unsupported", result.err)
	}
}

func TestConsoleInputUsesItsOwnNativeConsole(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestConsoleInputNativeHelper$", "-test.v") //nolint:gosec // G204: this test binary and fixed test-selection arguments are fixture-owned.
	cmd.Env = append(os.Environ(), "OOLONG_TERM_CONSOLE_TEST=1")
	// A separate console keeps injected records and mode changes away from the
	// developer's terminal. The timeout turns an accidentally blocking read into
	// a failing subprocess instead of hanging the test runner.
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE, HideWindow: true}
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("native console test: %v\n%s", err, output)
	}
}

func TestConsoleInputNativeHelper(t *testing.T) {
	if os.Getenv("OOLONG_TERM_CONSOLE_TEST") != "1" {
		return
	}
	name, err := windows.UTF16PtrFromString("CONIN$")
	testcheck.NoError(t, err)
	handle, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	testcheck.NoError(t, err)
	defer func() {
		if closeErr := windows.CloseHandle(handle); closeErr != nil {
			t.Error(closeErr)
		}
	}()
	state, err := xterm.MakeRaw(int(handle))
	testcheck.NoError(t, err)
	defer func() {
		if restoreErr := xterm.Restore(int(handle), state); restoreErr != nil {
			t.Error(restoreErr)
		}
	}()

	openInput := func(t *testing.T) *inputReader {
		t.Helper()
		testcheck.NoError(t, windows.FlushConsoleInputBuffer(handle))
		w, err := newInputReader(int(handle))
		testcheck.NoError(t, err)
		t.Cleanup(w.close)
		return w
	}
	t.Run("noncharacter record", func(t *testing.T) {
		w := openInput(t)
		writeConsoleRecords(t, handle, []consoleInputRecord{{eventType: 0x0010}})
		if result := w.read(nil); result.err != nil || len(result.data) != 0 {
			t.Fatalf("focus record = %q, %v", result.data, result.err)
		}
		testcheck.NoError(t, w.wake())
		if result := w.read(nil); result.err != nil || len(result.data) != 0 {
			t.Fatalf("wake after focus record = %q, %v", result.data, result.err)
		}
	})
	t.Run("wake preserves the next owner's input", func(t *testing.T) {
		w := openInput(t)
		writeConsoleRecords(t, handle, consoleCharacters("next"))
		testcheck.NoError(t, w.wake())
		if result := w.read(nil); result.err != nil || len(result.data) != 0 {
			t.Fatalf("wake overtaken by input: %q, %v", result.data, result.err)
		}
		readConsoleText(t, w, "next")
	})
	t.Run("Unicode tail needs no later key", func(t *testing.T) {
		w := openInput(t)
		want := strings.Repeat("界", 2047) + "😀\x1a"
		writeConsoleRecords(t, handle, consoleCharacters(want))
		readConsoleText(t, w, want)
	})
	t.Run("repeats outlive the ready OS queue", func(t *testing.T) {
		w := openInput(t)
		var mode uint32
		testcheck.NoError(t, windows.GetConsoleMode(handle, &mode))
		// A record queued before VT mode was enabled can carry a repeat count.
		// Preserve it without asking the now-empty kernel queue for another key.
		testcheck.NoError(t, windows.SetConsoleMode(handle, mode&^windows.ENABLE_VIRTUAL_TERMINAL_INPUT))
		record := consoleCharacter('r')
		record.key.repeatCount = 6000
		writeConsoleRecords(t, handle, []consoleInputRecord{record})
		testcheck.NoError(t, windows.SetConsoleMode(handle, mode))
		first := w.read(nil)
		if first.err != nil || len(first.data) == 0 || len(first.data) > readChunkBytes || !w.buffered() {
			t.Fatalf("first repeated chunk = %d bytes, %v, buffered=%t", len(first.data), first.err, w.buffered())
		}
		if firstText := string(first.data); firstText != strings.Repeat("r", len(first.data)) {
			t.Fatalf("first repeated chunk contains %q", firstText)
		}
		testcheck.NoError(t, windows.FlushConsoleInputBuffer(handle))
		readConsoleText(t, w, strings.Repeat("r", 6000-len(first.data)))
	})
}

func writeConsoleRecords(t *testing.T, handle windows.Handle, records []consoleInputRecord) {
	t.Helper()
	if len(records) == 0 || uint64(len(records)) > math.MaxUint32 {
		t.Fatalf("console record count %d is outside the nonempty DWORD range", len(records))
	}
	proc := windows.NewLazySystemDLL("kernel32.dll").NewProc("WriteConsoleInputW")
	testcheck.NoError(t, proc.Find())
	var written uint32
	//nolint:gosec // G103: verified INPUT_RECORD layout and uint32 result storage remain live through this synchronous fixture call.
	result, _, err := proc.Call(uintptr(handle), uintptr(unsafe.Pointer(&records[0])),
		uintptr(len(records)), uintptr(unsafe.Pointer(&written)))
	if result == 0 || uint64(written) != uint64(len(records)) {
		t.Fatalf("write console records = %d/%d, %v", written, len(records), err)
	}
}

func readConsoleText(t *testing.T, w *inputReader, want string) {
	t.Helper()
	var got strings.Builder
	for got.Len() < len(want) {
		result := w.read(nil)
		if result.err != nil || len(result.data) > readChunkBytes || !utf8.Valid(result.data) {
			t.Fatalf("console chunk = %d bytes, %v", len(result.data), result.err)
		}
		got.Write(result.data)
	}
	if got.String() != want {
		t.Fatalf("console text = %q, want %q", got.String(), want)
	}
}
