package grid

// viewScope is the right to draw into a canvas. A view shares it with its subviews
// until the surface closes it.
type viewScope struct {
	parent      *viewScope
	guard       func() error
	publication *publication
	open        bool
}

func (s *viewScope) requireWritable() {
	for ; s != nil; s = s.parent {
		if !s.open {
			panic("grid: drawing through an expired canvas view")
		}
		if s.guard != nil {
			if err := s.guard(); err != nil {
				panic(err)
			}
		}
		if s.publication != nil {
			s.publication.requireIdle()
		}
	}
}

// RestrictWrites returns a view that calls guard before every write and panics with
// the error it returns. The guard must have no side effects. Subviews keep every
// guard of their parents.
func (v View) RestrictWrites(guard func() error) View {
	if guard != nil {
		v.scope = &viewScope{parent: v.scope, guard: guard, open: true}
	}
	return v
}

func (s *Surface) borrow(owner *publication) View {
	s.endDrawing()
	s.drawing = &viewScope{publication: owner, open: true}
	view := s.View()
	view.scope = s.drawing
	return view
}

func (s *Surface) endDrawing() {
	if s.drawing != nil {
		s.drawing.open = false
		s.drawing.publication = nil
		s.drawing = nil
	}
}
