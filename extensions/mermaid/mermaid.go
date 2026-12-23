// Package mermaid draws Mermaid diagrams with Sketch, as text or as an image.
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

// Config has the name of a Sketch theme. An empty one means the default.
type Config struct{ Theme string }

// Diagram is a parsed diagram. It is safe for concurrent use. Its lock is needed even for
// reading, because Sketch fills caches in the model when it draws. A Diagram must not be
// copied.
type Diagram struct {
	mu    sync.Mutex
	model *sketch.Diagram
	theme *sketch.Theme
	svg   string
}

const maxSourceBytes = 64 << 10

// Parse accepts UTF-8 of up to 64 KiB and flowcharts with up to 500 edges. It returns a
// *sketch.Error for a syntax error or an exceeded limit.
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
	// Sketch counts UTF-16 units, which are never more than the bytes.
	model, err := sketch.Parse(source, sketch.ParseOptions{Limit: maxSourceBytes, MaxEdges: 500})
	if err != nil {
		return nil, err
	}
	return &Diagram{model: model, theme: theme}, nil
}

// Text draws the diagram with Unicode lines within columns. Zero means its natural width.
func (d *Diagram) Text(columns int) ([]string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return text.Draw(d.model, text.Options{Cols: columns})
}

// SVG returns the drawing without links and external images, because other programs open
// it.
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

// WritePNG writes an image of up to 16 million pixels with a transparent background. It
// uses the fonts of Sketch, which lack some characters that the other formats show.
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

// pngOutput reports a short write, which image/png ignores.
type pngOutput struct{ dst io.Writer }

func (w pngOutput) Write(data []byte) (int, error) {
	n, err := w.dst.Write(data)
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}
	return n, err
}
