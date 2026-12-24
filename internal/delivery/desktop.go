package delivery

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
)

// The desktop apps have no push service: a person's Mac or Windows app asks
// the server now and then for what came for them, and shows each as the
// system's notification. The documents list their own notices to it; every
// other service's reach it here, at one place for them all: an outbox whose
// queue has no ShownOn of its own has its pushes read back for the app
// (DesktopPushes), each worded as it reads now — the service asked again, as
// when it falls due, so one read, muted or no longer the person's meanwhile
// doesn't show — and a person whose app asked lately counts as reached by
// its pushes (Subscribed), as one with a browser or a phone is: while their
// computer sleeps too, so its app, waking, reads back what came meanwhile
// (DesktopReach). While the app shows them on a computer, that computer's
// browsers are left those pushes (Desktop.ShowsOn), so one computer shows a
// notice once.

// Desktop is the server's word on the person's desktop apps.
type Desktop interface {
	// AskedAt is when a desktop app of the person, on any computer, last
	// asked for the services' notices; the zero time for none known.
	AskedAt(userID string) time.Time
	// ShowsOn says whether the desktop app on the computer a browser's mark
	// names shows the person's services' notices now.
	ShowsOn(userID, computer string, now time.Time) bool
}

// DesktopPush is one of a person's pushes, as their desktop app shows it.
type DesktopPush struct {
	// ID names it among every service's pushes: the same each time it is
	// read.
	ID   string
	Push Push
	// At is when it was queued, in Unix milliseconds.
	At int64
}

// desktopPushWindow is how many of a person's pushes an outbox reads for
// one ask.
const desktopPushWindow = 100

// DesktopReach is how long after a desktop app last asked for the services'
// notices its person still counts as reached by their pushes. A computer
// asleep asks nothing, and its app, as it wakes, asks for what came since it
// last asked (DesktopPushes): queued meanwhile, those pushes are there to
// read back — what a week keeps of them (PushRetention). A month outlasts
// the sleep of any computer that wakes with its app still running; what is
// queued for an app no longer there settles at once and is forgotten with
// the rest.
const DesktopReach = 30 * 24 * time.Hour

// desktopAsks says whether the person's desktop app takes this outbox's
// pushes now: it asked for them within DesktopReach.
func (outbox *PushOutbox) desktopAsks(userID string, now time.Time) bool {
	desktop := outbox.server.config.Desktop
	if outbox.queue.ShownOn != nil || desktop == nil {
		return false
	}
	asked := desktop.AskedAt(userID)
	return !asked.IsZero() && now.Sub(asked) <= DesktopReach
}

// shownOn says whether the person's computer that a browser's mark names
// shows the item itself now, so that browser is left out.
func (outbox *PushOutbox) shownOn(item Queued, computer string, now time.Time) bool {
	if computer == "" {
		return false
	}
	if outbox.queue.ShownOn != nil {
		return outbox.queue.ShownOn(item, computer, now)
	}
	desktop := outbox.server.config.Desktop
	return desktop != nil && desktop.ShowsOn(item.UserID, computer, now)
}

// DesktopPushes are a person's pushes queued after `after` and up to
// `through` (Unix milliseconds) in the outboxes the desktop apps are told
// of, as each reads now, of those that still go, newest first: the newest
// hundred an outbox holds in that time at most.
func (server *Server) DesktopPushes(ctx context.Context, userID string, after, through int64, now time.Time) ([]DesktopPush, error) {
	server.mu.Lock()
	outboxes := append([]*PushOutbox(nil), server.pushes...)
	server.mu.Unlock()
	found := []DesktopPush{}
	for _, outbox := range outboxes {
		if outbox.queue.ShownOn != nil {
			continue
		}
		pushes, err := outbox.desktopPushes(ctx, userID, after, through, now)
		if err != nil {
			return nil, err
		}
		found = append(found, pushes...)
	}
	sort.SliceStable(found, func(i, j int) bool {
		if found[i].At != found[j].At {
			return found[i].At > found[j].At
		}
		return found[i].ID > found[j].ID
	})
	return found, nil
}

// desktopPushes are a person's pushes of this outbox queued in the time
// given, newest first, as each reads now, of those that still go.
func (outbox *PushOutbox) desktopPushes(ctx context.Context, userID string, after, through int64, now time.Time) ([]DesktopPush, error) {
	rows := []struct {
		NotificationID string `db:"notification_id"`
		WorkspaceID    string `db:"workspace_id"`
		Attempts       int    `db:"attempts"`
		CreatedAt      int64  `db:"created_at"`
	}{}
	if err := outbox.queue.Store.DB().NewQuery(`
		SELECT [[notification_id]], COALESCE([[workspace_id]], '') AS [[workspace_id]], [[attempts]], [[created_at]] FROM ` + outbox.table() + `
		WHERE [[user_id]] = {:userId} AND [[created_at]] > {:after} AND [[created_at]] <= {:through}
		ORDER BY [[created_at]] DESC, [[notification_id]] DESC LIMIT {:limit}
	`).WithContext(ctx).Bind(dbx.Params{
		"userId": userID, "after": after, "through": through, "limit": desktopPushWindow,
	}).All(&rows); err != nil {
		return nil, err
	}
	pushes := make([]DesktopPush, 0, len(rows))
	for _, row := range rows {
		item := Queued{ID: row.NotificationID, Place: row.WorkspaceID, UserID: userID, Due: row.CreatedAt, Attempts: row.Attempts}
		push, goes, err := outbox.queue.Push(ctx, item, now)
		if err != nil {
			return nil, err
		}
		if goes && push.Only.takes(false) {
			pushes = append(pushes, DesktopPush{ID: desktopPushID(outbox.queue.Table, row.NotificationID), Push: push, At: row.CreatedAt})
		}
	}
	return pushes, nil
}

// desktopPushID names an outbox's item among every service's, short enough
// for any system's notification.
func desktopPushID(table, id string) string {
	digest := sha256.Sum256([]byte("desktop-push\x00" + table + "\x00" + id))
	return "s-" + hex.EncodeToString(digest[:12])
}
