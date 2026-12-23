package scene

// frameLedger matches committed frames with the progress of the writer, whichever comes
// first.
type frameLedger struct {
	inFlight []*layoutSnapshot
	written  *layoutSnapshot
	// completion is nil before the first report, which can be of sequence zero.
	completion *uint64
}

// admit records a committed frame. A second frame with the same sequence replaces the first,
// which the writer will never report on its own.
func (l *frameLedger) admit(frame *layoutSnapshot) {
	if n := len(l.inFlight); n != 0 && l.inFlight[n-1].sequence == frame.sequence {
		l.inFlight[n-1] = frame
	} else {
		l.inFlight = append(l.inFlight, frame)
	}
	l.settle()
}

// wrote reports whether anything changed.
func (l *frameLedger) wrote(sequence uint64) bool {
	if l.completion != nil && sequence < *l.completion {
		return false
	}
	changed := l.completion == nil || sequence != *l.completion
	if l.completion == nil {
		l.completion = new(uint64)
	}
	*l.completion = sequence
	return l.settle() || changed
}

func (l *frameLedger) writtenSequence() uint64 {
	if l.completion == nil {
		return 0
	}
	return *l.completion
}

func (l *frameLedger) settle() bool {
	if l.completion == nil {
		return false
	}
	covered := 0
	for covered < len(l.inFlight) && l.inFlight[covered].sequence <= *l.completion {
		covered++
	}
	if covered == 0 {
		return false
	}
	l.written = l.inFlight[covered-1]
	clear(l.inFlight[:covered])
	l.inFlight = l.inFlight[covered:]
	if len(l.inFlight) == 0 {
		l.inFlight = nil
	}
	return true
}
