package liveline

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// tabWaitingBytes is how much may wait for a tab before its lines stop
	// being read, as a connection whose screen reads slowly.
	tabWaitingBytes = 2 << 20
	// answerBytes is how much an answer says, but for one message longer.
	answerBytes = 1 << 20
	// answerPause is how long after an answer the next one goes at the
	// soonest, so what comes in quick succession goes together.
	answerPause = 40 * time.Millisecond
	// stoppedHold is how long a request stays held once the server stops,
	// for its lines' ends to come.
	stoppedHold = 300 * time.Millisecond
	// silentTab is how long a tab that hears nothing keeps its lines: over
	// the round trips of a far server, and the while of a page out of sight,
	// whose timers wake once a minute, where it was told to wait (told).
	silentTab     = 20 * time.Second
	silentToldTab = 75 * time.Second
	// leftTab is how long one whose held request was cut keeps them, and
	// goneTab one that said its page is going.
	leftTab = 10 * time.Second
	goneTab = 1500 * time.Millisecond
	// slowestAnswer is how many bytes a second a tab reads an answer at, at
	// least, which it hears nothing more during.
	slowestAnswer = 32 << 10
)

// tab is one document's connections: what its requests say goes to its lines
// in order, and what they say waits for its next request that hears.
type tab struct {
	door    *Door
	key     string
	browser string

	// taking has its requests' frames taken one request at a time.
	taking sync.Mutex

	mu    sync.Mutex
	room  sync.Cond
	lines map[int]*line
	ended bool
	took  int64
	// waiting are the frames not yet heard, the first numbered first.
	waiting  []spoken
	first    int64
	bytes    int
	came     chan struct{}
	holding  *hold
	answered time.Time
	// going is whether the page last said it is going; idle ends the tab at
	// until, unless it was heard from meanwhile.
	going bool
	until time.Time
	idle  *time.Timer
}

// hold is a request held until something comes for its tab.
type hold struct {
	browser string
	seen    atomic.Bool
	over    chan struct{}
	once    sync.Once
	// again is how long the tab waits before it hears again, set before over.
	again time.Duration
}

func (held *hold) end(again time.Duration) {
	held.once.Do(func() {
		held.again = again
		close(held.over)
	})
}

func newTab(door *Door, key, browser string) *tab {
	whole := &tab{door: door, key: key, browser: browser, lines: map[int]*line{}, first: 1, came: make(chan struct{})}
	whole.room.L = &whole.mu
	whole.until = time.Now().Add(silentTab)
	whole.idle = time.AfterFunc(silentTab, whole.endIfSilent)
	return whole
}

// tell puts a frame with what waits for the tab, once there is room for it.
func (whole *tab) tell(word spoken) {
	whole.mu.Lock()
	defer whole.mu.Unlock()
	for whole.bytes > tabWaitingBytes && !whole.ended {
		whole.room.Wait()
	}
	if whole.ended {
		return
	}
	whole.waiting = append(whole.waiting, word)
	whole.bytes += word.bytes()
	close(whole.came)
	whole.came = make(chan struct{})
}

// heard lets go of what the tab heard, up to a number.
func (whole *tab) heard(number int64) {
	for len(whole.waiting) > 0 && whole.first <= number {
		whole.bytes -= whole.waiting[0].bytes()
		whole.waiting[0] = spoken{}
		whole.waiting = whole.waiting[1:]
		whole.first++
	}
	whole.room.Broadcast()
}

// take takes a request's frames in order, each once: one the tab says again
// was taken already, and one after a number not come yet is not taken.
func (whole *tab) take(came arrival, first int64, words []spoken) {
	whole.taking.Lock()
	defer whole.taking.Unlock()
	for at, word := range words {
		number := first + int64(at)
		whole.mu.Lock()
		if whole.ended || number > whole.took+1 {
			whole.mu.Unlock()
			return
		}
		if number <= whole.took {
			whole.mu.Unlock()
			continue
		}
		whole.took = number
		one, open := whole.lines[word.Line]
		full := len(whole.lines) >= linesMost
		if word.Is == isOpen && !open && !full {
			whole.lines[word.Line] = whole.openLine(came, word.frame)
		}
		whole.mu.Unlock()
		switch {
		case word.Is == isOpen && !open && full:
			whole.refuse(word.Line, http.StatusTooManyRequests)
		case word.Is != isOpen && open:
			one.say(word)
		}
	}
}

func (whole *tab) forget(one *line) {
	whole.mu.Lock()
	defer whole.mu.Unlock()
	if whole.lines[one.number] == one {
		delete(whole.lines, one.number)
	}
}

