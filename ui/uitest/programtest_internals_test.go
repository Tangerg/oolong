package uitest

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/Tangerg/oolong/ui/core/input"
)

func TestVisibilityReadsCellsAfterErasureAndOverwrite(t *testing.T) {
	for _, want := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			host := New(t, Config{Width: 20, Height: 2})
			go func() {
				reply := <-host.input.Repaints()
				_, _ = host.out.Write([]byte("erased\r\x1b[2Khello!\x1b[6G world"))
				reply(20, 2, nil)
			}()
			if want {
				host.Shows(t, "hello world")
			} else {
				host.Hides(t, "erased")
			}
		})
	}
}

func TestVisibilityWaitsForOutputInsteadOfRequestingIdleFrames(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		host := New(t, Config{Width: 20, Height: 2})
		done := make(chan struct{}, 2)
		wait := func() {
			defer func() { done <- struct{}{} }()
			host.Shows(t, "ready")
		}
		go wait()
		reply := <-host.input.Repaints()
		_, _ = host.out.Write([]byte("pending"))
		reply(20, 2, nil)
		synctest.Wait()
		go wait()
		reply = <-host.input.Repaints()
		_, _ = host.out.Write([]byte("pending"))
		reply(20, 2, nil)
		synctest.Wait()
		select {
		case reply = <-host.input.Repaints():
			t.Error("visibility assertion itself requested another idle frame")
		default:
			_, _ = host.out.Write([]byte("changed"))
			reply = <-host.input.Repaints()
		}
		_, _ = host.out.Write([]byte("ready"))
		reply(20, 2, nil)
		<-done
		<-done
	})
}

func TestHostStampsInputBeforeBuffering(t *testing.T) {
	host := New(t, Config{Width: 20, Height: 2})
	before := time.Now()
	if !host.Send(input.Mouse{Action: input.MouseDown}) {
		t.Fatal("mouse admission failed")
	}
	after := time.Now()
	mouse := (<-host.Input().Events()).(input.Mouse)
	if mouse.At.Before(before) || mouse.At.After(after) {
		t.Fatalf("arrival was not the admission time: before=%v arrival=%v after=%v", before, mouse.At, after)
	}
	if !host.Send(mouse) {
		t.Fatal("timestamped mouse admission failed")
	}
	if repeated := (<-host.Input().Events()).(input.Mouse); !repeated.At.Equal(mouse.At) {
		t.Fatal("buffer admission replaced an explicit transport timestamp")
	}
}
