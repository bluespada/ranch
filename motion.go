package ranch

import (
	"sync"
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

// MotionValue is one animated number, the equivalent of useMotionValue. Create it
// with NewMotionValue, drive it with Set, and read it with Current.
//
// While a value is moving the engine keeps drawing frames until it settles; the
// application never starts a ticker for an animation.
type MotionValue struct {
	mutex sync.Mutex
	inner *motion.Value
	wake  func()
	// stamp is the frame epoch that last read this value, so the motion set can
	// drop values a closed component no longer reads.
	stamp uint64
}

// NewMotionValue returns a settled value at initial.
func NewMotionValue(initial float64) *MotionValue {
	return &MotionValue{inner: motion.New(initial)}
}

// Set animates the value toward target with transition and wakes the frame loop.
func (m *MotionValue) Set(target float64, transition Transition) {
	if m == nil {
		return
	}
	m.mutex.Lock()
	m.inner.Start(target, transition)
	wake := m.wake
	m.mutex.Unlock()
	if wake != nil {
		wake()
	}
}

// Jump sets the value and its target at once, ending any animation, and wakes
// the frame loop so the new value is drawn.
func (m *MotionValue) Jump(value float64) {
	if m == nil {
		return
	}
	m.mutex.Lock()
	m.inner.Jump(value)
	wake := m.wake
	m.mutex.Unlock()
	if wake != nil {
		wake()
	}
}

// Current reports the value for the frame being drawn. Calling it inside Render
// registers the value with the loop, so the loop steps it and keeps drawing while
// it is moving. The read is also recorded for frame skipping, so a settled value
// that changed through Jump draws a frame while an unchanged one can be skipped.
func (m *MotionValue) Current() float64 {
	if m == nil {
		return 0
	}
	session := frameSession
	if session != nil && session.motions != nil {
		session.motions.register(m)
	}
	current := m.value()
	if session != nil {
		session.recordMotion(m, current)
		if session.deps != nil {
			session.deps.add(dependency{motion: m, current: current})
		}
	}
	return current
}

// value reports the current value under the value lock.
func (m *MotionValue) value() float64 {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	return m.inner.Current()
}

// Active reports whether the value is still moving toward its target.
func (m *MotionValue) Active() bool {
	if m == nil {
		return false
	}
	m.mutex.Lock()
	defer m.mutex.Unlock()
	return m.inner.Active()
}

// start changes the target without waking the loop. Render calls it through
// UseMotion because the frame being built is already about to draw.
func (m *MotionValue) start(target float64, transition Transition) {
	m.mutex.Lock()
	m.inner.Start(target, transition)
	m.mutex.Unlock()
}

// step advances the animation by dt and reports whether it is still active.
func (m *MotionValue) step(dt time.Duration) bool {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	return m.inner.Step(dt)
}

// bindWake installs the loop wake function once.
func (m *MotionValue) bindWake(wake func()) {
	m.mutex.Lock()
	if m.wake == nil {
		m.wake = wake
	}
	m.mutex.Unlock()
}

// UseMotion animates the field toward target through transition and returns the
// current value for this frame:
//
//	offset := int(ranch.UseMotion(&app.Offset, target,
//		ranch.Transition{Type: ranch.TransitionSpring, VisualDuration: 300 * time.Millisecond}))
//
// The field identifies the animation across frames and holds the initial value when
// it is first seen. The loop steps the animation between frames and keeps drawing
// until it settles.
func UseMotion(field *float64, target float64, transition Transition) float64 {
	if field == nil {
		return target
	}
	if frameSession == nil || frameSession.motions == nil {
		return *field
	}
	set := frameSession.motions
	value := set.fields[field]
	if value == nil {
		value = NewMotionValue(*field)
		set.fields[field] = value
	}
	set.register(value)
	value.start(target, transition)
	current := value.Current()
	*field = current
	return current
}

// motionSet is the set of motion values the loop steps and checks for activity.
// order keeps registration order so stepping is deterministic even though the
// map answers membership in constant time.
type motionSet struct {
	wake   func()
	values map[*MotionValue]struct{}
	fields map[*float64]*MotionValue
	order  []*MotionValue
	// epoch counts built frames. A value records the epoch it was last read in,
	// and endFrame drops values the finished frame did not read so components
	// that closed stop costing memory and frame time. Root frames increment it;
	// retained scope frames leave it unchanged so cached values stay alive.
	epoch uint64
}

func newMotionSet(wake func()) *motionSet {
	return &motionSet{
		wake:   wake,
		values: make(map[*MotionValue]struct{}),
		fields: make(map[*float64]*MotionValue),
	}
}

// register adds m to the set, marks it as read in the current frame, and binds
// the loop wake function. The map rules out duplicates while order fixes the
// sequence step and active walk.
func (s *motionSet) register(m *MotionValue) {
	m.stamp = s.epoch
	if _, ok := s.values[m]; !ok {
		s.values[m] = struct{}{}
		s.order = append(s.order, m)
	}
	m.bindWake(s.wake)
}

// beginFrame starts a new frame epoch before the root and route trees read
// their motion values.
func (s *motionSet) beginFrame() {
	s.epoch++
}

// endFrame drops every motion value and field the finished frame did not read.
// Values still read by a live component were stamped in beginFrame's epoch and
// stay in registration order.
func (s *motionSet) endFrame() {
	if len(s.values) == 0 && len(s.fields) == 0 {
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
	for field, value := range s.fields {
		if value.stamp != s.epoch {
			delete(s.fields, field)
		}
	}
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
		if value.Active() {
			return true
		}
	}
	return false
}
