// Package motion runs the numeric animations of the frame loop: tween curves and
// damped springs. It has no terminal, element, or engine dependency; the loop feeds
// it elapsed time and reads the current value of every animated number.
package motion

import (
	"math"
	"time"
)

// TransitionType selects how a value travels to its target.
type TransitionType uint8

// Transition types. Tween is the zero value.
const (
	// Tween moves from the current value to the target over Duration with Ease.
	Tween TransitionType = iota
	// Spring moves toward the target with a damped spring, which can overshoot.
	Spring
	// Instant jumps straight to the target.
	Instant
)

// Ease is the timing curve of a tween.
type Ease uint8

// Tween easing values. Linear is the zero value.
const (
	Linear Ease = iota
	EaseIn
	EaseOut
	EaseInOut
)

// Transition describes how one value travels to its target, matching the fields of
// Motion's transition prop.
type Transition struct {
	// Type selects a tween, a spring, or an instant jump. Zero is a tween.
	Type TransitionType
	// Duration is how long a tween takes. Zero or negative jumps immediately.
	Duration time.Duration
	// Ease is the tween curve. Zero is linear.
	Ease Ease
	// VisualDuration is the time a spring visually takes to reach the target. Zero
	// uses 300ms. It is ignored when Stiffness and Damping are both set.
	VisualDuration time.Duration
	// Bounce is spring overshoot: 0 does not overshoot, values up to 1 are very
	// bouncy. It is ignored when Stiffness and Damping are both set.
	Bounce float64
	// Stiffness overrides the spring stiffness derived from VisualDuration.
	Stiffness float64
	// Damping overrides the spring damping derived from Bounce.
	Damping float64
	// Mass is the spring mass. Zero uses 1.
	Mass float64
}

// springParams resolves the stiffness, damping, and mass of a spring transition.
func (t Transition) springParams() (stiffness, damping, mass float64) {
	mass = t.Mass
	if mass <= 0 {
		mass = 1
	}
	if t.Stiffness > 0 && t.Damping > 0 {
		return t.Stiffness, t.Damping, mass
	}
	visual := t.VisualDuration
	if visual <= 0 {
		visual = 300 * time.Millisecond
	}
	omega := 2 * math.Pi / visual.Seconds()
	stiffness = omega * omega * mass
	bounce := math.Max(0, math.Min(t.Bounce, 0.99))
	damping = 2 * mass * omega * (1 - bounce)
	return stiffness, damping, mass
}

// ease maps progress in [0, 1] through the curve.
func ease(e Ease, p float64) float64 {
	p = math.Max(0, math.Min(p, 1))
	switch e {
	case EaseIn:
		return p * p * p
	case EaseOut:
		inv := 1 - p
		return 1 - inv*inv*inv
	case EaseInOut:
		if p < 0.5 {
			return 4 * p * p * p
		}
		inv := -2*p + 2
		return 1 - inv*inv*inv/2
	default:
		return p
	}
}
