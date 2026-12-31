package sendroom

import "time"

// widensWithin is how quickly a reader takes as much as their connection may
// have waiting for it to be widened: then it is what holds them up, with a
// long line between, and a reader who stops leaves no more than they took just
// before.
const widensWithin = 2 * time.Second

// widen has a connection hold twice as much of its own once its reader took as
// much as that quickly; one.writing is held.
func (one *conn) widen(now time.Time) {
	taken := one.taken.Load()
	if one.share >= shareMost || taken-one.span < int64(one.share) {
		return
	}
	if now.Sub(one.spanned) <= widensWithin && one.room.roomy(now) {
		one.share *= 2
		one.hold(one.share)
	}
	one.span, one.spanned = taken, now
}

// roomy is whether half of the room is free. What a connection holds is
// counted as it writes, so one that writes no more may have had all of it
// taken since: where half seems held, all is counted anew, once a second.
func (room *room) roomy(now time.Time) bool {
	if room.held.Load() < room.most.Load()/2 {
		return true
	}
	room.ask(now, false)
	room.mu.Lock()
	defer room.mu.Unlock()
	if now.Sub(room.recounted) >= time.Second {
		room.recounted = now
		for one := range room.conns {
			one.look(now)
		}
	}
	return room.held.Load() < room.most.Load()/2
}
