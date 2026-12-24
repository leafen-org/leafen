package v3

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/drive/guarded"
)

// Telling channels: after each change to the drive, and while a message
// waits, the channels are looked over on the server's own — what each one's
// person may see of what changed since it last looked decides whether it is
// told — and each message goes out by itself, the next of a channel only once
// the one before was taken or given up. What changes while one waits is told
// in the next, once. An address that answers with the server's trouble, or
// not at all, is tried again a while later; one that refuses is told no more
// of that message. The address is a person's word: the client the server
// hands the drive (UseOutside) reaches public addresses alone.

// channelMessage is a message of a channel: the state the Drive API names, and
// for a file what of it changed.
type channelMessage struct {
	State   string   `json:"state"`
	Changed []string `json:"changed,omitempty"`
}

func (message channelMessage) text() string {
	text, _ := json.Marshal(message)
	return string(text)
}

// channelWaits is how long a message not taken waits, each time.
var channelWaits = []time.Duration{10 * time.Second, time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour}

const (
	channelsAtOnce = 4
	channelTimeout = 15 * time.Second
	// channelLook is how many changes one look reads for one a channel's
	// person may see.
	channelLook = 1000
)

// channelTeller runs the telling, once at a time.
type channelTeller struct {
	mutex       sync.Mutex
	busy, again bool
	timer       *time.Timer
	// opening is done as the drive's file closes (EndWith).
	opening context.Context
}

// EndWith has what the API does by itself, again and again, end with the
// opening of the drive's file it was made for: a server started again in the
// same program makes another API on the file it opens.
func (api *API) EndWith(opening context.Context) { api.teller.opening = opening }

// ended says whether the drive's file closed.
func (api *API) ended() bool {
	return api.teller.opening != nil && api.teller.opening.Err() != nil
}

// UseOutside hands the API the client it calls people's addresses with, which
// reaches public addresses alone. Without it no channel is made.
func (api *API) UseOutside(client *http.Client) {
	api.outsideClient = client
	if client != nil {
		api.tellSoon()
	}
}

// tellSoon has the channels looked over, now or once the look under way ends.
func (api *API) tellSoon() {
	if api.outsideClient == nil || api.ended() {
		return
	}
	api.teller.mutex.Lock()
	defer api.teller.mutex.Unlock()
	if api.teller.busy {
		api.teller.again = true
		return
	}
	api.teller.busy = true
	go api.tellGuarded()
}

// tellGuarded looks the channels over; one that panics rests, as a loop of
// the server's does, and the look starts again after it.
func (api *API) tellGuarded() {
	if !guarded.Run("telling the drive's channels", api.tell) {
		return
	}
	api.teller.mutex.Lock()
	defer api.teller.mutex.Unlock()
	api.teller.busy, api.teller.again = false, false
	if api.teller.timer != nil {
		api.teller.timer.Stop()
	}
	api.teller.timer = time.AfterFunc(guarded.Rest, api.tellSoon)
}

func (api *API) tell() {
	for {
		next := api.tellTurn()
		api.teller.mutex.Lock()
		if !api.teller.again {
			api.teller.busy = false
			if api.teller.timer != nil {
				api.teller.timer.Stop()
			}
			if !next.IsZero() {
				api.teller.timer = time.AfterFunc(max(time.Until(next), time.Second), api.tellSoon)
			}
			api.teller.mutex.Unlock()
			return
		}
		api.teller.again = false
		api.teller.mutex.Unlock()
	}
}

type channelRow struct {
	userID, id, resourceID, resource, uri, query, address, token, held, waiting, signIn string
	until, seen, number, due                                                            int64
	tries                                                                               int
}

