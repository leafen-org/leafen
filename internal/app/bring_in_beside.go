package app

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
)

// What bringing something in does that takes long and writes nothing to the
// database: asking another server, its file coming, a part read through. A job
// takes turns of a moment, one job at a time, so all that goes on beside the
// jobs, and the bringing in's own job looks from turn to turn whether it is over
// (bring_in_run.go). None of it outlives the server: what a start doesn't find
// here is begun again, and a file from where it was.

// A file takes a place among those that come at once, and a person has one of
// them at a time: whoever brings many in waits on themself. Only one that comes
// quickly keeps its place (bringInPace): a slow line's goes on beside it, or three
// links to a server that gives a byte a minute kept everyone here from bringing
// anything in. A person has no more than a few under way in all.
const (
	bringInFilesAtOnce = 3
	bringInFilesOfOne  = 3
)

// bringInTask is one of them, under way or over. Of a file, got and size say how
// far it is, came how much of it came in all, what came twice too, and aside gives
// up its place.
type bringInTask struct {
	cancel          context.CancelFunc
	got, size, came atomic.Int64
	aside           func()
	over            chan struct{}
	value           any
	err             error
}

// ended says whether it is over, and what it came to.
func (task *bringInTask) ended() (over bool, value any, err error) {
	select {
	case <-task.over:
		return true, task.value, task.err
	default:
		return false, nil, nil
	}
}

type bringInTasks struct {
	mu     sync.Mutex
	under  map[string]*bringInTask
	files  chan struct{}
	people map[string]*bringInWhose
	stop   context.Context
	end    context.CancelFunc
}

// bringInWhose is what one person's files hold: how many are under way, and their one place.
type bringInWhose struct {
	under, place chan struct{}
	waits        int
}

func newBringInTasks() *bringInTasks {
	stop, end := context.WithCancel(context.Background())
	return &bringInTasks{under: map[string]*bringInTask{}, people: map[string]*bringInWhose{}, files: make(chan struct{}, bringInFilesAtOnce), stop: stop, end: end}
}

// turn waits for a person's turn to have a file come. aside gives up its place, and
// done all it holds.
func (tasks *bringInTasks) turn(ctx context.Context, owner string) (aside, done func(), err error) {
	tasks.mu.Lock()
	person := tasks.people[owner]
	if person == nil {
		person = &bringInWhose{under: make(chan struct{}, bringInFilesOfOne), place: make(chan struct{}, 1)}
		tasks.people[owner] = person
	}
	person.waits++
	tasks.mu.Unlock()
	held := []chan struct{}{}
	leave := func(from int) {
		for _, place := range slices.Backward(held[from:]) {
			<-place
		}
		held = held[:from]
	}
	ends := func() {
		leave(0)
		tasks.mu.Lock()
		defer tasks.mu.Unlock()
		if person.waits--; person.waits == 0 {
			delete(tasks.people, owner)
		}
	}
	for _, place := range []chan struct{}{person.under, person.place, tasks.files} {
		select {
		case place <- struct{}{}:
			held = append(held, place)
		case <-ctx.Done():
			ends()
			return nil, nil, ctx.Err()
		}
	}
	mu := sync.Mutex{}
	return func() { mu.Lock(); defer mu.Unlock(); leave(min(1, len(held))) }, func() { mu.Lock(); defer mu.Unlock(); ends() }, nil
}

// start begins one, or answers with the one of that name. filesOf is whose file it brings, "" for none, which waits its turn.
func (tasks *bringInTasks) start(name, filesOf string, work func(context.Context, *bringInTask) (any, error)) *bringInTask {
	tasks.mu.Lock()
	defer tasks.mu.Unlock()
	if under := tasks.under[name]; under != nil {
		return under
	}
	ctx, cancel := context.WithCancel(tasks.stop)
	task := &bringInTask{cancel: cancel, over: make(chan struct{})}
	tasks.under[name] = task
	go func() {
		defer close(task.over)
		defer cancel()
		defer func() {
			if stopped := recover(); stopped != nil {
				task.err = fmt.Errorf("an import's work beside the jobs: %v", stopped)
			}
		}()
		if filesOf != "" {
			aside, done, err := tasks.turn(ctx, filesOf)
			if err != nil {
				task.err = err
				return
			}
			defer done()
			task.aside = aside
		}
		task.value, task.err = work(ctx, task)
	}()
	return task
}

// of is the one of that name, nil for none.
func (tasks *bringInTasks) of(name string) *bringInTask {
	tasks.mu.Lock()
	defer tasks.mu.Unlock()
	return tasks.under[name]
}

// forget gives one up, and waits until it wrote its last.
func (tasks *bringInTasks) forget(name string) {
	tasks.mu.Lock()
	task := tasks.under[name]
	delete(tasks.under, name)
	tasks.mu.Unlock()
	if task != nil {
		task.cancel()
		<-task.over
	}
}

// close ends them all, as the server stops.
func (tasks *bringInTasks) close() { tasks.end() }
