package delivery

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
)

// The limits every push outbox keeps.
const (
	// PushAttempts are the tries a push gets while push services fail it.
	PushAttempts = 5
	// PushRetention is how long a settled push is remembered.
	PushRetention = 7 * 24 * time.Hour
	// pushPerTurn is how many pushes a turn sends.
	pushPerTurn = 32
	// pushPeopleAtOnce is how many people's pushes a turn sends side by side,
	// so one slow push service holds up few others' pushes.
	pushPeopleAtOnce = 8
)

// PushQueue is a service's queue of pushes to people, in a table of the
// shape PushOutboxTable makes, in its own store.
type PushQueue struct {
	Store Store
	Table string
	// Data is a mail outbox's (MailQueue.Data).
	Data string
	// Operation names its sending in what the server records.
	Operation string
	// Service is the service whose pushes these are, as phone apps name it
	// when they subscribe (Subscription.Service): its pushes go to the
	// person's browsers and to their phone apps of this service alone. ""
	// reaches the browsers and the subscriptions that name no service.
	Service string
	// PhoneApp is the service whose phone app shows these, for a service with
	// no phone app of its own; "" is Service's.
	PhoneApp string
	// Push is the push a queued item becomes as it falls due, and false when
	// it no longer goes — seen meanwhile, or no longer the person's to see —
	// which settles it skipped.
	Push func(ctx context.Context, item Queued, now time.Time) (Push, bool, error)
	// ShownOn, for a service that lists its notices to the desktop apps
	// itself, says whether the person's computer that a browser's mark names
	// shows the item itself now — the desktop app does — so that browser is
	// left out, as one computer shows a notice once. nil: the desktop apps
	// are told this outbox's pushes by the server (desktop.go).
	ShownOn func(item Queued, computer string, now time.Time) bool
	// Unread, for a service whose notices wait to be read, is how many of
	// the person's do now in the service, as its own screens badge them; the
	// desktop apps add it to the count on their icon (desktop_unread.go). A
	// service with several outboxes gives it on one. nil for one with
	// nothing that waits, to be read or to be answered.
	Unread func(ctx context.Context, userID string) (int, error)
	// Placeless is a mail outbox's (MailQueue.Placeless).
	Placeless bool
}

// PushOutbox sends a service's pushes to each browser their person turned
// push on in.
type PushOutbox struct {
	server     *Server
	queue      PushQueue
	settleHold time.Duration

	// turnMu keeps one turn at a time; wakeMu guards wake, which a turn
	// under way never holds up.
	turnMu sync.Mutex
	wakeMu sync.Mutex
	wake   func()
}

// PushOutbox is a service's push outbox; Run keeps it sending.
func (server *Server) PushOutbox(queue PushQueue) *PushOutbox {
	checkTable(queue.Table)
	outbox := &PushOutbox{server: server, queue: queue, settleHold: MailLease - server.config.Log.BusyWait, wake: func() {}}
	server.mu.Lock()
	server.pushes = append(server.pushes, outbox)
	server.mu.Unlock()
	return outbox
}

func (outbox *PushOutbox) operation() string { return outbox.queue.Operation }
func (outbox *PushOutbox) turnStage() string { return "web-push-turn" }

func (outbox *PushOutbox) setWake(wake func()) {
	outbox.wakeMu.Lock()
	defer outbox.wakeMu.Unlock()
	outbox.wake = wake
}

// Wake has the outbox's runner take a turn now: after the transaction that
// queued pushes commits.
func (outbox *PushOutbox) Wake() {
	outbox.wakeMu.Lock()
	wake := outbox.wake
	outbox.wakeMu.Unlock()
	wake()
}

// phoneApp is the service whose phone app this outbox's pushes go to.
func (outbox *PushOutbox) phoneApp() string {
	if outbox.queue.PhoneApp != "" {
		return outbox.queue.PhoneApp
	}
	return outbox.queue.Service
}

func (outbox *PushOutbox) table() string { return "{{" + outbox.queue.Table + "}}" }

