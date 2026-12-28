package term_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	xterm "golang.org/x/term"

	"github.com/Tangerg/oolong/ui/core/graphics"
	"github.com/Tangerg/oolong/ui/core/input"
	"github.com/Tangerg/oolong/ui/core/term"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

type terminalUpload struct {
	resource graphics.Resource
	err      error
}

func pendingUpload(t *testing.T, tty *term.Terminal, primary *ptyPeer) (<-chan terminalUpload, string) {
	t.Helper()
	var data bytes.Buffer
	testcheck.NoError(t, png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 1, 1))))
	result := make(chan terminalUpload, 1)
	go func() {
		resource, err := tty.Transmit(t.Context(), data.Bytes())
		result <- terminalUpload{resource, err}
	}()
	upload := awaitOutput(t, primary, base64.StdEncoding.EncodeToString(data.Bytes())+"\x1b\\")
	_, tail, found := strings.Cut(upload, "a=t,f=100,I=")
	number, _, separated := strings.Cut(tail, ",")
	if !found || !separated {
		t.Fatalf("terminal did not receive the complete upload: %q", upload)
	}
	return result, number
}

func acknowledgeUpload(t *testing.T, primary *ptyPeer, number string, id uint32) {
	t.Helper()
	if _, err := fmt.Fprintf(primary, "\x1b_Gi=%d,I=%s;OK\x1b\\", id, number); err != nil {
		t.Fatal(err)
	}
}

func TestPendingImageRefusesHandoverWithoutLosingTerminalOwnership(t *testing.T) {
	t.Setenv("KITTY_WINDOW_ID", "1")
	tty, primary := open(t, term.Config{AltScreen: true})
	result, number := pendingUpload(t, tty, primary)
	called := false
	err := tty.Hand(nil, func() error { called = true; return nil })
	if called || !errors.Is(err, term.ErrImageCleanupIncomplete) {
		t.Fatalf("unacknowledged allocation handed off: child=%t err=%v", called, err)
	}
	select {
	case outcome := <-result:
		t.Fatalf("refused handover revoked the outstanding request: %+v", outcome)
	default:
	}
	if _, queueErr := tty.Writer().Queue([]byte("still-owned")); queueErr != nil {
		t.Fatal("handover refusal did not restore ordinary admission:", queueErr)
	}
	testcheck.NoError(t, tty.Writer().Drain(time.Second))
	if output := primary.output(t); !strings.Contains(output, "still-owned") || strings.Contains(output, "\x1b[?1049l") {
		t.Fatalf("refused handover changed terminal ownership: %q", output)
	}
	acknowledgeUpload(t, primary, number, 77)
	outcome := <-result
	if outcome.err != nil || !outcome.resource.Live() {
		t.Fatalf("remaining reader did not settle the allocation: %+v", outcome)
	}
	testcheck.NoError(t, tty.Hand(nil, func() error {
		output := primary.output(t)
		deletion := "a=d,d=I,i=77,"
		if strings.Count(output, deletion) != 1 || strings.Index(output, deletion) > strings.Index(output, "\x1b[?1049l") {
			t.Errorf("child did not receive completed exact cleanup: %q", output)
		}
		return nil
	}))
	if outcome.resource.Live() {
		t.Fatal("handed-over allocation remained live")
	}
}

func TestCloseDeletesAnImageAcknowledgedDuringShutdown(t *testing.T) {
	t.Setenv("KITTY_WINDOW_ID", "1")
	tty, primary := open(t, term.Config{})
	result, number := pendingUpload(t, tty, primary)
	closed := make(chan error, 1)
	go func() { closed <- tty.Close() }()
	if outcome := <-result; !errors.Is(outcome.err, term.ErrClosed) {
		t.Fatalf("shutdown did not cancel the upload result: %+v", outcome)
	}
	acknowledgeUpload(t, primary, number, 77)
	testcheck.NoError(t, <-closed)
	output := primary.output(t)
	if strings.Count(output, "a=d,d=I,i=77,") != 1 || strings.Count(output, "a=d") != 1 {
		t.Fatalf("shutdown lost or guessed an allocation: %q", output)
	}
}

