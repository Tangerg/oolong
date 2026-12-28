package term

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestProgressHasOneCanonicalWireValue(t *testing.T) {
	tests := []struct {
		name string
		in   Progress
		want Progress
		seq  string
	}{
		{"clear", Progress{Percent: 75}, Progress{}, "\x1b]9;4;0\x07"},
		{"normal low", Progress{State: ProgressNormal, Percent: -1}, Progress{State: ProgressNormal}, "\x1b]9;4;1;0\x07"},
		{"normal high", Progress{State: ProgressNormal, Percent: 101}, Progress{State: ProgressNormal, Percent: 100}, "\x1b]9;4;1;100\x07"},
		{"error", Progress{State: ProgressError, Percent: 37}, Progress{State: ProgressError, Percent: 37}, "\x1b]9;4;2;37\x07"},
		{"indeterminate", Progress{State: ProgressIndeterminate, Percent: 37}, Progress{State: ProgressIndeterminate}, "\x1b]9;4;3\x07"},
		{"warning", Progress{State: ProgressWarning, Percent: 80}, Progress{State: ProgressWarning, Percent: 80}, "\x1b]9;4;4;80\x07"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			testcheck.NoError(t, test.in.State.Validate())
			if got := test.in.normalized(); got != test.want {
				t.Fatalf("normalized = %+v, want %+v", got, test.want)
			}
			if got := test.in.sequence(); got != test.seq {
				t.Fatalf("sequence = %q, want %q", got, test.seq)
			}
		})
	}
}

func TestProgressChangesWaitWhileAnotherProcessOwnsTheTerminal(t *testing.T) {
	p := newTaskProgress()
	var written []string
	queue := func(data []byte) (uint64, error) {
		written = append(written, string(data))
		return uint64(len(written)), nil
	}
	if err := p.to(Progress{State: ProgressNormal, Percent: 20}, queue); err != nil {
		t.Errorf("p.to: %v", err)
	}
	if err := p.to(Progress{State: ProgressNormal, Percent: 20}, queue); err != nil {
		t.Errorf("p.to: %v", err)
	}
	if len(written) != 1 {
		t.Fatalf("unchanged progress wrote %q", written)
	}
	p.pause()
	if err := p.to(Progress{State: ProgressError, Percent: 100}, queue); err != nil {
		t.Errorf("p.to: %v", err)
	}
	if len(written) != 1 {
		t.Fatalf("wrote while paused: %q", written)
	}
	if got := p.leave(); got != clearedProgress {
		t.Fatalf("leave = %q, want progress cleared", got)
	}
	testcheck.NoError(t, p.restore(queue))

	p.pause()
	if err := p.to(Progress{}, queue); err != nil {
		t.Errorf("p.to: %v", err)
	}
	testcheck.NoError(t, p.restore(queue))
	if !slices.Equal(written, []string{"\x1b]9;4;1;20\x07", "\x1b]9;4;2;100\x07", clearedProgress}) {
		t.Fatalf("restored writes = %q", written)
	}
}

func TestActiveProgressKeepsItselfAliveAndIdleProgressDoesNoWork(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newTaskProgress()
		stop := make(chan struct{})
		var mu sync.Mutex
		var written []string
		queue := func(data []byte) (uint64, error) {
			mu.Lock()
			defer mu.Unlock()
			written = append(written, string(data))
			return uint64(len(written)), nil
		}
		count := func() int {
			mu.Lock()
			defer mu.Unlock()
			return len(written)
		}
		go p.run(stop, queue)
		defer func() {
			close(stop)
			<-p.done
		}()
		if err := p.to(Progress{State: ProgressIndeterminate}, queue); err != nil {
			t.Errorf("p.to: %v", err)
		}
		synctest.Wait()
		if got := count(); got != 1 {
			t.Fatalf("opening writes = %d, want 1", got)
		}
		if err := p.to(Progress{State: ProgressState(255)}, queue); !errors.Is(err, ErrInvalidProgressState) {
			t.Errorf("unknown progress state while active: %v", err)
		}
		synctest.Wait()
		if got := count(); got != 1 {
			t.Fatalf("invalid progress produced output: writes=%d", got)
		}
		time.Sleep(progressKeepalive)
		synctest.Wait()
		if got := count(); got != 2 {
			t.Fatalf("writes after keepalive = %d, want 2", got)
		}
		if err := p.to(Progress{}, queue); err != nil {
			t.Errorf("p.to: %v", err)
		}
		synctest.Wait()
		if got := count(); got != 3 {
			t.Fatalf("writes after clear = %d, want 3", got)
		}
		if err := p.to(Progress{State: ProgressState(255)}, queue); !errors.Is(err, ErrInvalidProgressState) {
			t.Errorf("unknown progress state while idle: %v", err)
		}
		time.Sleep(2 * progressKeepalive)
		synctest.Wait()
		if got := count(); got != 3 {
			t.Fatalf("idle progress wrote %d times, want 3", got)
		}
	})
}

