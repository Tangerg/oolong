// Package content dispatches explicit format names to application-configured
// renderers. It imports no format implementation and has no global registry.
package content

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
)

// Format is an explicit content label, normalized by trimming space and folding
// ASCII letters to lowercase. Labels contain letters, digits, '.', '+' or '-'.
type Format string

// Renderer prepares passive content. The caller chooses the execution goroutine.
// A readable result and an error may coexist. Results must remain semantically
// stable while displayed; context does not make a renderer cancellable by itself.
//
// earlier is the caller's result for an earlier source of the same content, or
// nil. A renderer may keep the parts of it that the new source still determines,
// so a growing document costs its new tail instead of its whole length. It reads
// earlier concurrently with its display and never mutates it, and anything it
// does not recognize as its own work gives it nothing to keep.
type Renderer func(ctx context.Context, source string, earlier grid.Drawable) (grid.Drawable, error)

// Binding associates one format with its sole renderer.
type Binding struct {
	Format Format
	Render Renderer
}

// Config contains the complete instance-local set of bindings.
type Config struct{ Bindings []Binding }

// Registry owns an immutable dispatch table. Concurrent calls are safe only when
// the configured renderers support them; returned content has its own ownership.
// The zero Registry is empty.
type Registry struct{ renderers map[string]Renderer }

// ErrUnknownFormat means that this instance has no implementation for a format.
var ErrUnknownFormat = errors.New("content: unknown format")

// ErrInvalidResult means a renderer returned nil content without an error.
var ErrInvalidResult = errors.New("content: renderer returned no content")

// New validates and copies the bindings. Duplicate normalized names, invalid
// names and nil renderers fail construction; configuration order never wins.
func New(cfg Config) (*Registry, error) {
	r := &Registry{renderers: make(map[string]Renderer, len(cfg.Bindings))}
	for _, binding := range cfg.Bindings {
		name, err := binding.Format.canonical()
		if err != nil {
			return nil, err
		}
		if binding.Render == nil {
			return nil, fmt.Errorf("content: nil renderer for %q", name)
		}
		if _, exists := r.renderers[name]; exists {
			return nil, fmt.Errorf("content: duplicate format %q", name)
		}
		r.renderers[strings.Clone(name)] = binding.Render
	}
	return r, nil
}

// Render selects exactly one renderer for a one-shot result, so the renderer has
// nothing earlier to keep. Cancellation before dispatch prevents the call; after
// dispatch the renderer owns cancellation. Errors preserve their identity for
// errors.Is/As. No alternative renderer is tried after failure.
func (r *Registry) Render(ctx context.Context, format Format, source string) (grid.Drawable, error) {
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	name, err := format.canonical()
	if err != nil {
		return nil, err
	}
	render := r.renderers[name]
	if render == nil {
		return nil, fmt.Errorf("%w: %q", ErrUnknownFormat, name)
	}
	result, err := checkedResult(render(ctx, source, nil))
	if err != nil {
		return result, fmt.Errorf("content: render %q: %w", name, err)
	}
	return result, nil
}

// canonical is f as one dispatch key: trimmed, lowercase, and refused when it
// holds anything a label may not.
func (f Format) canonical() (string, error) {
	name := strings.TrimSpace(string(f))
	if name == "" {
		return "", errors.New("content: empty format")
	}
	for _, r := range name {
		valid := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '+' || r == '-'
		if !valid {
			return "", fmt.Errorf("content: invalid format %q", f)
		}
	}
	return strings.ToLower(name), nil
}

// Typed nils are possible through either renderer entry point. A missing body
// can only represent failure, and an existing cause belongs to the renderer.
func checkedResult(body grid.Drawable, err error) (grid.Drawable, error) {
	if !grid.IsNilDrawable(body) {
		return body, err
	}
	if err == nil {
		err = ErrInvalidResult
	}
	return nil, err
}
