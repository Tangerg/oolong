package main

import (
	"errors"
	"maps"
	"slices"
	"sync"

	"github.com/Tangerg/oolong/ui/core/graphics"
	"github.com/Tangerg/oolong/ui/core/program"
)

// imageLedger has the images that still need to be deleted. Only the UI goroutine uses
// current. A worker can add to pending when the terminal has refused a deletion.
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
	// ReleaseImage can block, so call it without the lock.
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
