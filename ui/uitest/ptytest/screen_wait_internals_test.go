package ptytest

import (
	"errors"
	"io"
	"strings"
	"testing"
	"testing/synctest"
)

func BenchmarkScreenAfterResize(b *testing.B) {
	tr := newTranscript(Size{Cols: 40, Rows: 6})
	tr.append([]byte(strings.Repeat("\x1b[?2026hold\x1b[?2026l", 1<<15)))
	if err := tr.resize(Size{Cols: 42, Rows: 7}, func() error { return nil }); err != nil {
		b.Fatal(err)
	}
	tr.append([]byte("\x1b[?2026hready\x1b[?2026l"))
	if _, err := tr.Screen(); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		screen, err := tr.Screen()
		if err != nil || screen.At(0, 0) != "r" {
			b.Fatalf("unexpected screen after resize: %v", err)
		}
	}
}

// A resize starts the output for the new size; what came before was laid out for
// another size and is no longer part of the screen.
func TestScreenReadsTheOutputForTheCurrentSize(t *testing.T) {
	tr := newTranscript(Size{Cols: 10, Rows: 1})
	tr.append([]byte("old frame"))
	if err := tr.resize(Size{Cols: 4, Rows: 2}, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	tr.append([]byte("new"))
	screen, err := tr.Screen()
	if err != nil {
		t.Fatal(err)
	}
	if size := screen.Size(); size != (Size{Cols: 4, Rows: 2}) {
		t.Fatalf("screen size = %+v, want the resized geometry", size)
	}
	if got := strings.TrimRight(screen.Rows()[0], " "); got != "new" {
		t.Fatalf("screen shows %q, want only the output since the resize", got)
	}
}

func TestScreenUsesOnlyCompleteFramesAcrossResize(t *testing.T) {
	const begin, end = "\x1b[?2026h", "\x1b[?2026l"
	const old = begin + "\x1b[1;1H┌old size" + end
	const next = begin + "\x1b[1;1Hnew geometry"
	for name, split := range map[string]int{
		"opening sequence": len(begin) - 2,
		"border character": strings.Index(old, "┌") + 1,
	} {
		t.Run(name, func(t *testing.T) {
			tr := newTranscript(Size{Cols: 10, Rows: 1})
			tr.append([]byte(old[:split]))
			if err := tr.resize(Size{Cols: 16, Rows: 2}, func() error { return nil }); err != nil {
				t.Fatal(err)
			}
			tr.append([]byte(old[split:] + next))

			screen, err := tr.Screen()
			if err != nil {
				t.Fatal(err)
			}
			if shown := strings.TrimSpace(strings.Join(screen.Rows(), "\n")); shown != "" {
				t.Fatalf("screen shows %q before the replacement frame completed", shown)
			}
			tr.append([]byte(end))
			tr.finish(nil)
			screen, err = tr.WaitForScreen(t.Context(), "new geometry")
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.TrimRight(screen.Rows()[0], " "); got != "new geometry" {
				t.Fatalf("screen shows %q, want the completed replacement frame", got)
			}
		})
	}
}

func TestCombinedPrivateModesKeepAFrameHiddenUntilReset(t *testing.T) {
	tr := newTranscript(Size{Cols: 20, Rows: 2})
	tr.append([]byte("base\x1b[?25;02026h-pending"))
	assertRow := func(want string) {
		t.Helper()
		s, err := tr.Screen()
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimRight(s.Rows()[0], " "); got != want {
			t.Fatalf("visible row = %q, want %q", got, want)
		}
	}
	assertRow("base")
	tr.append([]byte("\x1b[?25l"))
	assertRow("base")
	tr.append([]byte("\x1b[?2026;25l"))
	assertRow("base-pending")
}

func TestResizeKeepsTheFirstNewRuneAcrossReads(t *testing.T) {
	for _, split := range []struct{ old, next string }{
		{"old", "new"},
		{"old\xe7", "\x95\x8cnew"},
		{"old\xf0\x9f\x90", "\x88new"},
		{"old\xc3", "new"},
		{"old\x1b]2;title\x1b", "\\new"},
		{"\x1b[?2026;25hold", "\x1b[?25;2026lnew"},
	} {
		for _, observeOld := range []bool{false, true} {
			tr := newTranscript(Size{Cols: 10, Rows: 2})
			tr.append([]byte(split.old))
			if observeOld {
				if _, err := tr.Screen(); err != nil {
					t.Fatal(err)
				}
			}
			if err := tr.resize(Size{Cols: 12, Rows: 2}, func() error { return nil }); err != nil {
				t.Fatal(err)
			}
			tr.append([]byte(split.next))
			s, err := tr.Screen()
			if err != nil || strings.TrimSpace(s.Rows()[0]) != "new" {
				t.Fatalf("resize between %q and %q (old screen read=%t): screen=%v, err=%v", split.old, split.next, observeOld, s, err)
			}
		}
	}
}

// A token split by styling or arriving in pieces is still one token on the screen,
// and a frame cut mid-sequence is waited past rather than reported.
func TestWaitForScreenSeesTextTheRawOutputSplits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tr := newTranscript(Size{Cols: 20, Rows: 2})
		type result struct {
			screen *Screen
			err    error
		}
		done := make(chan result, 1)
		go func() {
			screen, err := tr.WaitForScreen(t.Context(), "Ask flame", "ready")
			done <- result{screen, err}
		}()
		for _, piece := range []string{"Ask \x1b[1mfla", "me\x1b[", "0m"} {
			tr.append([]byte(piece))
			synctest.Wait()
			select {
			case got := <-done:
				t.Fatalf("returned after %q: %q, %v", piece, got.screen.Rows(), got.err)
			default:
			}
		}
		tr.append([]byte(" ready"))
		got := <-done
		if got.err != nil {
			t.Fatal(got.err)
		}
		if !strings.Contains(got.screen.Rows()[0], "Ask flame ready") {
			t.Fatalf("returned screen = %q", got.screen.Rows())
		}
	})
}

func TestWaitForScreenReportsWhatTheScreenLastShowed(t *testing.T) {
	tr := newTranscript(Size{Cols: 12, Rows: 1})
	tr.append([]byte("\x1b[1mvisible"))
	tr.finish(nil)
	_, err := tr.WaitForScreen(t.Context(), "visible", "absent")
	if !errors.Is(err, io.EOF) {
		t.Fatalf("a clean end returned %v, want EOF", err)
	}
	message := err.Error()
	if !strings.Contains(message, `"absent"`) || strings.Contains(message, `"visible",`) ||
		!strings.Contains(message, "the screen showed") || strings.Contains(message, `\x1b`) {
		t.Fatalf("diagnostic = %q", message)
	}
}
