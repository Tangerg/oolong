package ssh

import (
	"errors"
	"io"
	"runtime"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Tangerg/oolong/ui/core/input"
)

type exitingReader struct{ prefix string }

func (r *exitingReader) Read(data []byte) (int, error) {
	if r.prefix != "" {
		n := copy(data, r.prefix)
		r.prefix = r.prefix[n:]
		return n, nil
	}
	runtime.Goexit()
	return 0, nil
}

type panickingReader struct{ cause any }

func (r panickingReader) Read([]byte) (int, error) { panic(r.cause) }

func TestSSHReaderPanicEndsItsOwnSession(t *testing.T) {
	cause := errors.New("ssh read failure")
	source := newEventSource(t.Context(), panickingReader{cause}, nil, nil)
	defer source.close()
	for range source.Events() {
		t.Fatal("source sent an event after its reader panicked")
	}
	if !errors.Is(source.Err(), cause) || !errors.Is(source.Err(), errReadInterrupted) {
		t.Fatal("lost read failure", source.Err())
	}
}

type exitingReadDiagnostic struct{}

func (exitingReadDiagnostic) String() string {
	runtime.Goexit()
	return ""
}

func TestSourceReportsAReaderExitAfterDeliveringAcceptedBytes(t *testing.T) {
	for _, tt := range []struct {
		name   string
		reader io.Reader
	}{
		{"read", &exitingReader{prefix: "a"}},
		{"panic diagnostic", io.MultiReader(strings.NewReader("a"), panickingReader{exitingReadDiagnostic{}})},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				source := newEventSource(t.Context(), tt.reader, nil, nil)
				defer source.close()
				select {
				case event := <-source.Events():
					if key, ok := event.(input.Key); !ok || !key.IsRune('a', 0) {
						t.Fatalf("accepted input = %#v, want a key", event)
					}
				case <-time.After(time.Second):
					t.Fatal("reader exit discarded earlier accepted input")
				}
				select {
				case event, open := <-source.Events():
					if open || !errors.Is(source.Err(), errReadInterrupted) {
						t.Fatalf("reader exit = event %#v, open %t, error %v", event, open, source.Err())
					}
				case <-time.After(time.Second):
					t.Fatal("input remained open after its reader exited")
				}
			})
		})
	}
}
