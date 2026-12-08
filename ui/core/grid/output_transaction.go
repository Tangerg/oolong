package grid

// Output is a prepared terminal transaction. Copies refer to the same candidate
// on its canvas goroutine. Take its bytes for writer admission, then Commit on
// success or Abort on refusal. The canvas stays busy until settlement.
type Output struct{ state *outputState }

type outputState struct {
	payload []byte
	owner   *publication
	apply   func()
}

// TakeBytes transfers the encoded buffer to the caller. It returns nil for an
// empty frame, after the first transfer or after settlement. The transferred
// bytes remain valid across subsequent frames.
func (o Output) TakeBytes() []byte {
	if o.state == nil {
		return nil
	}
	payload := o.state.payload
	o.state.payload = nil
	return payload
}

// Commit publishes the accepted display. It panics if this candidate has
// already settled or is the zero Output.
func (o Output) Commit() {
	if o.state == nil || o.state.owner == nil {
		panic("grid: output already settled")
	}
	o.state.apply()
	o.state.release()
}

// Abort releases the candidate without advancing the canvas. It is idempotent.
func (o Output) Abort() {
	if o.state != nil && o.state.owner != nil {
		o.state.release()
	}
}

func (s *outputState) release() {
	s.owner.end()
	*s = outputState{}
}
