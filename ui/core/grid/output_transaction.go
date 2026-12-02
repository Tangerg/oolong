package grid

import "slices"

// Output is a prepared terminal transaction. Preparation does not advance the
// diff baseline or inline anchor. The caller admits Bytes to its one writer and
// then commits, or aborts without accepting any bytes. Settlement runs no user code.
// While an Output is unsettled its canvas cannot begin another operation.
type Output struct {
	payload []byte
	// publication is nil once the transaction has been committed or aborted.
	publication *publication
	apply       func()
}

// Bytes returns a detached payload which an asynchronous writer may own.
func (o *Output) Bytes() []byte { return slices.Clone(o.payload) }

// Len is zero for a settled output; it does not allocate a payload copy.
func (o *Output) Len() int { return len(o.payload) }

// Commit panics if this output was already committed or aborted. It runs only
// after the writer has accepted Bytes, so settlement cannot call user code.
func (o *Output) Commit() {
	if o.publication == nil {
		panic("grid: output already settled")
	}
	o.settle(true)
}

// Abort is idempotent and releases the candidate without advancing the canvas.
func (o *Output) Abort() {
	if o.publication != nil {
		o.settle(false)
	}
}

func (o *Output) settle(commit bool) {
	owner, apply := o.publication, o.apply
	o.payload, o.publication, o.apply = nil, nil, nil
	if commit {
		apply()
	}
	owner.end()
}
