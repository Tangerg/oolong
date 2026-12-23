//go:build windows

package term

import "time"

// resizePollInterval exists because the console reports a resize only among the key
// records, which have one reader.
const resizePollInterval = 100 * time.Millisecond

type resizeSource struct{ ticker *time.Ticker }

func subscribeResize() resizeSource {
	return resizeSource{ticker: time.NewTicker(resizePollInterval)}
}

func (t *Terminal) startResizeWatcher(source resizeSource) {
	go func() {
		defer close(t.resizeDone)
		defer source.ticker.Stop()
		pollResize(t.stop, source.ticker.C, func() { t.noteResize(t.measure, false) })
	}()
}
