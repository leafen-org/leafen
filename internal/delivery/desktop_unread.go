package delivery

import (
	"cmp"
	"context"
)

// The desktop apps keep on their icon how much waits unread for the person.
// The documents count their own inbox; every other service says how many of
// its notices wait unread as its own screens badge them — the messenger its
// Activity tab, the installed apps their cards, the drive the requests of its
// Activity place still to be answered — by its own rules of what is
// read, muted or turned off (PushQueue.Unread), and they are added up here,
// at one place for them all, so the icon says what each service's own
// screens say. What counts so needs no device of the person's: a message
// that came while their computer slept is counted as it wakes.

// DesktopUnread is how many of a person's notices wait unread in the
// services the desktop apps are told of.
func (server *Server) DesktopUnread(ctx context.Context, userID string) (int, error) {
	each, err := server.UnreadByService(ctx, userID)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, unread := range each {
		count += unread
	}
	return count, nil
}

// UnreadByService is the same by the service each waits in, by its name
// (PushQueue.Service, or, for one that sends to no phone app of its own, the
// data's that keeps it): the count its place on the start screen shows.
func (server *Server) UnreadByService(ctx context.Context, userID string) (map[string]int, error) {
	server.mu.Lock()
	outboxes := append([]*PushOutbox(nil), server.pushes...)
	server.mu.Unlock()
	each := map[string]int{}
	for _, outbox := range outboxes {
		if outbox.queue.ShownOn != nil || outbox.queue.Unread == nil {
			continue
		}
		unread, err := outbox.queue.Unread(ctx, userID)
		if err != nil {
			return nil, err
		}
		each[cmp.Or(outbox.queue.Service, outbox.queue.Data)] += unread
	}
	return each, nil
}
