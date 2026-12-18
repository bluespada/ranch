package engine

import (
	"sync"

	pkginput "github.com/bluespada/ranch/pkg/input"
)

// eventQueue holds input events between the reader goroutine and the frame
// loop. Keys and pointer clicks never drop; consecutive mouse motion events
// coalesce to the newest position.
type eventQueue struct {
	mu      sync.Mutex
	pending []pkginput.Event
	wake    chan struct{}
}

func newEventQueue() *eventQueue {
	return &eventQueue{wake: make(chan struct{}, 1)}
}

func (q *eventQueue) push(event pkginput.Event) {
	q.mu.Lock()
	if len(q.pending) > 0 && isMouseMotion(event) && isMouseMotion(q.pending[len(q.pending)-1]) {
		q.pending[len(q.pending)-1] = event
	} else {
		q.pending = append(q.pending, event)
	}
	q.mu.Unlock()
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

func (q *eventQueue) drain() []pkginput.Event {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.pending) == 0 {
		return nil
	}
	out := q.pending
	q.pending = nil
	return out
}

func isMouseMotion(event pkginput.Event) bool {
	mouse, ok := event.(pkginput.Mouse)
	return ok && mouse.Kind == pkginput.MouseMotion
}
