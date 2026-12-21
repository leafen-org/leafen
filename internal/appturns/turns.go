// Package appturns counts the calls under way that no one waits for at a
// screen — what outside services sent an app, what came due, what changed in
// its data —, each app's on its own, the page plugins' and the app
// platform's alike. An app has only so many of them under way at once, and
// the rest wait behind those, never behind another app's: one whose calls
// are slow, or many, or whose places are all taken, holds back itself alone.
package appturns

import "sync"

// Turns are one kind of call's, by app.
type Turns struct {
	most int

	mu    sync.Mutex
	under map[string]int
	all   sync.WaitGroup
}

// New makes turns that let each app have most calls under way at once.
func New(most int) *Turns { return &Turns{most: most, under: map[string]int{}} }

// Free is how many more calls of an app may begin now.
func (turns *Turns) Free(app string) int {
	turns.mu.Lock()
	defer turns.mu.Unlock()
	return turns.most - turns.under[app]
}

// Begin has one more call of an app under way, until end; false when as many
// are as may be.
func (turns *Turns) Begin(app string) (end func(), begun bool) {
	turns.mu.Lock()
	defer turns.mu.Unlock()
	if turns.under[app] >= turns.most {
		return nil, false
	}
	turns.under[app]++
	turns.all.Add(1)
	return sync.OnceFunc(func() {
		turns.mu.Lock()
		defer turns.mu.Unlock()
		if turns.under[app]--; turns.under[app] == 0 {
			delete(turns.under, app)
		}
		turns.all.Done()
	}), true
}

// Wait waits for every call under way to end; none begins meanwhile.
func (turns *Turns) Wait() { turns.all.Wait() }