func TestCloseDrainsImageRepliesAfterInputBackpressure(t *testing.T) {
	const imageID = math.MaxUint32
	t.Setenv("KITTY_WINDOW_ID", "1")
	tty, primary := open(t, term.Config{})
	result, number := pendingUpload(t, tty, primary)
	if _, err := fmt.Fprint(primary, strings.Repeat("x", cap(tty.Input().Events())+1)); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for len(tty.Input().Events()) < cap(tty.Input().Events()) && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if len(tty.Input().Events()) != cap(tty.Input().Events()) {
		t.Fatal("input did not fill the public event queue")
	}
	closed := make(chan error, 1)
	go func() { closed <- tty.Close() }()
	if outcome := <-result; !errors.Is(outcome.err, term.ErrClosed) {
		t.Fatalf("shutdown cancellation = %v", outcome.err)
	}
	acknowledgeUpload(t, primary, number, imageID)
	if err := <-closed; err != nil {
		t.Fatal("acknowledged cleanup was blocked by application input:", err)
	}
	output := primary.output(t)
	if strings.Count(output, fmt.Sprintf("a=d,d=I,i=%d,", imageID)) != 1 || strings.Count(output, "a=d") != 1 {
		t.Fatalf("shutdown failed to delete the exact allocation: %q", output)
	}
}

func TestMissingImageReplyMessageStillCorrelatesTheUpload(t *testing.T) {
	t.Setenv("KITTY_WINDOW_ID", "1")
	tty, primary := open(t, term.Config{})
	result, number := pendingUpload(t, tty, primary)
	if _, err := fmt.Fprintf(primary, "\x1b_Gi=42,I=%s\x1b\\", number); err != nil {
		t.Fatalf("fmt.Fprintf: %v", err)
	}
	select {
	case outcome := <-result:
		if !errors.Is(outcome.err, graphics.ErrMalformedReply) || outcome.resource.Live() {
			t.Fatalf("missing status = %+v", outcome)
		}
	case <-time.After(time.Second):
		t.Fatal("a complete request number did not settle the malformed reply")
	}
	acknowledgeUpload(t, primary, number, 77)
	output := awaitOutput(t, primary, "a=d,d=I,i=77,")
	if strings.Contains(output, "a=d,d=I,i=42,") {
		t.Fatalf("deleted an unconfirmed image: %q", output)
	}
	testcheck.NoError(t, tty.Close())
}

func TestNumberOnlyImageRejectionSettlesWithoutUserInput(t *testing.T) {
	t.Setenv("KITTY_WINDOW_ID", "1")
	tty, primary := open(t, term.Config{})
	result, number := pendingUpload(t, tty, primary)
	if _, err := fmt.Fprintf(primary, "\x1b_G,I=%s;ENOMEM:Out of memory\x1b\\", number); err != nil {
		t.Fatal(err)
	}
	select {
	case outcome := <-result:
		if !errors.Is(outcome.err, graphics.ErrRejected) || outcome.resource.Live() {
			t.Fatalf("image rejection = %+v", outcome)
		}
	case <-time.After(time.Second):
		t.Fatal("number-only rejection did not settle its request")
	}
	if err := tty.Close(); err != nil {
		t.Fatal("rejected allocation retained cleanup capacity:", err)
	}
	for event := range tty.Input().Events() {
		if _, resize := event.(input.Resize); !resize {
			t.Errorf("terminal rejection entered user input: %+v", event)
		}
	}
	if output := primary.output(t); strings.Contains(output, "a=d") {
		t.Fatalf("rejection invented an allocation to delete: %q", output)
	}
}

