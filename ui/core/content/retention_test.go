package content_test

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"unsafe"
	"weak"

	"github.com/Tangerg/oolong/ui/core/content"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/internal/testcheck"
)

func TestRegistryRetainsOnlyItsNormalizedBindingNames(t *testing.T) {
	registry, source, err := func() (*content.Registry, weak.Pointer[byte], error) {
		format := "plain" + strings.Repeat(" ", 32<<10)
		reference := weak.Make(unsafe.StringData(format)) //nolint:gosec // Observe retained backing storage without reading its bytes.
		render := func(context.Context, string, grid.Drawable) (grid.Drawable, error) { return new(text.Block), nil }
		registry, err := content.New(content.Config{Bindings: []content.Binding{{Format: content.Format(format), Render: render}}})
		return registry, reference, err
	}()
	testcheck.NoError(t, err)
	runtime.GC()
	retained := source.Value() != nil
	runtime.KeepAlive(registry)
	if retained {
		t.Fatal("registry's short binding name retained discarded normalization input")
	}
}
