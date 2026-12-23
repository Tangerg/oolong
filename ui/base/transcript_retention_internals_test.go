package base

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"testing"
	"weak"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/persistent"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

type retainedBlock struct{ payload []byte }

func (b *retainedBlock) HeightForWidth(int) int { return 1 }
func (b *retainedBlock) Draw(grid.View)         {}
func (b *retainedBlock) Rows(int) []text.Row {
	return []text.Row{{Content: text.Line{{Text: string(b.payload)}}}}
}

func TestTranscriptCommitReleasesPayloadAndPlacement(t *testing.T) {
	p := transcriptPublisher(t)
	if _, err := p.TryPublish(identityBlock{}); err != nil {
		t.Fatal(err)
	}
	transcript := NewTranscript(TranscriptConfig{Publisher: p, MaxItems: 1024})
	items := make([]*TranscriptItem, 1024)
	for i := range items {
		var err error
		items[i], err = transcript.Add(&retainedBlock{payload: []byte{byte(i)}})
		testcheck.NoError(t, err)
	}
	stageTranscriptForTest(transcript, 80)
	for sequence := uint64(1); sequence <= 1023; sequence++ {
		p.Commit(p.Prepare(), sequence)
		p.Written(sequence)
		p.FlushNotifications()
	}
	for _, item := range items[:1023] {
		if item.source != nil || item.cancel != nil || item.State() != ContentRetired {
			t.Fatal("retired handle retains content or subscription")
		}
	}
	if transcript.Len() != 1 || transcript.Item(items[1023].ID()).Body() == nil {
		t.Fatal("live content lost its identity")
	}
	if transcript.Item(items[0].ID()) != nil || items[0].Body() != nil {
		t.Fatal("retired identity still resolves")
	}
	stageTranscriptForTest(transcript, 80)
	if transcript.Layout().StartRow() != 1023 || transcript.Layout().Height() != 1 {
		t.Fatalf("retained extent=%d+%d", transcript.Layout().StartRow(), transcript.Layout().Height())
	}
	if transcript.geometry.Value().blocks.Len() != 1 {
		t.Fatal("new projection retains retired placements")
	}
}

func TestShorterTranscriptReleasesDiscardedRows(t *testing.T) {
	for _, tc := range []struct {
		tail []text.Row
		want string
	}{
		{nil, "0\n1"},
		{[]text.Row{{Content: text.Of("new", grid.Style{})}}, "0\n1\nnew"},
	} {
		current, discarded := func() (*transcriptTextMap, weak.Pointer[text.Span]) {
			rows := make([]text.Row, 1024)
			for i := range rows {
				rows[i].Content = text.Of(strconv.Itoa(i), grid.Style{})
			}
			old := newTranscriptTextMap(persistent.Sequence[transcriptRow]{}, 0, slices.Values(rows))
			return newTranscriptTextMap(old.rows, 2, slices.Values(tc.tail)), weak.Make(&rows[len(rows)-1].Content[0])
		}()
		runtime.GC()
		if discarded.Value() != nil {
			t.Errorf("retaining two lines and %d new rows kept the removed suffix alive", len(tc.tail))
		}
		if got := joinPieces(current.pieces(text.Range{End: current.end()})); got != tc.want {
			t.Errorf("shortened text = %q, want %q", got, tc.want)
		}
	}
}

func TestTranscriptCommittedHeapDoesNotFollowSessionAge(t *testing.T) {
	if os.Getenv("OOLONG_TRANSCRIPT_HEAP_PROBE") != "" {
		transcriptHeapProbe(t)
		return
	}

	small := transcriptHeap(t, 512)
	large := transcriptHeap(t, 1024)
	const noise = 8 << 20
	if large > small+noise {
		t.Fatalf("live heap grew with committed history: 512 blocks=%d bytes, 1024 blocks=%d bytes", small, large)
	}
}

func transcriptHeap(t *testing.T, blocks int) uint64 {
	t.Helper()
	exe, err := os.Executable()
	testcheck.NoError(t, err)
	// The executable is the already-running test binary returned by the runtime, not
	// user input. A fresh process is what keeps one probe's heap from biasing the next.
	cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestTranscriptCommittedHeapDoesNotFollowSessionAge$") //nolint:gosec // exe is os.Executable, never user input.
	cmd.Env = append(os.Environ(),
		"OOLONG_TRANSCRIPT_HEAP_PROBE=1",
		"OOLONG_TRANSCRIPT_BLOCKS="+strconv.Itoa(blocks),
	)
	out, err := cmd.Output()
	if err != nil {
		var diagnostic []byte
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			diagnostic = exit.Stderr
		}
		t.Fatalf("heap probe for %d blocks: %v\nstdout:\n%s\nstderr:\n%s", blocks, err, out, diagnostic)
	}
	for line := range strings.SplitSeq(string(out), "\n") {
		if value, ok := strings.CutPrefix(line, "OOLONG_HEAP="); ok {
			n, err := strconv.ParseUint(value, 10, 64)
			if err != nil {
				t.Fatalf("heap probe returned %q: %v", value, err)
			}
			return n
		}
	}
	t.Fatalf("heap probe returned no measurement:\n%s", out)
	return 0
}

func transcriptHeapProbe(t *testing.T) {
	t.Helper()
	blocks, err := strconv.Atoi(os.Getenv("OOLONG_TRANSCRIPT_BLOCKS"))
	if err != nil || blocks <= 0 {
		t.Fatalf("invalid block count %q", os.Getenv("OOLONG_TRANSCRIPT_BLOCKS"))
	}
	p := transcriptPublisher(t)
	transcript := NewTranscript(TranscriptConfig{Publisher: p})
	for sequence := 1; sequence <= blocks; sequence++ {
		if _, err := transcript.Add(&retainedBlock{payload: make([]byte, 64<<10)}); err != nil {
			t.Fatal(err)
		}
		p.Commit(p.Prepare(), uint64(sequence))
		p.Written(uint64(sequence))
		p.FlushNotifications()
	}
	stageTranscriptForTest(transcript, 80)
	runtime.GC()
	debug.FreeOSMemory()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	fmt.Printf("OOLONG_HEAP=%d\n", stats.HeapAlloc)
	runtime.KeepAlive(transcript)
	runtime.KeepAlive(p)
}