func TestUnconfirmedImageCleanupStillRestoresTerminalOnClose(t *testing.T) {
	t.Setenv("KITTY_WINDOW_ID", "1")
	primary, replica := pty(t)
	fd := int(replica.Fd())
	original, err := xterm.GetState(fd)
	testcheck.NoError(t, err)
	tty, err := term.OpenOn(replica, replica, term.Config{AltScreen: true}, os.LookupEnv)
	testcheck.NoError(t, err)
	t.Cleanup(func() { _ = tty.Close() })
	result, _ := pendingUpload(t, tty, primary)
	closeErr := tty.Close()
	if !errors.Is(closeErr, term.ErrImageCleanupIncomplete) {
		t.Fatalf("unconfirmed cleanup was reported as complete: %v", closeErr)
	}
	if outcome := <-result; !errors.Is(outcome.err, term.ErrClosed) {
		t.Fatal(outcome.err)
	}
	state, err := xterm.GetState(fd)
	if err != nil || !reflect.DeepEqual(state, original) {
		t.Fatalf("cleanup uncertainty prevented raw-mode restoration: state=%v err=%v", state, err)
	}
	if output := primary.output(t); !strings.Contains(output, "\x1b[?1049l") || strings.Contains(output, "a=d") {
		t.Fatalf("shutdown guessed an image identity or skipped mode restoration: %q", output)
	}
	if next := tty.Close(); !errors.Is(next, closeErr) {
		t.Fatalf("repeated Close changed its outcome: %v, %v", closeErr, next)
	}
}

func TestCloseSupersedesAHandoverWaitingForAnImage(t *testing.T) {
	t.Setenv("KITTY_WINDOW_ID", "1")
	tty, primary := open(t, term.Config{})
	result, number := pendingUpload(t, tty, primary)
	prepared := make(chan struct{})
	handed := make(chan error, 1)
	called := false
	go func() {
		handed <- tty.Hand(func() error { close(prepared); return nil }, func() error { called = true; return nil })
	}()
	<-prepared
	closed := make(chan error, 1)
	go func() { closed <- tty.Close() }()
	if outcome := <-result; !errors.Is(outcome.err, term.ErrClosed) {
		t.Fatal(outcome.err)
	}
	acknowledgeUpload(t, primary, number, 77)
	testcheck.NoError(t, <-closed)
	if handErr := <-handed; called || !errors.Is(handErr, term.ErrClosed) {
		t.Fatalf("closing terminal started a child: called=%t err=%v", called, handErr)
	}
	if output := primary.output(t); strings.Count(output, "a=d,d=I,i=77,") != 1 {
		t.Fatalf("concurrent cleanup did not delete the allocation once: %q", output)
	}
}

func TestCloseAfterKeepsTheCallerAndDeliveryFailuresOnce(t *testing.T) {
	t.Setenv("KITTY_WINDOW_ID", "1")
	inputPeer, in := pty(t)
	display, out := pty(t)
	tty, err := term.OpenOn(in, out, term.Config{}, os.LookupEnv)
	testcheck.NoError(t, err)
	defer func() { _ = tty.Close() }()
	result, number := pendingUpload(t, tty, display)
	acknowledgeUpload(t, inputPeer, number, 77)
	upload := <-result
	testcheck.NoError(t, upload.err)
	testcheck.NoError(t, display.Close())
	w := tty.Writer()
	_, err = w.Queue([]byte("lost"))
	testcheck.NoError(t, err)
	testcheck.NoError(t, w.Drain(time.Second))
	lost := w.Err()
	if lost == nil {
		t.Fatal("lost output was reported as written")
	}
	prior := errors.New("render failed")
	err = tty.CloseAfter(errors.Join(prior, lost))
	if !errors.Is(err, term.ErrImageCleanupIncomplete) || !errors.Is(err, prior) || !errors.Is(err, lost) || strings.Count(err.Error(), lost.Error()) != 1 {
		t.Fatalf("combined result = %v", err)
	}
	closed := tty.Close()
	if !errors.Is(closed, lost) || errors.Is(closed, prior) || strings.Count(closed.Error(), lost.Error()) != 1 || upload.resource.Live() {
		t.Fatalf("terminal result=%v live=%t", closed, upload.resource.Live())
	}
}
