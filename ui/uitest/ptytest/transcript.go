package ptytest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/Tangerg/oolong/ui/core/ansi"
)

// Transcript is everything a session has written, accumulated as it arrives.
//
// It is safe to read while the program is still running, which is the whole point:
// a test types something, waits for the frame that answers it, and types again. A
// Transcript must not be copied after first use; its buffer and wake-up generation
// are one concurrent snapshot source.
type Transcript struct {
	mu  sync.Mutex
	buf strings.Builder
	// from is the byte count observed when the current geometry was requested. It
	// may be inside a write laid out for the former size.
	size Size
	from int
	grew chan struct{}
	done chan struct{}
	err  error // Written by the PTY reader before done closes.

	frames frameWindow
}

func newTranscript(size Size) *Transcript {
	return &Transcript{size: size, grew: make(chan struct{}), done: make(chan struct{})}
}

func (t *Transcript) resize(size Size, setSize func() error) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	// The reader must not append a new frame between the ioctl and recording its cutoff.
	if err := setSize(); err != nil {
		return err
	}
	if t.size != size {
		t.size, t.from = size, t.buf.Len()
		close(t.grew)
		t.grew = make(chan struct{})
	}
	return nil
}

// Readers advance the frame boundary in snapshot order. The PTY can keep appending
// while a screen reader scans an immutable prefix of the raw transcript.
func (t *Transcript) current() (Size, string, <-chan struct{}, error) {
	t.frames.mu.Lock()
	defer t.frames.mu.Unlock()
	t.mu.Lock()
	size, source, from, grew := t.size, t.buf.String(), t.from, t.grew
	t.mu.Unlock()
	output, err := t.frames.visible(source, from)
	return size, output, grew, err
}

func (t *Transcript) finish(err error) {
	t.err = err
	close(t.done)
}

func (t *Transcript) append(p []byte) {
	t.mu.Lock()
	t.buf.Write(p)
	// Closing and replacing rather than sending: every waiter is woken, and one
	// that has not started waiting yet does not miss the wake-up, because it will
	// check the buffer before it waits again.
	grew := t.grew
	t.grew = make(chan struct{})
	t.mu.Unlock()
	close(grew)
}

// Bytes is a snapshot of everything written so far.
func (t *Transcript) Bytes() []byte { return []byte(t.String()) }

func (t *Transcript) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.buf.String()
}

// Screen interprets complete renderer output at the terminal's current size.
// A synchronized update that straddles [Session.Resize] belongs to the old
// geometry. A synchronized update still arriving has not changed the screen.
//
// It takes one byte snapshot before decoding, so output arriving concurrently belongs
// wholly to this snapshot or the next one. See [Screen] for the intentionally narrow
// boundary of the interpretation.
func (t *Transcript) Screen() (*Screen, error) {
	screen, _, err := t.screen()
	return screen, err
}

// WaitForScreen waits until the [Transcript.Screen] text, its rows joined by newlines,
// shows every token, and returns that screen. A frame still arriving may not decode
// yet, so a decoding failure is waited past rather than returned. A missing token
// reports what the screen last showed together with the reader failure, [io.EOF]
// when output ended cleanly, or [context.Cause] when the caller stopped waiting.
func (t *Transcript) WaitForScreen(ctx context.Context, tokens ...string) (*Screen, error) {
	var cause error
	for {
		screen, grew, decodeErr := t.screen()
		var shown string
		if decodeErr == nil {
			shown = strings.Join(screen.Rows(), "\n")
			if containsAll(shown, tokens) {
				return screen, nil
			}
		}
		if cause != nil {
			return nil, &missing{tokens: absent(shown, tokens), seen: "the screen showed", text: shown, err: errors.Join(cause, decodeErr)}
		}
		select {
		case <-grew:
		case <-t.done:
			cause = t.ended()
		case <-ctx.Done():
			cause = context.Cause(ctx)
		}
	}
}