// Subscribed says whether a person has a browser, a phone app or a desktop
// app this outbox's pushes go to, read in the store given — the transaction
// a caller queues in — or, nil, the accounts' own.
func (outbox *PushOutbox) Subscribed(ctx context.Context, in Store, userID string) (bool, error) {
	if outbox.desktopAsks(userID, time.Now()) {
		return true, nil
	}
	return outbox.server.subscribed(ctx, in, userID, outbox.phoneApp())
}

// Queue queues items for their people, each from its Due on, in the store
// given — the caller's transaction, which wakes the outbox once it commits —
// or, nil, the outbox's own. An item queued already stays as it was. A person
// this outbox reaches no device of is better left out (Subscribed).
func (outbox *PushOutbox) Queue(ctx context.Context, in Store, now int64, items ...Queued) error {
	store := in
	if store == nil {
		store = outbox.queue.Store
	}
	rows, people := make([]queuedRow, 0, len(items)), make([]string, 0, len(items))
	for _, item := range items {
		rows = append(rows, queuedRow{ID: item.ID, Place: item.Place, UserID: item.UserID, Due: item.Due})
		people = append(people, item.UserID)
	}
	if err := insertQueued(ctx, store, outbox.table(), now, rows, false, outbox.queue.Placeless); err != nil {
		return err
	}
	if in == nil && len(items) > 0 {
		outbox.Wake()
	}
	outbox.server.DesktopChanged(people...)
	return nil
}

type storedPush struct {
	NotificationID string `db:"notification_id"`
	WorkspaceID    string `db:"workspace_id"`
	UserID         string `db:"user_id"`
	Attempts       int    `db:"attempts"`
}

// Turn sends the due pushes and forgets settled ones after a week.
func (outbox *PushOutbox) Turn(ctx context.Context, now time.Time) (Turn, error) {
	outbox.turnMu.Lock()
	defer outbox.turnMu.Unlock()
	store := outbox.queue.Store
	table := outbox.table()
	if err := letGoOfTries(ctx, store, outbox.queue.Table, false); err != nil {
		return Turn{Next: -1}, err
	}
	if err := outbox.server.letGoOfRestored(ctx, store, outbox.queue.Table, outbox.queue.Data, false, nil, now); err != nil {
		return Turn{Next: -1}, err
	}
	if _, err := store.DB().NewQuery(`
		DELETE FROM ` + table + ` WHERE [[notification_id]] IN (
			SELECT [[notification_id]] FROM ` + table + `
			WHERE [[settled_at]] > 0 AND [[settled_at]] < {:before}
			ORDER BY [[settled_at]], [[notification_id]] LIMIT {:limit}
		)
	`).WithContext(ctx).Bind(dbx.Params{
		"before": now.Add(-PushRetention).UnixMilli(), "limit": CleanupLimit,
	}).Execute(); err != nil {
		return Turn{Next: -1}, err
	}
	due := []storedPush{}
	if err := store.DB().NewQuery(`
		SELECT [[notification_id]], COALESCE([[workspace_id]], '') AS [[workspace_id]], [[user_id]], [[attempts]]
		FROM ` + table + ` INDEXED BY [[idx_` + outbox.queue.Table + `_due]]
		WHERE [[status]] = 'pending' AND [[next_attempt_at]] <= {:now}
		ORDER BY [[next_attempt_at]], [[notification_id]] LIMIT {:limit}
	`).WithContext(ctx).Bind(dbx.Params{"now": now.UnixMilli(), "limit": pushPerTurn + 1}).All(&due); err != nil {
		return Turn{Next: -1}, err
	}
	more := len(due) > pushPerTurn
	if more {
		due = due[:pushPerTurn]
	}
	turnErrors := outbox.deliverAll(ctx, due, now)
	if err := ctx.Err(); err != nil {
		return Turn{More: more, Next: -1}, errors.Join(append(turnErrors, err)...)
	}
	var nextDue sql.NullInt64
	if err := store.DB().NewQuery(`
		SELECT MIN([[next_attempt_at]]) FROM ` + table + ` WHERE [[status]] = 'pending'
	`).WithContext(ctx).Row(&nextDue); err != nil {
		turnErrors = append(turnErrors, err)
	}
	next := int64(-1)
	if nextDue.Valid {
		next = nextDue.Int64
	}
	return Turn{More: more, Next: next}, errors.Join(turnErrors...)
}

