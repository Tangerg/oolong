package main

import (
	"errors"
	"maps"
	"slices"
	"sync"

	"github.com/Tangerg/oolong/ui/core/graphics"
	"github.com/Tangerg/oolong/ui/core/program"
)

// Only the UI owner changes current. Workers can also return a refused
// deletion, which must remain retryable after the screen has been replaced.
type imageLedger struct {
	host    program.ImageHost
	current graphics.Resource
	mu      sync.Mutex
	pending map[graphics.Resource]struct{}
}

func (l *imageLedger) releaseAll() error {
	l.mu.Lock()
	if l.current.Live() {
		l.pending[l.current] = struct{}{}
	}
	l.current = graphics.Resource{}
	pending := slices.Collect(maps.Keys(l.pending))
	l.mu.Unlock()

	var failures []error
	for _, resource := range pending {
		if err := l.release(resource); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (l *imageLedger) release(resource graphics.Resource) error {
	// Disposal of an older upload may block on a worker. It must not
	// hold up placement or release of the current diagram on the UI.
	var err error
	if resource.Live() {
		err = l.host.ReleaseImage(resource)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err != nil {
		l.pending[resource] = struct{}{}
	} else {
		delete(l.pending, resource)
	}
	return err
}
