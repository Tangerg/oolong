package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/Tangerg/oolong/extensions/mermaid"
	"github.com/Tangerg/oolong/ui/core/program"
)

// Only explicit user actions create files. An accepted export survives replacing
// the source and quitting, so its copied path still names the same diagram.
func (s *diagramScreen) export(ext string, open bool) {
	d := &s.current
	use := func(path string) {
		if open {
			s.openExported(path)
		} else {
			s.copy(path, "Image path copied: "+filepath.Base(path), "Clipboard unavailable: "+path)
		}
	}
	switch {
	case d.exported[ext] != "":
		use(d.exported[ext])
		return
	case d.model == nil:
		d.notice = "Diagram is not ready"
		return
	case d.exporting:
		return
	}
	model, png := d.model, d.png
	d.exporting = true
	d.notice = "Saving diagram…"
	_, err := d.work.Start(program.Work[string]{
		Run: func(ctx context.Context) (string, error) {
			return s.withRenderSlot(ctx, func() (string, error) { return writeExport(ext, model, png) })
		},
		Apply: func(path string, err error) {
			d.exporting = false
			if err != nil {
				d.notice = err.Error()
				return
			}
			if d.exported == nil {
				d.exported = make(map[string]string)
			}
			d.exported[ext] = path
			use(path)
		},
		Discard: func(path string, _ error) error {
			if path != "" {
				return os.Remove(path)
			}
			return nil
		},
	})
	if err != nil {
		d.exporting, d.notice = false, err.Error()
	}
}

func writeExport(ext string, model *mermaid.Diagram, png []byte) (string, error) {
	dir, err := filepath.Abs(os.TempDir())
	if err != nil {
		return "", err
	}
	file, err := os.CreateTemp(dir, "oolong-diagram-*"+ext)
	if err != nil {
		return "", err
	}
	switch ext {
	case ".svg":
		var svg string
		if svg, err = model.SVG(); err == nil {
			_, err = io.WriteString(file, svg)
		}
	case ".png":
		if png == nil {
			err = model.WritePNG(file)
		} else {
			_, err = file.Write(png)
		}
	default:
		err = fmt.Errorf("unsupported export format %q", ext)
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return "", errors.Join(err, os.Remove(file.Name()))
	}
	return file.Name(), nil
}

func (s *diagramScreen) openExported(path string) {
	open := s.open
	_, err := s.current.work.Start(program.Work[struct{}]{
		Run: func(ctx context.Context) (struct{}, error) {
			ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			return struct{}{}, open(ctx, path)
		},
		Apply: func(_ struct{}, err error) {
			if err != nil {
				s.current.notice = err.Error()
			} else {
				s.current.notice = "Opened image: " + filepath.Base(path)
			}
		},
		// Join the platform launcher before the session returns to the shell.
		Discard: func(struct{}, error) error { return nil },
	})
	if err != nil {
		s.current.notice = err.Error()
	}
}
