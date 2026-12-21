package messenger

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Each server has one sender, which sends it what waits for it in order. A
// server that can't be reached, or says it can't take anything now, is
// tried again for as long as it takes; one that refuses something for what
// it is refuses it every time, so that alone is let go — and said in the
// server's log — and the rest goes on.

// anotherTime are the answers of a server that could take the same thing another
// time, whatever it is.
var anotherTime = map[string]bool{"invalid_signature": true, "ratelimited": true, "service_unavailable": true, "": true,
	// Either server's address read on the way, until it is an https one.
	plainHere: true, plainThere: true}

// mostTries is how often a server may fail inside itself over one thing
// (internal_error) before it is let go: a disk full for a while passes.
const mostTries = 20

// run starts the senders of what was waiting as the server started, and the
// copies whose history was still coming.
func (f *federation) run() {
	for {
		if data := f.web.service.Data(); data != nil {
			ctx := f.web.loops.ctx()
			targets, err := data.OutgoingTargets(ctx, serverTarget)
			filling, also := data.Filling(ctx)
			if err == nil && also == nil {
				for _, target := range targets {
					f.send(strings.TrimPrefix(target, serverTarget))
				}
				for _, conversation := range filling {
					f.fill(conversation)
				}
				return
			}
		}
		if !f.rests(time.Second) {
			return
		}
	}
}

// rests waits before another try; false once there is to be none, as the
// messenger's file closes.
func (f *federation) rests(wait time.Duration) bool {
	select {
	case <-f.web.loops.over():
		return false
	case <-time.After(wait):
		return true
	}
}

// send has a server's sender run, one a server.
func (f *federation) send(server string) {
	f.mu.Lock()
	running := f.senders[server]
	f.senders[server] = true
	f.mu.Unlock()
	if !running {
		f.web.loops.run("shared channel sender", func() { f.sender(server) })
	}
}

// done says a server's sender ends, unless something came for it since: it
// is true when it may.
func (f *federation) done(ctx context.Context, data *store.Store, server string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if waits, err := data.OutgoingTo(ctx, serverTarget+server, 1); err != nil || len(waits) > 0 {
		return false
	}
	delete(f.senders, server)
	return true
}

// idleFor is how long a sender waits for more before it ends.
const idleFor = 10 * time.Minute

// sender sends a server what waits for it, in order, until nothing has for
// a while.
func (f *federation) sender(server string) {
	heard := f.web.outbox.heard(serverTarget + server)
	wait, idle := time.Second, f.web.now()
	for {
		data := f.web.service.Data()
		sent, err := 0, errNotOpen
		if data != nil {
			sent, err = f.sendWaiting(f.web.loops.ctx(), data, server)
		}
		if err != nil {
			if !f.rests(wait) {
				return
			}
			wait = min(wait*2, 5*time.Minute)
			if refusal := (*slackapi.Error)(nil); asRefusal(err, &refusal) && (refusal.Code == plainHere || refusal.Code == plainThere) {
				wait = min(wait, plainRetry)
			}
			continue
		}
		wait = time.Second
		if sent > 0 {
			idle = f.web.now()
			continue
		}
		select {
		case <-f.web.loops.over():
			return
		case <-heard:
		case <-time.After(10 * time.Second):
			if f.web.now().Sub(idle) > idleFor && f.done(context.Background(), data, server) {
				return
			}
		}
	}
}

// sendWaiting sends a server the first of what waits for it, and says how
// much it is through with; an error is for trying again.
func (f *federation) sendWaiting(ctx context.Context, data *store.Store, server string) (int, error) {
	kept, err := data.OutgoingTo(ctx, serverTarget+server, 50)
	if err != nil || len(kept) == 0 {
		return 0, err
	}
	known, err := data.RemoteServerByID(ctx, server)
	if err != nil {
		return 0, err
	}
	// A server an administrator blocked is sent nothing, now or later.
	if known.Trust == "blocked" {
		return len(kept), data.Write(ctx, func(writer *store.Writer) error {
			return writer.SentOutgoingUpTo(serverTarget+server, kept[len(kept)-1].Seq)
		})
	}
	theirs, err := data.TheirIDs(ctx, server)
	if err != nil {
		return 0, err
	}
	own, err := data.OwnIDs(ctx, server)
	if err != nil {
		return 0, err
	}
	for at, one := range kept {
		op, job := asTheirs(one.Job, theirs, own)
		var err error
		if one.Unread != nil {
			// An invitation the server's key no longer opens holds back
			// nothing that comes after it: it waits here still, to be sent
			// by its link.
			guard.Failed("shared channel invitation", one.Unread)
			err = slackapi.Refuse(unreadable)
		} else {
			_, err = f.web.federate(ctx, data, known.Address, op, job)
		}
		refusal := (*slackapi.Error)(nil)
		switch {
		case err == nil:
		case !asRefusal(err, &refusal) || anotherTime[refusal.Code]:
			return at, err
		case refusal.Code == "internal_error" && one.Tries+1 < mostTries:
			_ = data.Write(ctx, func(writer *store.Writer) error { return writer.FailedOutgoing(one.Seq, refusal.Code) })
			return at, err
		default:
			guard.Failed("shared channel "+op+" refused by "+server, err)
		}
		if err := data.Write(ctx, func(writer *store.Writer) error { return writer.SentOutgoing(one.Seq) }); err != nil {
			return at, err
		}
	}
	return len(kept), nil
}

// asTheirs is something that waits for a server as it is sent: that
// server's people go by the IDs they have there, as do those of others it
// gave IDs to, and which are its own is told (hostSays.yours).
func asTheirs(kept string, theirs, own map[string]string) (string, map[string]any) {
	job := map[string]any{}
	_ = json.Unmarshal([]byte(kept), &job)
	if job["event"] != nil {
		job["yours"] = renamed(job["event"], own)
		job["event"] = theirIDs(job["event"], theirs)
	}
	if names, ok := job["names"].(map[string]any); ok {
		moved := map[string]any{}
		for id, name := range names {
			moved[cmpOr(theirs[id], id)] = name
		}
		job["names"] = moved
	}
	op, _ := job["op"].(string)
	delete(job, "op")
	return cmpOr(op, "channel.event"), job
}