// hears answers a request that hears: with what waits, or once something
// comes, or with nothing once it was held long enough, a newer request of
// the tab's hears in its place, or another of its browser's tabs does.
func (whole *tab) hears(ctx context.Context, request said) reply {
	held := &hold{browser: whole.browser, over: make(chan struct{})}
	held.seen.Store(request.Seen)
	whole.mu.Lock()
	if whole.holding != nil {
		whole.holding.end(0)
	}
	whole.holding = held
	whole.mu.Unlock()
	if !request.Wide {
		whole.door.holds.take(held)
	}
	defer whole.door.holds.leave(held)
	enough := time.NewTimer(holdMilliseconds * time.Millisecond)
	defer enough.Stop()
	stopping := (<-chan struct{})(whole.door.stopping)
	left, over := false, false
	for {
		whole.mu.Lock()
		some, came, pause := len(whole.waiting) > 0, whole.came, time.Until(whole.answered.Add(answerPause))
		whole.mu.Unlock()
		if left || over || some && pause <= 0 {
			break
		}
		soon := (<-chan time.Time)(nil)
		if some {
			came, soon = nil, time.After(pause)
		}
		select {
		case <-came:
		case <-soon:
		case <-held.over:
			over = true
		case <-stopping:
			stopping = nil
			enough.Reset(stoppedHold)
		case <-enough.C:
			over = true
		case <-ctx.Done():
			left = true
		}
	}
	whole.mu.Lock()
	defer whole.mu.Unlock()
	if whole.holding != held {
		// A newer request hears what waits.
		return reply{took: whole.took, first: whole.first}
	}
	whole.holding = nil
	if left {
		whole.quiet(leftTab)
		return reply{}
	}
	answer := whole.saying()
	whole.answered = time.Now()
	silence := silentTab + time.Duration(answer.bytes/slowestAnswer)*time.Second
	if len(answer.words) == 0 && held.again > 0 {
		answer.again = held.again
		silence = silentToldTab + held.again
	}
	whole.quiet(silence)
	return answer
}

// saying is an answer with what waits, as much as one says.
func (whole *tab) saying() reply {
	answer := reply{took: whole.took, first: whole.first}
	for _, word := range whole.waiting {
		if len(answer.words) == framesMost || len(answer.words) > 0 && answer.bytes+len(word.message) > answerBytes {
			break
		}
		answer.words = append(answer.words, word)
		answer.bytes += len(word.message)
	}
	return answer
}

// saysIt answers a request that says without hearing: how far it was taken.
func (whole *tab) saysIt(request said) reply {
	whole.mu.Lock()
	defer whole.mu.Unlock()
	whole.going = request.Leaving
	if whole.holding != nil {
		whole.holding.seen.Store(request.Seen)
	} else if !whole.told() {
		whole.quiet(silentTab)
	}
	if whole.going {
		whole.quiet(goneTab)
	}
	return reply{took: whole.took, first: whole.first}
}

// told is whether the tab was told to hear again later, and may keep silent
// for longer than a request that says would give it.
func (whole *tab) told() bool { return time.Until(whole.until) > silentTab }

// quiet has the tab end unless it is heard from within a while.
func (whole *tab) quiet(within time.Duration) {
	if whole.going {
		within = goneTab
	}
	whole.until = time.Now().Add(within)
	if !whole.ended {
		whole.idle.Reset(within)
	}
}

func (whole *tab) endIfSilent() {
	whole.mu.Lock()
	silent := (whole.holding == nil || whole.going) && time.Until(whole.until) <= 0
	whole.mu.Unlock()
	if silent {
		whole.end()
	}
}

// cut closes the tab's lines as a connection lost, which it hears of while
// the server still answers.
func (whole *tab) cut() {
	whole.mu.Lock()
	defer whole.mu.Unlock()
	for _, one := range whole.lines {
		one.cancel()
	}
}

// end cuts the tab's lines and forgets it, as a document's connections end
// with it.
func (whole *tab) end() {
	whole.mu.Lock()
	if whole.ended {
		whole.mu.Unlock()
		return
	}
	whole.ended = true
	whole.idle.Stop()
	lines := whole.lines
	whole.lines = map[int]*line{}
	if whole.holding != nil {
		whole.holding.end(0)
	}
	whole.room.Broadcast()
	whole.mu.Unlock()
	whole.door.forget(whole)
	for _, one := range lines {
		one.cancel()
	}
}
