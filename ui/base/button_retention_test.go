package base_test

import (
	"runtime"
	"strings"
	"testing"
	"unsafe"
	"weak"

	"github.com/Tangerg/oolong/ui/base"
)

func BenchmarkButtonUnchangedLabel(b *testing.B) {
	const label = "Start session"
	button := base.NewButton(base.ButtonConfig{Label: label})
	b.ReportAllocs()
	for b.Loop() {
		button.SetLabel(label)
	}
}

func TestButtonSetLabelDetachesTheInputBuffer(t *testing.T) {
	button := base.NewButton(base.ButtonConfig{})
	source := func() weak.Pointer[byte] {
		buffer := strings.Repeat("label", 8192)
		button.SetLabel(buffer[:5])
		return weak.Make(unsafe.StringData(buffer)) //nolint:gosec // Observe the source allocation without dereferencing it.
	}()
	runtime.GC()
	if source.Value() != nil || button.Label() != "label" {
		t.Fatal("the button must retain its label independently of the source buffer")
	}
	runtime.KeepAlive(button)
}

func TestButtonReleasesReplacedConstructionLabel(t *testing.T) {
	button, oldLabel := func() (*base.Button, weak.Pointer[byte]) {
		label := strings.Repeat("original label", 1024)
		button := base.NewButton(base.ButtonConfig{Label: label})
		reference := weak.Make(unsafe.StringData(label)) //nolint:gosec // Observe the backing allocation without dereferencing its bytes.
		button.SetLabel("replacement")
		return button, reference
	}()
	runtime.GC()
	retained := oldLabel.Value() != nil
	runtime.KeepAlive(button)
	if retained {
		t.Fatal("button callbacks retained the replaced construction label")
	}
}
