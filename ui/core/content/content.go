// Package content renders content by format name, with renderers the application
// configures.
package content

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Tangerg/oolong/ui/core/grid"
)

// Format names a kind of content with letters, digits, '.', '+' and '-'. Surrounding
// space and ASCII case do not matter.
type Format string

// Renderer prepares content on the goroutine that calls it. It may return a readable
// result together with an error, and must not change the result afterwards.
//
// earlier is the result for an earlier source of the same content, or nil. A renderer
// may reuse the parts that source still determines. It must not change earlier, which
// may be on display at the same time.
type Renderer func(ctx context.Context, source string, earlier grid.Drawable) (grid.Drawable, error)

type Binding struct {
	Format Format
	Render Renderer
}

type Config struct{ Bindings []Binding }

// Registry is an immutable set of renderers, as safe for concurrent use as they are.
// The zero Registry is empty.
type Registry struct{ renderers map[string]Renderer }

var ErrUnknownFormat = errors.New("content: unknown format")

var ErrInvalidResult = errors.New("content: renderer returned no content")

// New copies the bindings. It fails for an invalid or duplicate format and for a nil
// renderer.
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

// Render calls the renderer bound to format, with no earlier result. It does not call
// it once ctx is done.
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

// A typed nil is a missing result too.
func checkedResult(body grid.Drawable, err error) (grid.Drawable, error) {
	if !grid.IsNilDrawable(body) {
		return body, err
	}
	if err == nil {
		err = ErrInvalidResult
	}
	return nil, err
}
