package grid_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestInlineFinishCannotOvertakeAnUnsettledFrame(t *testing.T) {
	canvas := grid.NewInline(20, 2)
	inline(t, canvas, grid.Cursor{}, lines("live"))
	frozen := captureInline(t, canvas, content(1, lines("accepted")))
	canvas.Frame().Text(0, 0, "live", grid.Style{})
	candidate, err := canvas.Prepare(frozen)
	testcheck.NoError(t, err)
	rejectsPublicationReentry(t, func() { _, _ = canvas.PrepareFinish() })
	candidate.Abort()
	var output bytes.Buffer
	testcheck.NoError(t, canvas.Flush(&output, frozen))
	if !strings.Contains(output.String(), "accepted") {
		t.Fatal("refused finish lost caller-owned contribution")
	}
	output.Reset()
	if err := canvas.Finish(&output); err != nil || output.Len() == 0 {
		t.Fatalf("finish=%v output=%q", err, output.String())
	}
}

func TestInlineAbortedFinishLeavesItsAnchorAndCleanupAvailable(t *testing.T) {
	canvas := grid.NewInline(20, 3)
	inline(t, canvas, grid.Cursor{Visible: true}, lines("one", "two"))
	candidate, err := canvas.PrepareFinish()
	testcheck.NoError(t, err)
	original := candidate.TakeBytes()
	candidate.Abort()
	retry, err := canvas.PrepareFinish()
	testcheck.NoError(t, err)
	if !bytes.Equal(retry.TakeBytes(), original) {
		t.Fatal("aborted finish advanced anchor")
	}
	retry.Commit()
	last, err := canvas.PrepareFinish()
	testcheck.NoError(t, err)
	if len(last.TakeBytes()) != 0 {
		t.Fatal("committed finish emitted cleanup twice")
	}
	last.Commit()
}
