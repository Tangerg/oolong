//go:build windows

package term

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// inputReader takes console records without blocking, because a blocked ReadConsole
// cannot be interrupted. A record may hold no text at all.
type inputReader struct {
	// console is false for a pipe, which read refuses.
	input   windows.Handle
	console bool
	// signal resets itself, so a wake-up that comes before the wait is kept for it.
	signal windows.Handle

	mu sync.Mutex

	records [128]consoleInputRecord
	text    consoleText
}

var readConsoleInputEx = windows.NewLazySystemDLL("kernel32.dll").NewProc("ReadConsoleInputExW")

// The compiler checks the layout of INPUT_RECORD, whose union starts at byte four.
var (
	_ [20]byte = [unsafe.Sizeof(consoleInputRecord{})]byte{}
	_ [4]byte  = [unsafe.Offsetof(consoleInputRecord{}.key)]byte{}
)

func newInputReader(fd int) (*inputReader, error) {
	if err := readConsoleInputEx.Find(); err != nil {
		return nil, fmt.Errorf("term: find nonblocking console input: %w", err)
	}
	input := windows.Handle(fd)
	var mode uint32
	console := windows.GetConsoleMode(input, &mode) == nil

	event, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		return nil, fmt.Errorf("term: an event to wake the reader: %w", err)
	}
	return &inputReader{input: input, console: console, signal: event}, nil
}

func (r *inputReader) interruptible() bool { return r.console }

func (r *inputReader) buffered() bool { return len(r.text.records) > 0 }

func (r *inputReader) read(*os.File, *writeHistory) readResult {
	if !r.console {
		return readResult{at: time.Now(), err: fmt.Errorf("term: input is not a console: %w", errors.ErrUnsupported)}
	}
	if r.buffered() {
		return r.text.read()
	}
	ready, err := r.wait()
	if err != nil || !ready {
		return readResult{at: time.Now(), err: err}
	}
	var count uint32
	const consoleReadNowait = 0x0002
	//nolint:gosec // G103: the checked INPUT_RECORD layout and uint32 count remain live through this synchronous kernel call.
	result, _, cause := readConsoleInputEx.Call(
		uintptr(r.input),
		uintptr(unsafe.Pointer(&r.records[0])),
		uintptr(len(r.records)),
		uintptr(unsafe.Pointer(&count)),
		consoleReadNowait,
	)
	at := time.Now()
	if result == 0 {
		if errors.Is(cause, windows.ERROR_SUCCESS) {
			cause = errors.New("console read failed without an error code")
		}
		return readResult{at: at, err: fmt.Errorf("term: read console input: %w", cause)}
	}
	if count > uint32(len(r.records)) {
		return readResult{at: at, err: fmt.Errorf("term: console returned %d records into a %d-record buffer", count, len(r.records))}
	}
	r.text.records = r.records[:count]
	r.text.at = at
	return r.text.read()
}

func (r *inputReader) reset() { r.text.reset() }

func (r *inputReader) wait() (bool, error) {
	// The first ready handle wins, so a wake-up comes before more records.
	which, err := windows.WaitForMultipleObjects([]windows.Handle{r.signal, r.input}, false, windows.INFINITE)
	if err != nil {
		return false, fmt.Errorf("term: watch the terminal: %w", err)
	}
	switch which {
	case windows.WAIT_OBJECT_0:
		return false, nil
	case windows.WAIT_OBJECT_0 + 1:
		return true, nil
	default:
		return false, fmt.Errorf("term: watch the terminal: the wait ended with %d", which)
	}
}

func (r *inputReader) wake() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.signal == 0 {
		return nil
	}
	if err := windows.SetEvent(r.signal); err != nil {
		return fmt.Errorf("term: wake input reader: %w", err)
	}
	return nil
}

func (r *inputReader) stop() error { return r.wake() }

// close may run only after the reader is done, because Windows reuses closed handles.
func (r *inputReader) close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.signal == 0 {
		return
	}
	_ = windows.CloseHandle(r.signal)
	r.signal = 0
}
