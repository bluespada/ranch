package ranch

import (
	"time"

	"github.com/bluespada/ranch/internal/motion"
)

// Transition describes how an animated value travels to its target, matching the
// transition prop of Motion for React.
type Transition = motion.Transition

// TransitionType selects how a value travels to its target.
type TransitionType = motion.TransitionType

// Ease is the timing curve of a tween.
type Ease = motion.Ease

// Transition types.
const (
	// TransitionTween moves to the target over Duration with Ease.
	TransitionTween TransitionType = motion.Tween
	// TransitionSpring moves toward the target with a damped spring, which can
	// overshoot according to Bounce.
	TransitionSpring TransitionType = motion.Spring
	// TransitionInstant jumps straight to the target.
	TransitionInstant TransitionType = motion.Instant
)

// Tween easing curves.
const (
	// EaseLinear moves at a constant rate and is the zero value.
	EaseLinear Ease = motion.Linear
	// EaseIn starts slow and speeds up.
	EaseIn Ease = motion.EaseIn
	// EaseOut starts fast and slows down.
	EaseOut Ease = motion.EaseOut
	// EaseInOut starts slow, speeds up, and slows down again.
	EaseInOut Ease = motion.EaseInOut
)

// motionSet is the set of motion values the loop steps and checks for activity.
// order keeps registration order so stepping is deterministic even though the
// map answers membership in constant time.
type motionSet struct {
	wake   func()
	values map[*motionValue]struct{}
	order  []*motionValue
	// epoch counts built frames. A value records the epoch it was last read in,
	// and endFrame drops values the finished frame did not read so components
	// that closed stop costing memory and frame time.
	epoch uint64
}

func newMotionSet(wake func()) *motionSet {
	return &motionSet{
		wake:   wake,
		values: make(map[*motionValue]struct{}),
	}
}

// motionValue is one animated number kept by the loop while a frame reads it.
type motionValue struct {
	inner *motion.Value
	stamp uint64
	wake  func()
}

func newMotionValue(initial float64) *motionValue {
	return &motionValue{inner: motion.New(initial)}
}

func (m *motionValue) start(target float64, transition Transition) {
	m.inner.Start(target, transition)
}

func (m *motionValue) step(dt time.Duration) bool { return m.inner.Step(dt) }

func (m *motionValue) active() bool { return m.inner.Active() }

func (m *motionValue) value() float64 { return m.inner.Current() }

// register adds m to the set, marks it as read in the current frame, and binds
// the loop wake function. The map rules out duplicates while order fixes the
// sequence step and active walk.
func (s *motionSet) register(m *motionValue) {
	m.stamp = s.epoch
	if _, ok := s.values[m]; !ok {
		s.values[m] = struct{}{}
		s.order = append(s.order, m)
	}
	if m.wake == nil {
		m.wake = s.wake
	}
}

// beginFrame starts a new frame epoch before the root and route trees read
// their motion values.
func (s *motionSet) beginFrame() { s.epoch++ }

// endFrame drops every motion value the finished frame did not read.
func (s *motionSet) endFrame() {
	if len(s.values) == 0 {
		return
	}
	old := s.order
	kept := old[:0]
	for _, value := range old {
		if value.stamp == s.epoch {
			kept = append(kept, value)
			continue
		}
		delete(s.values, value)
	}
	for i := len(kept); i < len(old); i++ {
		old[i] = nil
	}
	s.order = kept
}

// step advances every registered value by dt.
func (s *motionSet) step(dt time.Duration) {
	for _, value := range s.order {
		value.step(dt)
	}
}

// active reports whether any registered value is still moving.
func (s *motionSet) active() bool {
	for _, value := range s.order {
		if value.active() {
			return true
		}
	}
	return false
}