// deliverAll sends a turn's due pushes, several people's side by side and
// each person's own in turn: a later push of a tag replaces the one before on
// their device. It is what stopped each that failed.
func (outbox *PushOutbox) deliverAll(ctx context.Context, due []storedPush, now time.Time) []error {
	people, theirs := []string{}, map[string][]Queued{}
	for _, row := range due {
		if theirs[row.UserID] == nil {
			people = append(people, row.UserID)
		}
		theirs[row.UserID] = append(theirs[row.UserID], Queued{ID: row.NotificationID, Place: row.WorkspaceID, UserID: row.UserID, Attempts: row.Attempts})
	}
	var sending sync.WaitGroup
	var failuresMu sync.Mutex
	failures, places := []error{}, make(chan struct{}, pushPeopleAtOnce)
	for _, person := range people {
		places <- struct{}{}
		sending.Go(func() {
			defer func() { <-places }()
			for _, item := range theirs[person] {
				if ctx.Err() != nil {
					return
				}
				if err := outbox.deliver(ctx, item, now); err != nil {
					failuresMu.Lock()
					failures = append(failures, err)
					failuresMu.Unlock()
				}
			}
		})
	}
	sending.Wait()
	return failures
}

// deliver sends one item to its person's browsers when the account may act
// and the service says it still goes. A push a browser's push service took
// settles it sent; one no service could take now is tried again a minute
// later, then two, up to its tries; a browser its push service no longer
// knows, or that failed too many times in a row, is forgotten, as is one
// whose sign-in ended, unpushed. A phone on the official apps' relay, turned
// off, is neither pushed to nor forgotten.
func (outbox *PushOutbox) deliver(ctx context.Context, item Queued, now time.Time) error {
	server := outbox.server
	if active, err := server.config.People.MayAct(ctx, item.UserID); err != nil {
		return err
	} else if !active {
		return outbox.settle(ctx, item, "skipped", now)
	}
	push, goes, err := outbox.queue.Push(ctx, item, now)
	if err != nil {
		return err
	}
	if !goes {
		return outbox.settle(ctx, item, "skipped", now)
	}
	// Every device the person has for this service, a window at a time.
	subscriptions, err := server.subscriptions(ctx, item.UserID, outbox.phoneApp(), "")
	if err != nil {
		return err
	}
	reaches := false
	if server.config.Relay != nil {
		if reaches, err = server.config.Relay.Reaches(ctx, item.UserID); err != nil {
			return err
		}
	}
	if len(subscriptions) == 0 && !reaches {
		return outbox.settle(ctx, item, "skipped", now)
	}
	payload, err := json.Marshal(push)
	if err != nil {
		return err
	}
	key, err := server.pushKey()
	if err != nil {
		return err
	}
	// What each push service answered is written while the store is busy
	// too (HoldAfterSend): given up at once, a push a service had taken
	// still read unsent and every device got it again.
	write := func(settle func() error) error {
		return server.holdAfterSend(ctx, outbox.queue.Operation, now.Add(outbox.settleHold), settle)
	}
	sent, retry, shownElsewhere, held, kept := false, false, false, false, false
	relay := relayHold{server: server}
	gone := []string{}
	send := func(subscription storedSubscription) error {
		// One the service keeps to other devices passes this one by.
		if !push.Only.takes(PushRelayEndpoint(subscription.Endpoint)) {
			kept = true
			return nil
		}
		// A device no longer signed in to the account gets none of its
		// pushes; one whose sign-in couldn't be read now is tried again with
		// the item.
		if subscription.Session != "" && server.config.SignedIn != nil {
			signedIn, err := server.config.SignedIn(ctx, item.UserID, subscription.Session)
			if err != nil {
				retry = true
				return nil
			}
			if !signedIn {
				return write(func() error { return server.forgetSubscription(ctx, subscription.ID) })
			}
		}
		if outbox.shownOn(item, subscription.Computer, now) {
			shownElsewhere = true
			return nil
		}
		// A phone on the official apps' relay waits while it is off; one
		// whose switch couldn't be read now is tried again with the item.
		if waits, err := relay.holds(ctx, subscription.Endpoint); err != nil || waits {
			held, retry = held || waits, retry || err != nil
			return nil
		}
		status, sendErr := server.sendPush(ctx, key, subscription, payload, now)
		switch {
		case sendErr != nil || status == http.StatusTooManyRequests || status >= 500:
			retry = true
			return nil
		case status >= 200 && status < 300:
			sent = true
			return write(func() error { return server.subscriptionFailed(ctx, subscription.ID, 0) })
		case status == http.StatusNotFound || status == http.StatusGone || subscription.Failures+1 >= pushMaxSubscriberFails:
			if subscription.Service != "" && subscription.Session != "" {
				gone = append(gone, subscription.Session)
			}
			return write(func() error { return server.forgetSubscription(ctx, subscription.ID) })
		default:
			return write(func() error { return server.subscriptionFailed(ctx, subscription.ID, subscription.Failures+1) })
		}
	}
	for index := 0; index < len(subscriptions); index++ {
		subscription := subscriptions[index]
		if index == len(subscriptions)-1 && len(subscriptions)%pushSubscriptionWindow == 0 {
			more, err := server.subscriptions(ctx, item.UserID, outbox.phoneApp(), subscription.ID)
			if err != nil {
				return err
			}
			subscriptions = append(subscriptions, more...)
		}
		if err := send(subscription); err != nil {
			return err
		}
	}
	// A browser whose subscription for the service is gone takes this push by
	// the one it has for every service's.
	for _, session := range gone {
		standing, err := server.standingIn(ctx, item.UserID, session)
		if err != nil {
			return err
		}
		for _, subscription := range standing {
			if err := send(subscription); err != nil {
				return err
			}
		}
	}
	if reaches && push.Only.takes(true) {
		took, relayErr := server.config.Relay.Push(ctx, item.UserID, push)
		sent = sent || took
		retry = retry || relayErr != nil
	}
	switch {
	case sent:
		return write(func() error { return outbox.settle(ctx, item, "sent", now) })
	case (shownElsewhere || held || kept) && !retry:
		return write(func() error { return outbox.settle(ctx, item, "skipped", now) })
	case retry && item.Attempts+1 < PushAttempts:
		return write(func() error {
			_, err := outbox.queue.Store.DB().NewQuery(`
				UPDATE ` + outbox.table() + ` SET [[attempts]] = [[attempts]] + 1,
					[[next_attempt_at]] = {:next}, [[updated_at]] = MAX([[created_at]], {:now})
				WHERE [[notification_id]] = {:id} AND [[status]] = 'pending'
			`).WithContext(ctx).Bind(dbx.Params{
				"id": item.ID, "now": now.UnixMilli(),
				"next": now.Add(time.Duration(item.Attempts+1) * time.Minute).UnixMilli(),
			}).Execute()
			return err
		})
	default:
		return write(func() error { return outbox.settle(ctx, item, "failed", now) })
	}
}

func (outbox *PushOutbox) settle(ctx context.Context, item Queued, status string, now time.Time) error {
	_, err := outbox.queue.Store.DB().NewQuery(`
		UPDATE ` + outbox.table() + `
		SET [[status]] = {:status}, [[attempts]] = [[attempts]] + 1, [[settled_at]] = {:now}, [[updated_at]] = MAX([[created_at]], {:now})
		WHERE [[notification_id]] = {:id} AND [[status]] = 'pending'
	`).WithContext(ctx).Bind(dbx.Params{"id": item.ID, "status": status, "now": now.UnixMilli()}).Execute()
	return err
}
