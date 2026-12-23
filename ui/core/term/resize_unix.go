//go:build unix

package term

import (
	"os"
	"os/signal"
	"syscall"
)

type resizeSource struct{ changed chan os.Signal }

func subscribeResize() resizeSource {
	changed := make(chan os.Signal, 1)
	signal.Notify(changed, syscall.SIGWINCH)
	return resizeSource{changed: changed}
}

func (t *Terminal) startResizeWatcher(source resizeSource) {
	go func() {
		defer close(t.resizeDone)
		defer signal.Stop(source.changed)
		for {
			select {
			case <-source.changed:
				t.noteResize(t.measure, false)
			case <-t.stop:
				return
			}
		}
	}()
}
