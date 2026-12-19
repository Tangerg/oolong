// Package mermaid prepares diagrams for terminal display and export with Sketch.
// Operations run synchronously on the caller. A Diagram can be shared by workers.
package mermaid

import (
	"errors"
	"fmt"
	"image/png"
	"io"
	"sync"
	"unicode/utf8"

	"tuios.dev/sketch"
	"tuios.dev/sketch/raster"
	"tuios.dev/sketch/text"
)

// Sketch requires Rare to run before the first text drawing in any goroutine.
func init() { text.Rare() }

// Config selects a named Sketch theme. The zero value uses Pele's default palette.
type Config struct{ Theme string }

// Diagram owns one parsed model. Some Sketch diagram types populate layout
// caches on first use, so even two readers must not enter the model together.
// A Diagram must not be copied.
type Diagram struct {
	mu    sync.Mutex
	model *sketch.Diagram
	theme *sketch.Theme
	svg   string
}

const maxSourceBytes = 64 << 10

// Parse reads a complete UTF-8 source. Sketch reports syntax and limit errors
// as *sketch.Error. The terminal budget admits 64 KiB and 500 flowchart edges.
func Parse(source string, cfg Config) (*Diagram, error) {
	if len(source) > maxSourceBytes {
		return nil, &sketch.Error{Code: sketch.CodeLimit, Message: fmt.Sprintf("mermaid: source exceeds %d bytes", maxSourceBytes)}
	}
	if !utf8.ValidString(source) {
		return nil, errors.New("mermaid: source must be UTF-8")
	}
	var theme *sketch.Theme
	if cfg.Theme != "" {
		var ok bool
		if theme, ok = sketch.ThemeNamed(cfg.Theme); !ok {
			return nil, fmt.Errorf("mermaid: unknown Sketch theme %q", cfg.Theme)
		}
	}
	// Sketch counts UTF-16 units. For valid UTF-8 that count never exceeds
	// the byte length, so this keeps the byte budget authoritative.
	model, err := sketch.Parse(source, sketch.ParseOptions{Limit: maxSourceBytes, MaxEdges: 500})
	if err != nil {
		return nil, err
	}
	return &Diagram{model: model, theme: theme}, nil
}

// Text draws Unicode lines fitted to columns. Zero gives the natural width.
func (d *Diagram) Text(columns int) ([]string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return text.Draw(d.model, text.Options{Cols: columns})
}

// SVG returns the self-contained vector drawing used for PNG. Source links and
// external images are disabled for exports that open in a system viewer.
func (d *Diagram) SVG() (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.svg == "" {
		off := false
		out, err := d.model.RenderSVG(sketch.RenderOptions{Theme: d.theme, Links: &off, Images: &off, AutoDirection: &off})
		if err != nil {
			return "", err
		}
		d.svg = out.Data
	}
	return d.svg, nil
}

// WritePNG encodes the transparent drawing directly to w, up to 16 million
// pixels. Raster text uses Sketch's embedded fonts. SVG and Text retain labels
// whose glyphs those fonts lack.
func (d *Diagram) WritePNG(w io.Writer) error {
	svg, err := d.SVG()
	if err != nil {
		return err
	}
	img, err := raster.Draw(svg, raster.Options{MaxPixels: 16_000_000, Readable: true})
	if err != nil {
		return err
	}
	return png.Encode(pngOutput{dst: w}, img)
}

// image/png checks write errors but ignores short counts. A missing part of
// a chunk makes the entire export unusable.
type pngOutput struct{ dst io.Writer }

func (w pngOutput) Write(data []byte) (int, error) {
	n, err := w.dst.Write(data)
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}
	return n, err
}
