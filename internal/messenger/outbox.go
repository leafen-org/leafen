package messenger

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/store"
)

// outbox writes down what is to go out as it comes — the apps' events, the
// Slack bridges' changes — never letting any go: each is written before the
// change's call answers, right after the change itself, so a server stopped
// or updated then still sends it; only a write that fails keeps it in memory,
// tried again the next moment. Those who send it read it back from the file
// (store/outbound.go), so a server started anew sends what was waiting.
type outbox struct {
	web *web
	mu  sync.Mutex
	// writing keeps what is written in the order it came.
	writing sync.Mutex
	waiting []store.Outgoing
	wake    chan struct{}
	// told are the senders waiting on a target, woken as something for it
	// is written down.
	told map[string]chan struct{}
}

func newOutbox(w *web) *outbox {
	return &outbox{web: w, wake: make(chan struct{}, 1), told: map[string]chan struct{}{}}
}

// put writes down something to go to a target before it returns. It is
// called after the change's write is done (the live line's Heard), never
// within one.
func (box *outbox) put(target string, job any) {
	raw, err := json.Marshal(job)
	if err != nil {
		return
	}
	box.mu.Lock()
	box.waiting = append(box.waiting, store.Outgoing{Target: target, Job: string(raw)})
	box.mu.Unlock()
	box.keep(context.Background())
}

// putSealed is put for what carries a secret, which waits sealed.
func (box *outbox) putSealed(data *store.Store, target string, job any) {
	raw, err := json.Marshal(job)
	if err != nil {
		return
	}
	sealed, err := data.Seal(string(raw))
	if err != nil {
		guard.Failed("outbox", err)
		return
	}
	box.mu.Lock()
	box.waiting = append(box.waiting, store.Outgoing{Target: target, Sealed: sealed})
	box.mu.Unlock()
	box.keep(context.Background())
}

// left is how many wait in memory, not yet written down.
func (box *outbox) left() int {
	box.mu.Lock()
	defer box.mu.Unlock()
	return len(box.waiting)
}

// heard is the signal a target's sender waits on.
func (box *outbox) heard(target string) chan struct{} {
	box.mu.Lock()
	defer box.mu.Unlock()
	if box.told[target] == nil {
		box.told[target] = make(chan struct{}, 1)
	}
	return box.told[target]
}

// run writes down what waits, for as long as the messenger's file is open.
func (box *outbox) run() {
	for {
		select {
		case <-box.wake:
			box.keep(box.web.loops.ctx())
		case <-box.web.loops.over():
			return
		}
	}
}

// keep writes down what waits, and wakes its senders; what couldn't be
// written waits for the next moment.
func (box *outbox) keep(ctx context.Context) {
	box.writing.Lock()
	defer box.writing.Unlock()
	box.mu.Lock()
	list := box.waiting
	box.waiting = nil
	box.mu.Unlock()
	if len(list) == 0 {
		return
	}
	data := box.web.service.Data()
	if data == nil || data.Write(ctx, func(writer *store.Writer) error { return writer.AddOutgoing(list, box.web.now()) }) != nil {
		box.mu.Lock()
		box.waiting = append(list, box.waiting...)
		box.mu.Unlock()
		guard.After(time.Second, "outbox tried again", func() {
			select {
			case box.wake <- struct{}{}:
			default:
			}
		})
		return
	}
	targets := map[string]bool{}
	for _, one := range list {
		targets[one.Target] = true
	}
	for target := range targets {
		select {
		case box.heard(target) <- struct{}{}:
		default:
		}
	}
}
