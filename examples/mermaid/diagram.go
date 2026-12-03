package main

import (
	"bytes"
	"context"
	"errors"
	"image"

	"github.com/Tangerg/oolong/examples/internal/markdownlook"
	"github.com/Tangerg/oolong/extensions/markdown"
	"github.com/Tangerg/oolong/extensions/mermaid"
	"github.com/Tangerg/oolong/ui/core/graphics"
	"github.com/Tangerg/oolong/ui/core/grid"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/text"
	"github.com/Tangerg/oolong/ui/kit"
)

type diagram struct {
	source    string
	work      *program.Scope
	model     *mermaid.Diagram
	requested previewSize
	preparing bool
	png       []byte
	exported  map[string]string
	exporting bool
	notice    string
	failure   error
}

// Pictures scale at placement time. Text layout depends on the available columns.
type previewSize struct {
	columns int
	cell    image.Point
}

type preview struct {
	model *mermaid.Diagram
	lines []string
	png   []byte
	image graphics.Resource
}

func (s *diagramScreen) show(source string) {
	if s.current.work != nil {
		s.current.work.Close()
	}
	s.current = diagram{source: source}
	if err := errors.Join(s.present(nil), s.images.releaseAll()); err != nil {
		s.current.failure = err
		return
	}
	s.current.work, s.current.failure = s.runtime.NewScope(program.ScopeConfig{})
}

func (s *diagramScreen) pictureCell() (image.Point, bool) {
	images := s.runtime.Images()
	cell, known := images.CellSize()
	return cell, images.Protocol().Supports(graphics.Live) && known && cell.X > 0 && cell.Y > 0
}

func (s *diagramScreen) size(columns int) previewSize {
	if cell, ok := s.pictureCell(); ok && !s.textOnly {
		return previewSize{cell: cell}
	}
	return previewSize{columns: columns}
}

// Frame preparation observes resizes on the owner. While a drawing is running,
// the next frame supplies the latest width, so intermediate widths queue no work.
func (s *diagramScreen) prepareFrame(width, _ int) (bool, error) {
	d := &s.current
	if width > 0 && d.work != nil && d.work.Context().Err() == nil && !d.preparing {
		if want := s.size(width); want != d.requested && (d.model != nil || d.failure == nil) {
			s.drawPreview(want)
		}
	}
	return true, nil
}

func (s *diagramScreen) drawPreview(want previewSize) {
	d := &s.current
	if d.requested != (previewSize{}) {
		if err := errors.Join(s.present(nil), s.images.releaseAll()); err != nil {
			d.requested, d.failure = want, err
			return
		}
	}
	d.requested, d.preparing, d.failure, d.notice = want, true, nil, ""
	model, source, cached := d.model, d.source, d.png
	err := s.start(func(ctx context.Context) (preview, error) {
		return s.prepare(ctx, source, model, cached, want)
	}, func(p preview, err error) {
		d.preparing, d.model = false, p.model
		d.png = p.png
		if err != nil {
			d.failure = err
			return
		}
		if width, _ := s.runtime.Size(); s.size(width) != want {
			return
		}
		if p.image.Live() {
			d.failure = s.present(kit.Image{Of: p.image, Cell: want.cell, MaxRows: 16, Alt: "Mermaid diagram", Theme: s.theme})
			return
		}
		if p.lines == nil {
			d.notice = "Showing source for this locale. Open SVG to view the diagram."
			return
		}
		lines := make([]text.Line, len(p.lines))
		for i, line := range p.lines {
			lines[i] = text.Of(line, s.theme.Text)
		}
		d.failure = s.present(text.NewBlock(text.BlockConfig{Lines: lines}))
	})
	if err != nil {
		d.preparing, d.failure = false, err
	}
}

func (s *diagramScreen) prepare(ctx context.Context, source string, model *mermaid.Diagram, png []byte, size previewSize) (preview, error) {
	p, err := s.withRenderSlot(ctx, func() (preview, error) {
		return s.draw(ctx, source, preview{model: model, png: png}, size.columns)
	})
	if err != nil || size.columns > 0 {
		return p, err
	}
	if err = context.Cause(ctx); err != nil {
		return p, err
	}
	upload, err := s.runtime.Images().Transmit(ctx, p.png)
	if err == nil {
		p.image, err = s.images.receive(ctx, upload)
	}
	return p, err
}

func (s *diagramScreen) draw(ctx context.Context, source string, p preview, columns int) (preview, error) {
	var err error
	if p.model == nil {
		if p.model, err = mermaid.Parse(source, s.config); err != nil {
			return p, err
		}
	}
	if err = context.Cause(ctx); err != nil {
		return p, err
	}
	if columns > 0 {
		if text.PrefersUnicode(s.runtime.Environment().Locale()) {
			p.lines, err = p.model.Text(columns)
		}
		return p, err
	}
	if p.png == nil {
		var buf bytes.Buffer
		if err = p.model.WritePNG(&buf); err != nil {
			return p, err
		}
		p.png = buf.Bytes()
	}
	return p, nil
}

// Preview and export share a slot because a revoked Sketch call still owns
// its working memory until it returns. Waiting workers leave on cancellation.
func (s *diagramScreen) withRenderSlot[T any](ctx context.Context, run func() (T, error)) (value T, err error) {
	select {
	case s.renderSlot <- struct{}{}:
		defer func() { <-s.renderSlot }()
	case <-ctx.Done():
		return value, context.Cause(ctx)
	}
	if err = context.Cause(ctx); err != nil {
		return value, err
	}
	return run()
}

func (s *diagramScreen) start[T any](run func(context.Context) (T, error), apply func(T, error)) error {
	s.workers.Add(1)
	_, err := s.runtime.Start(s.current.work, program.Work[T]{
		Run: func(ctx context.Context) (T, error) {
			defer s.workers.Done()
			return run(ctx)
		},
		Apply: apply,
	})
	if err != nil {
		s.workers.Done()
	}
	return err
}

func (s *diagramScreen) present(child grid.Drawable) error {
	look := markdownlook.New(s.theme, s.runtime.Environment().Locale())
	if child != nil {
		look.SetRenderer(markdown.FencedCode, func(info, _ string) (grid.Drawable, error) {
			if info != "mermaid" {
				return nil, markdown.ErrUnhandled
			}
			return child, nil
		})
	}
	var err error
	s.doc, err = markdown.Render("# Mermaid as embedded content\n\n```mermaid\n"+s.current.source+"\n```", look)
	return err
}
