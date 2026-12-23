package anim

import "math"

const (
	defaultFrequency = 0.35
	defaultDamping   = 1.0

	settledDistance = 0.001
	settledSpeed    = 0.001
)

// Spring moves a value to its target and keeps its velocity when the target
// changes. The zero value is settled at zero and does not overshoot.
type Spring struct {
	// Frequency is in radians per tick: higher is stiffer. Zero or less means the
	// default.
	Frequency float64
	// Damping at one arrives without overshooting, below one bounces and above one
	// creeps in. Zero or less means one.
	Damping float64

	target   float64
	position float64
	velocity float64
}

// To keeps the velocity. A non-finite target panics.
func (s *Spring) To(target float64) {
	requireFinite(target)
	s.target = target
	s.settle()
}

// Set settles the spring at value. A non-finite value panics.
func (s *Spring) Set(value float64) {
	requireFinite(value)
	s.target, s.position, s.velocity = value, value, 0
}

func (s *Spring) Value() float64 { return s.position }

func (s *Spring) Velocity() float64 { return s.velocity }

// Done reports whether the spring is at rest on its target. Tick puts it there once
// distance and velocity are negligible.
func (s *Spring) Done() bool {
	return s.position == s.target && s.velocity == 0
}

func (s *Spring) settle() {
	if math.Abs(s.position-s.target) < settledDistance && math.Abs(s.velocity) < settledSpeed {
		s.Set(s.target)
	}
}

// Tick advances one step. It panics before moving if a parameter is not finite or
// the result cannot be represented.
func (s *Spring) Tick() {
	frequency, damping := s.Frequency, s.Damping
	requireFinite(frequency)
	requireFinite(damping)
	if frequency <= 0 {
		frequency = defaultFrequency
	}
	if damping <= 0 {
		damping = defaultDamping
	}
	if s.Done() {
		return
	}
	step := springResponse(frequency, damping)
	position, velocity := step.advance(s.position, s.target, s.velocity)
	requireFinite(position)
	requireFinite(velocity)
	s.position, s.velocity = position, velocity
	s.settle()
}
