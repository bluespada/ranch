package engine

import (
	"sync/atomic"

	pkginput "github.com/bluespada/ranch/pkg/input"
)

// eventNode is one queued input event. Nodes are recycled through the queue's
// free list so a steady stream of events does not allocate.
type eventNode struct {
	event pkginput.Event
	next  *eventNode
}

// eventQueue holds input events between the reader goroutine and the frame
// loop. Keys and pointer clicks never drop; consecutive mouse motion events
// coalesce to the newest position.
//
// The queue is single-producer, single-consumer: the reader goroutine pushes
// and the loop drains. The pending stack and the free list are atomic pointers,
// so no mutex is used.
type eventQueue struct {
	pending atomic.Pointer[eventNode]
	free    atomic.Pointer[eventNode]
	// out is the drain result reused by the loop goroutine.
	out  []pkginput.Event
	wake chan struct{}
}

func newEventQueue() *eventQueue {
	return &eventQueue{wake: make(chan struct{}, 1)}
}

// takeNode pops one node from the free list, or allocates one when the list is
// empty.
func (q *eventQueue) takeNode() *eventNode {
	for {
		head := q.free.Load()
		if head == nil {
			return &eventNode{}
		}
		if q.free.CompareAndSwap(head, head.next) {
			head.next = nil
			return head
		}
	}
}

// recycle returns a list of drained nodes to the free list.
func (q *eventQueue) recycle(head *eventNode) {
	if head == nil {
		return
	}
	for {
		tail := head
		for tail.next != nil {
			tail = tail.next
		}
		old := q.free.Load()
		tail.next = old
		if q.free.CompareAndSwap(old, head) {
			return
		}
		tail.next = nil
	}
}

func (q *eventQueue) push(event pkginput.Event) {
	node := q.takeNode()
	node.event = event
	for {
		head := q.pending.Load()
		node.next = head
		if q.pending.CompareAndSwap(head, node) {
			break
		}
	}
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

// drain takes every pending event in FIFO order and coalesces consecutive
// mouse motion events. The returned slice is owned by the loop and overwritten
// by the next drain.
func (q *eventQueue) drain() []pkginput.Event {
	head := q.pending.Swap(nil)
	if head == nil {
		return nil
	}
	var reversed *eventNode
	for node := head; node != nil; {
		next := node.next
		node.next = reversed
		reversed = node
		node = next
	}
	out := q.out[:0]
	for node := reversed; node != nil; node = node.next {
		event := node.event
		if len(out) > 0 && isMouseMotion(event) && isMouseMotion(out[len(out)-1]) {
			out[len(out)-1] = event
			continue
		}
		out = append(out, event)
	}
	q.out = out
	// The reversed list is now in FIFO order; return its nodes to the free list.
	q.recycle(reversed)
	return out
}

func isMouseMotion(event pkginput.Event) bool {
	mouse, ok := event.(pkginput.Mouse)
	return ok && mouse.Kind == pkginput.MouseMotion
}