func TestPausedClearStillClearsPublishedProgressBeforeHandover(t *testing.T) {
	p := newTaskProgress()
	queue := func([]byte) (uint64, error) { return 1, nil }
	if err := p.to(Progress{State: ProgressNormal, Percent: 50}, queue); err != nil {
		t.Errorf("p.to: %v", err)
	}
	p.pause()
	if err := p.to(Progress{}, queue); err != nil {
		t.Errorf("p.to: %v", err)
	}
	if got := p.leave(); got != clearedProgress {
		t.Fatalf("leave=%q", got)
	}
	var restored string
	testcheck.NoError(t, p.restore(func(b []byte) (uint64, error) { restored = string(b); return 2, nil }))
	if restored != clearedProgress {
		t.Fatalf("restore=%q", restored)
	}
}

func TestRefusedProgressCannotAdvancePublishedState(t *testing.T) {
	for _, path := range []string{"set", "restore", "repeat"} {
		t.Run(path, func(t *testing.T) {
			p := newTaskProgress()
			refuse := func([]byte) (uint64, error) { return 0, ErrQueueFull }
			active := Progress{State: ProgressNormal, Percent: 20}
			switch path {
			case "set":
				if err := p.to(active, refuse); !errors.Is(err, ErrQueueFull) {
					t.Fatalf("refusal = %v", err)
				}
			case "restore":
				p.pause()
				testcheck.NoError(t, p.to(active, refuse))
				if err := p.restore(refuse); !errors.Is(err, ErrQueueFull) {
					t.Fatalf("restore refusal = %v", err)
				}
			case "repeat":
				p.pause()
				testcheck.NoError(t, p.to(active, refuse))
				p.paused = false
				p.repeat(refuse)
			}
			if got := p.leave(); got != "" {
				t.Fatalf("refused publication created a cleanup obligation: %q", got)
			}
			var retry string
			p.repeat(func(b []byte) (uint64, error) { retry = string(b); return 1, nil })
			want := ""
			if path != "set" {
				want = active.sequence()
			}
			if retry != want {
				t.Fatalf("retry wrote %q, want %q", retry, want)
			}
		})
	}
	p := newTaskProgress()
	if err := p.to(Progress{State: ProgressNormal}, func([]byte) (uint64, error) { return 1, nil }); err != nil {
		t.Errorf("p.to: %v", err)
	}
	if err := p.to(Progress{}, func([]byte) (uint64, error) { return 0, ErrQueueFull }); err == nil {
		t.Error("refused operation reported success")
	}
	for range 2 {
		if got := p.leave(); got != clearedProgress {
			t.Fatalf("an unadmitted clear erased an existing cleanup obligation: %q", got)
		}
	}
}

func TestProgressRetriesOwedClearWithoutAnExtraKeepalive(t *testing.T) {
	p := newTaskProgress()
	var written []string
	queue := func(data []byte) (uint64, error) {
		written = append(written, string(data))
		return uint64(len(written)), nil
	}
	active := Progress{State: ProgressNormal}
	testcheck.NoError(t, p.to(active, queue))
	p.pause()
	testcheck.NoError(t, p.to(Progress{}, queue))
	refuse := func([]byte) (uint64, error) { return 0, ErrQueueFull }
	if err := p.restore(refuse); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("restore = %v", err)
	}
	testcheck.NoError(t, p.to(Progress{}, queue))
	if !slices.Equal(written, []string{active.sequence(), clearedProgress}) {
		t.Fatalf("retry left progress displayed: %q", written)
	}
	p.repeat(queue)
	if len(written) != 2 {
		t.Fatalf("settled clear was repeated: %q", written)
	}
}

const clearedProgress = "\x1b]9;4;0\x07"

func TestProgressRetriesOnlyAnAdmissionRefusal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newTaskProgress()
		stop := make(chan struct{})
		defer close(stop)
		attempts := 0
		queue := func([]byte) (uint64, error) {
			attempts++
			switch attempts {
			case 1:
				return 1, nil
			case 2:
				return 0, ErrQueueFull
			default:
				return 0, errors.Join(errors.New("destination lost"), ErrQueueFull)
			}
		}
		testcheck.NoError(t, p.to(Progress{State: ProgressNormal}, queue))
		go p.run(stop, queue)
		time.Sleep(4 * progressKeepalive)
		synctest.Wait()
		select {
		case <-p.done:
		default:
			t.Fatal("refresh worker still alive after permanent delivery failure")
		}
		if attempts != 3 || p.leave() != clearedProgress {
			t.Fatalf("attempts = %d, cleanup = %q", attempts, p.leave())
		}
	})
}
