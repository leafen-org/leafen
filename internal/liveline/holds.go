package liveline

import (
	"slices"
	"sync"
	"time"
)

// Over HTTP/1.1 a browser opens six connections to a server at the most, for
// all its tabs together, and a request held is one of them: six tabs each
// with one held would leave none for anything else, and the server would stop
// answering that browser. So no more than holdsMost of a browser's requests
// are held at a time. A tab in view hears before one out of sight, and of
// several in view they take turns; one not held hears again a little later.
const (
	holdsMost       = 3
	againSeen       = time.Second
	againOutOfSight = 10 * time.Second
)

type holds struct {
	mu sync.Mutex
	of map[string][]*hold
}

// take has a request held, ending another of its browser's where there are
// as many as may be, or itself where it is out of sight and they are not.
func (all *holds) take(held *hold) {
	if held.browser == "" {
		return
	}
	all.mu.Lock()
	defer all.mu.Unlock()
	now := all.of[held.browser]
	if len(now) >= holdsMost {
		gives, again := slices.IndexFunc(now, func(other *hold) bool { return !other.seen.Load() }), againOutOfSight
		if gives < 0 {
			if !held.seen.Load() {
				held.end(againOutOfSight)
				return
			}
			gives, again = 0, againSeen
		}
		now[gives].end(again)
		now = slices.Delete(now, gives, gives+1)
	}
	all.of[held.browser] = append(now, held)
}

func (all *holds) leave(held *hold) {
	all.mu.Lock()
	defer all.mu.Unlock()
	now := all.of[held.browser]
	at := slices.Index(now, held)
	if at < 0 {
		return
	}
	if now = slices.Delete(now, at, at+1); len(now) == 0 {
		delete(all.of, held.browser)
		return
	}
	all.of[held.browser] = now
}