func (t *Transcript) screen() (*Screen, <-chan struct{}, error) {
	size, output, grew, err := t.current()
	if err != nil {
		return nil, grew, fmt.Errorf("%w: %w", ErrUnsupportedOutput, err)
	}
	screen, err := NewScreen(size)
	if err != nil {
		return nil, grew, err
	}
	if err := screen.apply(output); err != nil {
		return nil, grew, err
	}
	if err := screen.Flush(); err != nil {
		return nil, grew, err
	}
	return screen, grew, nil
}

// scanned includes any incomplete ANSI or UTF-8 suffix. Only [start:end] is
// eligible for the current geometry. Raw transcript readers never need this index.
type frameWindow struct {
	mu         sync.Mutex
	scan       ansi.Scanner
	scanned    int
	start, end int
	inFrame    bool
	err        error
}

func (w *frameWindow) visible(source string, cutoff int) (string, error) {
	if w.end == cutoff {
		w.start = cutoff
	}
	if w.err == nil && w.scanned < len(source) {
		w.advance(source, cutoff)
	}
	if w.err != nil || w.start < cutoff {
		return "", w.err
	}
	return source[w.start:w.end], nil
}

func (w *frameWindow) advance(source string, cutoff int) {
	consumed := w.scanned - len(w.scan.Pending())
	w.err = w.scan.Feed(source[w.scanned:], func(piece ansi.Piece) error {
		begin := consumed
		consumed += len(piece.Raw)
		modes := privateModes(piece)
		for i := range modes.Len() {
			if modes.At(i) == int(ansi.ModeSynchronizedOutput) {
				w.inFrame = ansi.Function(piece.Final) == ansi.SM
			}
		}
		if w.inFrame {
			return nil
		}
		w.end = consumed
		if w.start < cutoff && consumed >= cutoff {
			w.start = consumed
			if piece.Kind == ansi.Plain {
				// At most one rune spans the resize. An old malformed prefix
				// consumes only its own byte, so the next rune is retained.
				w.start = max(begin, cutoff-utf8.UTFMax+1)
				for w.start < cutoff {
					_, n := utf8.DecodeRuneInString(source[w.start:consumed])
					w.start += n
				}
			}
		}
		return nil
	})
	w.scanned = len(source)
}

// ended is why output stopped: the reader's failure, or EOF for a clean end.
func (t *Transcript) ended() error {
	if t.err != nil {
		return t.err
	}
	return io.EOF
}

// WaitFor waits for every token, in any order. A missing token reports the
// reader failure, [io.EOF] when output ended cleanly, or [context.Cause] when
// the caller stopped waiting. It checks the last bytes received before reporting absence.
func (t *Transcript) WaitFor(ctx context.Context, tokens ...string) error {
	var cause error
	for {
		t.mu.Lock()
		text := t.buf.String()
		grew := t.grew
		t.mu.Unlock()

		if containsAll(text, tokens) {
			return nil
		}
		if cause != nil {
			return &missing{tokens: absent(text, tokens), seen: "what arrived was", text: text, err: cause}
		}
		select {
		case <-grew:
		case <-t.done:
			cause = t.ended()
		case <-ctx.Done():
			cause = context.Cause(ctx)
		}
	}
}

// missing names the tokens that never appeared, why waiting stopped, and the text
// they were looked for in; seen says whether that text is raw output or a screen.
type missing struct {
	tokens []string
	seen   string
	text   string
	err    error
}

func (m *missing) Error() string {
	return "ptytest: never saw " + strings.Join(quoteAll(m.tokens), ", ") +
		": " + m.err.Error() + "\n" + m.seen + ":\n" + strconv.Quote(m.text)
}

func (m *missing) Unwrap() error { return m.err }

func containsAll(text string, tokens []string) bool {
	for _, token := range tokens {
		if !strings.Contains(text, token) {
			return false
		}
	}
	return true
}

func absent(text string, tokens []string) []string {
	var out []string
	for _, token := range tokens {
		if !strings.Contains(text, token) {
			out = append(out, token)
		}
	}
	return out
}
