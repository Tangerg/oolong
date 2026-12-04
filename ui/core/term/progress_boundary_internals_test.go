package term

import (
	"errors"
	"slices"
	"testing"
)

func TestUnknownProgressCannotChangeAcceptedState(t *testing.T) {
	for _, phase := range []string{"idle", "active", "paused", "pending clear", "resumed"} {
		t.Run(phase, func(t *testing.T) {
			p := newTaskProgress()
			var written []string
			queue := func(data []byte) (uint64, error) {
				written = append(written, string(data))
				return uint64(len(written)), nil
			}
			if phase != "idle" {
				if err := p.to(Progress{State: ProgressNormal, Percent: 42}, queue); err != nil {
					t.Fatal(err)
				}
			}
			switch phase {
			case "paused", "pending clear", "resumed":
				p.pause()
			}
			if phase == "pending clear" {
				if err := p.to(Progress{}, queue); err != nil {
					t.Fatal(err)
				}
			}
			if phase == "resumed" {
				if err := p.restore(queue); err != nil {
					t.Fatal(err)
				}
			}
			select {
			case <-p.wake:
			default:
			}
			cleanup, writes := p.leave(), len(written)
			for _, state := range []ProgressState{ProgressWarning + 1, ProgressState(255)} {
				if err := p.to(Progress{State: state, Percent: 80}, queue); !errors.Is(err, ErrInvalidProgressState) {
					t.Errorf("unknown progress state %d: %v", state, err)
				}
				if p.leave() != cleanup || len(written) != writes || len(p.wake) != 0 {
					t.Fatalf("invalid progress changed cleanup=%q writes=%q wake=%d", p.leave(), written[writes:], len(p.wake))
				}
			}
			if err := p.restore(queue); err != nil {
				t.Fatal(err)
			}
			p.repeat(queue)
			const active = "\x1b]9;4;1;42\x07"
			var want []string
			switch phase {
			case "paused":
				want = []string{active, active}
			case "pending clear":
				want = []string{clearedProgress}
			case "active", "resumed":
				want = []string{active}
			}
			if !slices.Equal(written[writes:], want) {
				t.Fatalf("restore and keepalive wrote %q, want %q", written[writes:], want)
			}
		})
	}
}