// tellTurn looks over the channels and sends what is due, answering when the
// next message is.
func (api *API) tellTurn() (next time.Time) {
	defer func() { guarded.Note("looking over the drive's channels", recover()) }()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	db, now := api.store.DB(), time.Now()
	newest, err := api.nextChange(ctx)
	if err != nil {
		return now.Add(time.Minute)
	}
	rows, err := db.QueryContext(ctx, `SELECT user_id, id, resource_id, resource, resource_uri, query, address, token, held, waiting, until, seen, number, due, tries, sign_in
		FROM channels WHERE until > ? AND (waiting <> '' OR seen < ?)`, now.UnixMilli(), newest-1)
	if err != nil {
		return now.Add(time.Minute)
	}
	var all []*channelRow
	for rows.Next() {
		one := &channelRow{}
		if err := rows.Scan(&one.userID, &one.id, &one.resourceID, &one.resource, &one.uri, &one.query, &one.address, &one.token, &one.held, &one.waiting,
			&one.until, &one.seen, &one.number, &one.due, &one.tries, &one.signIn); err != nil {
			rows.Close()
			return now.Add(time.Minute)
		}
		all = append(all, one)
	}
	rows.Close()
	var sending sync.WaitGroup
	slots := make(chan struct{}, channelsAtOnce)
	var mutex sync.Mutex
	later := func(at time.Time) {
		mutex.Lock()
		defer mutex.Unlock()
		if next.IsZero() || at.Before(next) {
			next = at
		}
	}
	for _, one := range all {
		slots <- struct{}{}
		sending.Go(func() {
			defer func() { guarded.Note("telling a channel", recover()); <-slots }()
			if at := api.tellChannel(ctx, one, newest-1); !at.IsZero() {
				later(at)
			}
		})
	}
	sending.Wait()
	return next
}

// tellChannel sends a channel's waiting message, then looks whether there is
// another, answering when it is to be looked at again, if by itself.
func (api *API) tellChannel(ctx context.Context, one *channelRow, newest int64) time.Time {
	db := api.store.DB()
	alive, err := api.signInAlive(ctx, one.userID, one.signIn)
	if err != nil {
		return time.Now().Add(time.Minute)
	}
	if !alive {
		_, _ = db.ExecContext(ctx, `DELETE FROM channels WHERE user_id = ? AND id = ? AND resource_id = ?`, one.userID, one.id, one.resourceID)
		return time.Time{}
	}
	for {
		if one.waiting != "" {
			if at := time.UnixMilli(one.due); time.Now().Before(at) {
				return at
			}
			if taken := api.sendChannel(ctx, one); !taken && one.tries < len(channelWaits) {
				due := time.Now().Add(channelWaits[one.tries])
				_, _ = db.ExecContext(ctx, `UPDATE channels SET due = ?, tries = tries + 1 WHERE user_id = ? AND id = ? AND resource_id = ?`,
					due.UnixMilli(), one.userID, one.id, one.resourceID)
				return due
			}
			one.number, one.waiting, one.tries = one.number+1, "", 0
			if _, err := db.ExecContext(ctx, `UPDATE channels SET number = ?, waiting = '', tries = 0 WHERE user_id = ? AND id = ? AND resource_id = ?`,
				one.number, one.userID, one.id, one.resourceID); err != nil {
				return time.Now().Add(time.Minute)
			}
		}
		if one.seen >= newest {
			return time.Time{}
		}
		person, acts, err := api.channelPerson(ctx, one.userID)
		if err != nil {
			return time.Now().Add(time.Minute)
		}
		if !acts {
			_, _ = db.ExecContext(ctx, `DELETE FROM channels WHERE user_id = ? AND id = ?`, one.userID, one.id)
			return time.Time{}
		}
		message := channelMessage{}
		if one.resource == channelChanges {
			message.State, one.seen, err = api.changedFor(ctx, person, one, newest)
		} else {
			message, one.held, err = api.changedFile(ctx, person, one)
			one.seen = newest
		}
		if err != nil {
			return time.Now().Add(time.Minute)
		}
		if message.State != "" {
			one.waiting, one.due = message.text(), time.Now().UnixMilli()
		}
		if _, err := db.ExecContext(ctx, `UPDATE channels SET seen = ?, held = ?, waiting = ?, due = ? WHERE user_id = ? AND id = ? AND resource_id = ?`,
			one.seen, one.held, one.waiting, one.due, one.userID, one.id, one.resourceID); err != nil {
			return time.Now().Add(time.Minute)
		}
	}
}

