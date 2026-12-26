package element

import (
	"math"
	"time"

	"github.com/bluespada/ranch/internal/motion"
	"github.com/bluespada/ranch/pkg/style"
)

// animationSink records one Animate painter context so the engine can replay
// only the animated element on later frames without measuring or painting the
// rest of the tree. Buffers implement it; other frames simply skip the record.
type animationSink interface {
	AddAnimation(element Element, rect, clip Rect, env Env, overlay style.Style, hasOverlay bool)
}

// AnimationClock carries the frame clock into elements that animate. The engine
// owns one per runtime, advances it by the frame delta, and keeps drawing while
// an element marked itself active during the frame.
type AnimationClock struct {
	elapsed time.Duration
	active  bool
}

// NewAnimationClock returns a clock at zero.
func NewAnimationClock() *AnimationClock {
	return &AnimationClock{}
}

// Advance moves the clock forward by dt.
func (c *AnimationClock) Advance(dt time.Duration) {
	if c == nil || dt <= 0 {
		return
	}
	c.elapsed += dt
}

// Reset starts a new frame, clearing the active mark the previous frame set.
func (c *AnimationClock) Reset() {
	if c == nil {
		return
	}
	c.active = false
}

// Elapsed reports the time since the runtime started drawing frames.
func (c *AnimationClock) Elapsed() time.Duration {
	if c == nil {
		return 0
	}
	return c.elapsed
}

// MarkActive records that this frame shows an animation that needs more frames.
func (c *AnimationClock) MarkActive() {
	if c == nil {
		return
	}
	c.active = true
}

// Active reports whether the last completed frame marked itself as animating.
func (c *AnimationClock) Active() bool {
	if c == nil {
		return false
	}
	return c.active
}

// WithAnimationClock returns env with clock attached.
func WithAnimationClock(env Env, clock *AnimationClock) Env {
	env.clock = clock
	return env
}

// Animate cycles through Child elements on the frame clock, one frame at a
// time. It is the element form of an animation: a spinner or a loading glyph
// lists its frames and lets the engine keep drawing while it is on screen.
//
// The cycle repeats for as long as the element is painted, so the application
// starts no timer. DurationMs is the time for one pass through all children.
// Transition selects how the pass is timed: TransitionTween uses Ease,
// TransitionSpring uses linear timing, and TransitionInstant shows the first
// frame without animating.
type Animate struct {
	// Children are the frames shown in order. One frame is painted per moment.
	Children []Element
	// DurationMs is the time one pass through Children takes. Zero or negative
	// shows the first frame without animating.
	DurationMs int
	// Transition selects the timing. Zero is TransitionTween.
	Transition motion.TransitionType
	// Ease is the tween curve across the pass. Zero is linear.
	Ease motion.Ease
}

// Measure reports the largest size among the frames, so the layout does not
// change as the animation advances.
func (a Animate) Measure(c Constraints) Size {
	var size Size
	for _, child := range a.Children {
		if child == nil {
			continue
		}
		frame := child.Measure(c)
		size.Width = max(size.Width, frame.Width)
		size.Height = max(size.Height, frame.Height)
	}
	return size
}

// Paint draws the current frame at the full rect of the element. It marks the
// frame clock active so the engine keeps drawing until the element is gone.
func (a Animate) Paint(p *Painter) {
	if len(a.Children) == 0 {
		return
	}
	if sink, ok := p.Advanced().Frame().(animationSink); ok {
		recording := true
		if gate, ok := sink.(interface{ RecordingAnimations() bool }); ok {
			recording = gate.RecordingAnimations()
		}
		if recording {
			overlay, hasOverlay := p.animationOverlay()
			element := p.self
			if element == nil {
				element = a
			}
			sink.AddAnimation(element, p.Rect(), p.ClipRect(), p.Env(), overlay, hasOverlay)
		}
	}
	clock := p.Env().clock
	index := 0
	if len(a.Children) > 1 && a.DurationMs > 0 && a.Transition != motion.Instant {
		if clock != nil {
			clock.MarkActive()
			progress := animationProgress(clock.Elapsed(), time.Duration(a.DurationMs)*time.Millisecond, a.Ease)
			index = int(progress * float64(len(a.Children)))
			index = min(max(index, 0), len(a.Children)-1)
		}
	}
	child := a.Children[index]
	if child == nil {
		return
	}
	p.Child(child, Rect{Width: p.Size().Width, Height: p.Size().Height})
}

// animationProgress maps elapsed time onto one loop of duration, eased.
func animationProgress(elapsed, duration time.Duration, ease motion.Ease) float64 {
	if duration <= 0 {
		return 0
	}
	progress := float64(elapsed%duration) / float64(duration)
	return applyEase(ease, progress)
}

// applyEase maps progress through one of the tween curves.
func applyEase(ease motion.Ease, p float64) float64 {
	p = math.Max(0, math.Min(p, 1))
	switch ease {
	case motion.EaseIn:
		return p * p * p
	case motion.EaseOut:
		inv := 1 - p
		return 1 - inv*inv*inv
	case motion.EaseInOut:
		if p < 0.5 {
			return 4 * p * p * p
		}
		inv := -2*p + 2
		return 1 - inv*inv*inv/2
	default:
		return p
	}
}
