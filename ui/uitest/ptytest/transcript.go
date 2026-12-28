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

// Transcript is all output of a session so far. It is safe for concurrent use. A Transcript
// must not be copied after first use.
type Transcript struct {
	mu  sync.Mutex
	buf strings.Builder
	// from is the length of the output when size was set. It can be inside a write that was
	// made for the old size.
	size Size
	from int
	grew chan struct{}
	done chan struct{}
	err  error // Set before done closes.

	frames frameWindow
}

func newTranscript(size Size) *Transcript {
	return &Transcript{size: size, grew: make(chan struct{}), done: make(chan struct{})}
}

func (t *Transcript) resize(size Size, setSize func() error) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	// The lock keeps the reader from adding output between the change and the new value of
	// from.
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

// current scans outside mu, so that the reader can add output meanwhile. frames.mu keeps
// the scans in order.
func (t *Transcript) current() (Size, string, <-chan struct{}, error) {
	t.frames.mu.Lock()
	defer t.frames.mu.Unlock()
	t.mu.Lock()
	size, source, from, grew := t.size, t.buf.String(), t.from, t.grew
	t.mu.Unlock()
	output, err := t.frames.visibleLocked(source, from)
	return size, output, grew, err
}

func (t *Transcript) finish(err error) {
	t.err = err
	close(t.done)
}

func (t *Transcript) append(p []byte) {
	t.mu.Lock()
	t.buf.Write(p)
	grew := t.grew
	t.grew = make(chan struct{})
	t.mu.Unlock()
	close(grew)
}

func (t *Transcript) Bytes() []byte { return []byte(t.String()) }

func (t *Transcript) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.buf.String()
}

// Screen decodes the output for the present size. A synchronized update counts when it is
// complete, and one that [Session.Resize] has cut belongs to the old size.
func (t *Transcript) Screen() (*Screen, error) {
	screen, _, err := t.screen()
	return screen, err
}

// WaitForScreen waits for a [Transcript.Screen] that shows all tokens, with its rows joined
// by newlines. An error from Screen does not end the wait. It returns the error of the
// reader, [io.EOF] if the output has ended, or the cause of ctx.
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
	screen, err := DecodeScreen(size, output)
	return screen, grew, err
}

// frameWindow finds the part of the output for the present size, from start to end. scanned
// also counts an incomplete sequence after it.
type frameWindow struct {
	mu         sync.Mutex
	scan       ansi.Scanner
	scanned    int
	start, end int
	inFrame    bool
	err        error
}

func (w *frameWindow) visibleLocked(source string, cutoff int) (string, error) {
	if w.end == cutoff {
		w.start = cutoff
	}
	if w.err == nil && w.scanned < len(source) {
		w.advanceLocked(source, cutoff)
	}
	if w.err != nil || w.start < cutoff {
		return "", w.err
	}
	return source[w.start:w.end], nil
}

func (w *frameWindow) advanceLocked(source string, cutoff int) {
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
				// Skip the rest of a character that the resize has split.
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

func (t *Transcript) ended() error {
	if t.err != nil {
		return t.err
	}
	return io.EOF
}

// WaitFor waits until the raw output contains all tokens, in any order. It returns the
// error of the reader, [io.EOF] if the output has ended, or the cause of ctx.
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
