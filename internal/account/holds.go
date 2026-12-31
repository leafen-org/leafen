package account

import "sync"

// Holds counts what callers hold open for as long as they like — a page's
// socket, a file on its way to a reader that takes none of it —, each
// caller's and all of them together, so neither one nor many take all the
// server has of it. The zero value counts from none.
type Holds struct {
	mu  sync.Mutex
	all int
	by  map[string]int
}

// Take counts one more a caller holds, until release is called; false where
// they hold each already, or all callers most. The callers of one place
// (Caller) hold no more together than its number of times each, and there
// alone are those counted who can't be told from one another.
func (holds *Holds) Take(caller Caller, each, most int) (release func(), taken bool) {
	counted := caller.Counts()
	holds.mu.Lock()
	defer holds.mu.Unlock()
	if holds.all >= most {
		return nil, false
	}
	for who, times := range counted {
		if holds.by[who] >= each*times {
			return nil, false
		}
	}
	if holds.by == nil {
		holds.by = map[string]int{}
	}
	holds.all++
	for who := range counted {
		holds.by[who]++
	}
	return sync.OnceFunc(func() {
		holds.mu.Lock()
		defer holds.mu.Unlock()
		holds.all--
		for who := range counted {
			if holds.by[who]--; holds.by[who] <= 0 {
				delete(holds.by, who)
			}
		}
	}), true
}
