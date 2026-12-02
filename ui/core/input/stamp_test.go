package input_test

import (
	"image"
	"testing"
	"time"

	"github.com/Tangerg/oolong/ui/core/input"
)

func TestStampGivesTimedEventsOneTransportArrival(t *testing.T) {
	at := time.Unix(42, 17)
	kept := at.Add(-time.Second)
	if got := input.Stamp(input.Key{Code: input.Enter}, at).(input.Key).At; got != at {
		t.Fatalf("key arrival = %v", got)
	}
	if got := input.Stamp(input.Mouse{Pos: image.Pt(3, 4)}, at).(input.Mouse).At; got != at {
		t.Fatalf("mouse arrival = %v", got)
	}
	if got := input.Stamp(input.Paste{Text: "untimed"}, at); got != (input.Paste{Text: "untimed"}) {
		t.Fatalf("untimed event changed to %#v", got)
	}
	if got := input.Stamp(input.Key{Code: input.Esc, At: kept}, at).(input.Key).At; got != kept {
		t.Fatalf("existing arrival changed from %v to %v", kept, got)
	}
}
