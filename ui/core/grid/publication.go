package grid

import (
	"errors"
	"io"
)

var errPublicationInterrupted = errors.New("grid: destination write interrupted; publication ended")

// publication refuses calls that would change the canvas while a callback or a
// writer still uses it.
type publication struct {
	active  bool
	failure error
}

func (p *publication) requireIdle() {
	if p.active {
		panic("grid: a publication callback cannot mutate or publish the same canvas")
	}
}

func (p *publication) begin() {
	p.requireIdle()
	p.active = true
}

func (p *publication) end() { p.active = false }

func (p *publication) write(w io.Writer, data []byte) error {
	// w may panic or exit the goroutine after writing part of data. Only a normal return
	// clears this error.
	p.failure = errPublicationInterrupted
	p.failure = writeAll(w, data)
	return p.failure
}

func (p *publication) commit(w io.Writer, prepare func() (Output, error)) error {
	output, err := prepare()
	if err != nil {
		return err
	}
	defer output.Abort()
	if payload := output.TakeBytes(); len(payload) > 0 {
		if err := p.write(w, payload); err != nil {
			return err
		}
	}
	output.Commit()
	return nil
}
