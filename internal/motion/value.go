package motion

import (
	"math"
	"time"
)

// precision is how close a value must be to its target, and how slow it must be,
// before a spring is considered settled.
const precision = 0.001

// maxStep is the largest integration step a spring takes in one substep. Smaller
// steps keep a fast spring stable for any frame time.
const maxStep = 4 * time.Millisecond

// Value is one animated number. Its zero value is a settled value at 0.
type Value struct {
	current    float64
	from       float64
	target     float64
	velocity   float64
	transition Transition
	elapsed    time.Duration
	active     bool
}

// New returns a settled value at initial.
func New(initial float64) *Value {
	return &Value{current: initial, target: initial}
}

// Current reports the value the last frame should draw.
func (v *Value) Current() float64 {
	return v.current
}

// Target reports the value the animation is heading to.
func (v *Value) Target() float64 {
	return v.target
}

// Active reports whether the value has not reached its target yet.
func (v *Value) Active() bool {
	return v.active
}

// Jump sets the value and the target at once, ending any animation.
func (v *Value) Jump(value float64) {
	v.current = value
	v.from = value
	v.target = value
	v.velocity = 0
	v.elapsed = 0
	v.active = false
}

// Start animates toward target with t. Setting the same target and transition while
// the value is already moving keeps the animation going instead of restarting it.
func (v *Value) Start(target float64, t Transition) {
	if target == v.target && t == v.transition && v.active {
		return
	}
	if t.Type == Instant || (t.Type == Tween && t.Duration <= 0) {
		v.Jump(target)
		return
	}
	if v.current == target && v.velocity == 0 {
		v.Jump(target)
		return
	}
	v.from = v.current
	v.target = target
	v.transition = t
	v.elapsed = 0
	v.active = true
}

// Step advances the animation by dt and reports whether it is still active. Once a
// value settles it stops stepping, so an idle loop has no work to do.
func (v *Value) Step(dt time.Duration) bool {
	if !v.active {
		return false
	}
	if dt <= 0 {
		return true
	}
	switch v.transition.Type {
	case Spring:
		v.stepSpring(dt)
	default:
		v.stepTween(dt)
	}
	return v.active
}

func (v *Value) stepTween(dt time.Duration) {
	v.elapsed += dt
	progress := float64(v.elapsed) / float64(v.transition.Duration)
	if progress >= 1 {
		v.current = v.target
		v.velocity = 0
		v.active = false
		return
	}
	v.current = v.from + (v.target-v.from)*ease(v.transition.Ease, progress)
}

func (v *Value) stepSpring(dt time.Duration) {
	stiffness, damping, mass := v.transition.springParams()
	remaining := dt
	for remaining > 0 && v.active {
		step := min(remaining, maxStep)
		remaining -= step
		seconds := step.Seconds()
		acceleration := (-stiffness*(v.current-v.target) - damping*v.velocity) / mass
		v.velocity += acceleration * seconds
		v.current += v.velocity * seconds
		if math.Abs(v.current-v.target) < precision && math.Abs(v.velocity) < precision {
			v.current = v.target
			v.velocity = 0
			v.active = false
		}
	}
}
