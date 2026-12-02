package publication_test

import (
	"runtime"
	"testing"
	"unsafe"
	"weak"

	"github.com/Tangerg/oolong/ui/core/publication"
	"github.com/Tangerg/oolong/ui/core/text"
)

func TestBatchRetainsItsContentWithoutRetainingThePublisher(t *testing.T) {
	batch, owner := func() (publication.Batch, weak.Pointer[publication.Publisher]) {
		p := newPublisher(t, publication.Config{Width: 8})
		if _, err := p.TryPublish(&block{text: "batch"}); err != nil {
			t.Fatal(err)
		}
		batch := p.Prepare()
		p.Commit(batch, 1)
		return batch, weak.Make(p)
	}()
	runtime.GC()
	if owner.Value() != nil {
		t.Error("retaining a prepared batch kept its publisher alive")
	}
	items := batch.Items()
	if len(items) != 1 || items[0].ID != 1 {
		t.Fatalf("retained batch = %v", items)
	}
	rows, err := items[0].Content.Rows(8)
	if err != nil || len(rows) != 1 || len(rows[0]) != 5 {
		t.Fatalf("retained rows = %v, %v", rows, err)
	}
	runtime.KeepAlive(batch)
}

func TestWriterAdmissionReleasesTheCaptureAndKeepsItsBudget(t *testing.T) {
	p := newPublisher(t, publication.Config{Width: 8})
	const target = "https://example.test/frozen-publication"
	body := text.NewBlock(text.BlockConfig{Lines: []text.Line{{{Text: "capture", Link: target}}}})
	receipt, err := p.TryPublish(body)
	if err != nil {
		t.Fatal(err)
	}
	captured := func() weak.Pointer[byte] {
		rows, rowErr := p.Prepare().Items()[0].Content.Rows(8)
		if rowErr != nil || len(rows) != 1 || len(rows[0]) == 0 || rows[0][0].Link != target {
			t.Fatalf("captured link = %v, %v", rows, rowErr)
		}
		// The detached cell shares this immutable string with the frozen content.
		return weak.Make(unsafe.StringData(rows[0][0].Link)) //nolint:gosec // The weak probe observes collection and never dereferences or writes the string.
	}()
	_, cost := p.Pending()
	p.Commit(p.Prepare(), 1)
	runtime.GC()
	if captured.Value() != nil {
		t.Error("the writer's in-flight receipt kept its frozen capture alive")
	}
	if n, bytes := p.Pending(); n != 1 || bytes != cost || cost == 0 {
		t.Fatalf("in-flight capacity = %d items, %d bytes, want one item and %d bytes", n, bytes, cost)
	}
	p.Written(1)
	if n, bytes := p.Pending(); n != 0 || bytes != 0 || receipt.Snapshot().State != publication.Written {
		t.Fatalf("settled capacity = %d items, %d bytes, receipt = %+v", n, bytes, receipt.Snapshot())
	}
}
