//go:build (darwin && !ios) || windows

package main

import (
	"sync"
	"time"
)

// The strip's messages in the order the strip sent them. Wails takes each
// message a page posts on a goroutine of its own, so two posted at once can
// reach the app the other way round: a press on a tab says "unhover" and
// then "select" (tab_strip.js), and taken the other way the card went to the
// tab just shown while the page that drew it kept it; a pointer moving from
// one tab to the next says "unhover" and "hover", from one button to the
// next "untip" and "tip". Each message carries its place in its strip
// page's order (send), and a window's are handed on in that order.

// stripOrderWait is how long a window's messages wait behind one missing:
// none goes missing on the way, and two posted at once come within a few
// milliseconds of each other, but past that the window goes on without it
// rather than stop hearing its strip.
const stripOrderWait = 250 * time.Millisecond

type stripQueue struct {
	// page is the strip page's own name, new each time the page loads, whose
	// messages count from 1.
	page string
	next int
	held map[int]func()
}

var stripOrder = struct {
	sync.Mutex
	windows map[uint]*stripQueue
}{windows: map[uint]*stripQueue{}}

// inStripOrder runs take for a window's strip message (its page and place,
// n) once every message the page sent before it has been taken.
func inStripOrder(window uint, page string, n int, take func()) {
	stripOrder.Lock()
	defer stripOrder.Unlock()
	queue := stripOrder.windows[window]
	if n <= 0 || page == "" {
		take()
		return
	}
	if queue == nil || queue.page != page {
		queue = &stripQueue{page: page, next: 1, held: map[int]func(){}}
		stripOrder.windows[window] = queue
	}
	if n < queue.next {
		take()
		return
	}
	queue.held[n] = take
	queue.drain()
	if len(queue.held) > 0 {
		// One before is still on its way.
		missing := queue.next
		time.AfterFunc(stripOrderWait, func() {
			stripOrder.Lock()
			defer stripOrder.Unlock()
			if queue.next != missing || len(queue.held) == 0 {
				return
			}
			// Given up: on from the oldest held.
			oldest := 0
			for at := range queue.held {
				if oldest == 0 || at < oldest {
					oldest = at
				}
			}
			queue.next = oldest
			queue.drain()
		})
	}
}

// drain runs the messages held that come next in order.
func (queue *stripQueue) drain() {
	for {
		next, ok := queue.held[queue.next]
		if !ok {
			return
		}
		delete(queue.held, queue.next)
		queue.next++
		next()
	}
}

// forgetStripOrder drops a closed window's place.
func forgetStripOrder(window uint) {
	stripOrder.Lock()
	delete(stripOrder.windows, window)
	stripOrder.Unlock()
}
