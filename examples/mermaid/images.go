package main

import (
	"errors"
	"sync"

	"github.com/Tangerg/oolong/ui/core/graphics"
	"github.com/Tangerg/oolong/ui/core/program"
)

// The screen retains delivered images and any release the host refused.
// A revoked preview can be disposed on a worker while the next one is displayed.
type imageLedger struct {
	host program.ImageHost
	mu   sync.Mutex
	live map[graphics.Resource]struct{}
}

func (l *imageLedger) keep(resource graphics.Resource) {
	if resource.Live() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.live[resource] = struct{}{}
	}
}

func (l *imageLedger) discard(p preview, _ error) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.release(p.image)
}

func (l *imageLedger) releaseAll() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	var failures []error
	for resource := range l.live {
		failures = append(failures, l.release(resource))
	}
	return errors.Join(failures...)
}

func (l *imageLedger) release(resource graphics.Resource) error {
	if resource.Live() {
		if err := l.host.ReleaseImage(resource); err != nil {
			l.live[resource] = struct{}{}
			return err
		}
	}
	delete(l.live, resource)
	return nil
}
