//go:build !unix && !windows

package term

type resizeSource struct{}

func subscribeResize() resizeSource { return resizeSource{} }

func (t *Terminal) startResizeWatcher(resizeSource) {
	go func() {
		defer close(t.resizeDone)
		<-t.stop
	}()
}
