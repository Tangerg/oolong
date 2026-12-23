package grid

// Output is an encoded frame. Take its bytes, then call Commit once they are written
// or Abort if they are not; the canvas is busy until then. Copies share one state,
// and all of them belong to the canvas's goroutine.
type Output struct{ state *outputState }

type outputState struct {
	payload []byte
	owner   *publication
	apply   func()
}

// TakeBytes hands over the encoded bytes, which stay valid. It returns nil for an
// empty frame, on a second call and after settlement.
func (o Output) TakeBytes() []byte {
	if o.state == nil {
		return nil
	}
	payload := o.state.payload
	o.state.payload = nil
	return payload
}

// Commit makes the frame the one on display. It panics if the output is settled
// already or is the zero value.
func (o Output) Commit() {
	if o.state == nil || o.state.owner == nil {
		panic("grid: output already settled")
	}
	o.state.apply()
	o.state.release()
}

// Abort drops the frame and frees the canvas. After settlement it does nothing.
func (o Output) Abort() {
	if o.state != nil && o.state.owner != nil {
		o.state.release()
	}
}

func (s *outputState) release() {
	s.owner.end()
	*s = outputState{}
}
