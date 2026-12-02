package publication

import (
	"runtime"
	"testing"
	"weak"

	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
)

func TestBatchRetainsItsContentWithoutRetainingThePublisher(t *testing.T) {
	batch, owner := func() (Batch, weak.Pointer[Publisher]) {
		p, err := New(Config{Width: 8})
		if err != nil {
			t.Fatal(err)
		}
		body := text.NewBlock(text.BlockConfig{Lines: []text.Line{text.Of("batch", grid.Style{})}})
		if _, err := p.TryPublish(body); err != nil {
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
}

func TestWriterAdmissionReleasesTheCaptureAndKeepsItsBudget(t *testing.T) {
	p, err := New(Config{Width: 8})
	if err != nil {
		t.Fatal(err)
	}
	body := text.NewBlock(text.BlockConfig{Lines: []text.Line{text.Of("capture", grid.Style{})}})
	receipt, err := p.TryPublish(body)
	if err != nil {
		t.Fatal(err)
	}
	captured := weak.Make(p.pending[0])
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
	if n, bytes := p.Pending(); n != 0 || bytes != 0 || receipt.Snapshot().State != Written {
		t.Fatalf("settled capacity = %d items, %d bytes, receipt = %+v", n, bytes, receipt.Snapshot())
	}
}