// changedFor says "change" where one of the changes since a channel last
// looked is its person's to hear of, and how far it looked.
func (api *API) changedFor(ctx context.Context, person member, one *channelRow, newest int64) (string, int64, error) {
	var wanted changesWanted
	if err := json.Unmarshal([]byte(one.query), &wanted); err != nil {
		return "", newest, nil
	}
	rows, err := api.store.DB().QueryContext(ctx, `SELECT DISTINCT change_type, COALESCE(file_id, drive_id), COALESCE(left_parent, ''), COALESCE(taken_from, '') FROM changes
		WHERE change_id > ? AND change_id <= ? AND COALESCE(file_id, drive_id) IS NOT NULL LIMIT ?`, one.seen, newest, channelLook)
	if err != nil {
		return "", one.seen, err
	}
	type changed struct{ kind, id, left, taken string }
	var all []changed
	for rows.Next() {
		var each changed
		if err := rows.Scan(&each.kind, &each.id, &each.left, &each.taken); err != nil {
			rows.Close()
			return "", one.seen, err
		}
		all = append(all, each)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return "", one.seen, err
	}
	for _, each := range all {
		heard, err := api.hearsOf(ctx, person, wanted, each.kind, each.id, each.left, each.taken)
		if err != nil {
			return "", one.seen, err
		}
		if heard {
			return "change", newest, nil
		}
	}
	if len(all) == channelLook {
		// More than one look reads: told, the client reads which are its own.
		return "change", newest, nil
	}
	return "", newest, nil
}

// changedFile is what became of a watched file since it was last looked at,
// and how it is now.
func (api *API) changedFile(ctx context.Context, person member, one *channelRow) (channelMessage, string, error) {
	var was, now watchedFile
	_ = json.Unmarshal([]byte(one.held), &was)
	item, role, err := api.find(ctx, api.store.DB(), person, one.resource, "reader")
	if errors.Is(err, errNotFound) {
		if one.held == "" {
			return channelMessage{}, "", nil
		}
		return channelMessage{State: "remove"}, "", nil
	}
	if err != nil {
		return channelMessage{}, one.held, err
	}
	held, err := api.stateOf(ctx, person, item, role)
	if err != nil {
		return channelMessage{}, one.held, err
	}
	_ = json.Unmarshal([]byte(held), &now)
	switch {
	case held == one.held:
		return channelMessage{}, held, nil
	case one.held == "":
		return channelMessage{State: "add"}, held, nil
	case now.Trashed && !was.Trashed:
		return channelMessage{State: "trash"}, held, nil
	case !now.Trashed && was.Trashed:
		return channelMessage{State: "untrash"}, held, nil
	}
	var changed []string
	for _, part := range []struct{ name, was, now string }{{"content", was.Content, now.Content}, {"parents", was.Parents, now.Parents},
		{"children", was.Children, now.Children}, {"permissions", was.Permissions, now.Permissions}} {
		if part.was != part.now {
			changed = append(changed, part.name)
		}
	}
	if len(changed) == 0 {
		changed = []string{"properties"}
	}
	return channelMessage{State: "update", Changed: changed}, held, nil
}

// sendChannel sends a channel's message, saying whether its address took it
// or refused it: it isn't to be sent again.
func (api *API) sendChannel(ctx context.Context, one *channelRow) bool {
	var message channelMessage
	if json.Unmarshal([]byte(one.waiting), &message) != nil {
		return true
	}
	// One whose token the server's key doesn't open isn't sent without it: its
	// client would take the message for another's.
	token, err := api.store.Unseal(one.token)
	if err != nil {
		return false
	}
	body := []byte{}
	if one.resource == channelChanges && message.State != "sync" {
		body = []byte(`{"kind":"drive#changes"}`)
	}
	ctx, cancel := context.WithTimeout(ctx, channelTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, one.address, bytes.NewReader(body))
	if err != nil {
		return true
	}
	request.Header.Set("Content-Type", "application/json; charset=utf-8")
	request.Header.Set("User-Agent", "Leafen Drive notifications")
	for name, value := range map[string]string{
		"X-Goog-Channel-ID": one.id, "X-Goog-Channel-Token": token, "X-Goog-Message-Number": strconv.FormatInt(one.number+1, 10),
		"X-Goog-Channel-Expiration": time.UnixMilli(one.until).UTC().Format(http.TimeFormat), "X-Goog-Resource-ID": one.resourceID,
		"X-Goog-Resource-URI": one.uri, "X-Goog-Resource-State": message.State, "X-Goog-Changed": strings.Join(message.Changed, ","),
	} {
		if value != "" {
			request.Header.Set(name, value)
		}
	}
	answer, err := api.outsideClient.Do(request)
	if err != nil {
		return false
	}
	_, _ = io.CopyN(io.Discard, answer.Body, 4<<10)
	answer.Body.Close()
	return answer.StatusCode < 500
}
