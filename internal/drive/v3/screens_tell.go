package v3

import (
	"context"
	"sync"
	"time"

	"leafen.org/leafen/internal/drive/guarded"
)

// Telling people's open screens (the server's open socket, which every screen
// of it holds): after each change to the drive, the people with a screen open
// that hears of the drive's changes are looked over as a channel's person is
// — whether something of what changed since the drive last looked for them is
// theirs to hear of in the changes list, items of shared drives and ones they
// no longer see among it — and those for whom it is are told something
// changed, never what nor its name: their screen reads the changes list as
// them. So an open list follows other people's changes, and the person's on
// another screen, within a moment.

// Screens reach people's open screens: who has one that hears of the drive's
// changes, and telling them; and, as changes go on, saying so to the screens
// that open in the next minutes (Changed), which read before them and heard
// of none: they look too.
type Screens struct {
	Hearing func() []string
	Tell    func(userIDs []string)
	Changed func()
}

// screenTeller looks the screens over, once at a time.
type screenTeller struct {
	mutex       sync.Mutex
	busy, again bool
	// lookedTo is the last change looked over; seen, the last each person was looked for at.
	lookedTo int64
	seen     map[string]int64
	// awaited is when they were last told of each file whose readers wait for its pages (seen_office.go).
	awaited map[string]time.Time
}

// UseScreens hands the API the server's open screens. Without it, none is told.
func (api *API) UseScreens(screens Screens) {
	api.screens = screens
}

// tellScreensSoon has the screens looked over, now or once the look under way ends.
func (api *API) tellScreensSoon() {
	if api.screens.Hearing == nil || api.screens.Tell == nil || api.ended() {
		return
	}
	teller := &api.screenTeller
	teller.mutex.Lock()
	defer teller.mutex.Unlock()
	if teller.busy {
		teller.again = true
		return
	}
	teller.busy = true
	guarded.Go("telling the drive's open screens", func() {
		defer func() {
			teller.mutex.Lock()
			teller.busy = false
			teller.mutex.Unlock()
		}()
		for {
			api.tellScreens()
			teller.mutex.Lock()
			again := teller.again
			teller.again = false
			teller.mutex.Unlock()
			if !again {
				return
			}
		}
	})
}

// screenChange is a change looked over for the screens.
type screenChange struct {
	id                    int64
	kind, of, left, taken string
}

// tellScreens tells those of the people hearing for whom a change since they
// were last looked for is theirs to hear of.
func (api *API) tellScreens() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	teller := &api.screenTeller
	next, err := api.nextChange(ctx)
	if err != nil {
		return
	}
	newest := next - 1
	// Said before the people hearing are read: a screen that hears of the
	// drive after hears of these as it opens.
	if newest > teller.lookedTo && api.screens.Changed != nil {
		api.screens.Changed()
	}
	people := api.screens.Hearing()
	if teller.seen == nil {
		teller.seen = map[string]int64{}
	}
	// One first heard is looked for from the changes this look reads: its screen read those before as it opened.
	from, hearing := newest, map[string]bool{}
	for _, userID := range people {
		hearing[userID] = true
		if _, known := teller.seen[userID]; !known {
			teller.seen[userID] = min(teller.lookedTo, newest)
		}
		from = min(from, teller.seen[userID])
	}
	for userID := range teller.seen {
		if !hearing[userID] {
			delete(teller.seen, userID)
		}
	}
	teller.lookedTo = newest
	if from >= newest {
		return
	}
	rows, err := api.store.DB().QueryContext(ctx, `SELECT change_id, change_type, COALESCE(file_id, drive_id), COALESCE(left_parent, ''), COALESCE(taken_from, '') FROM changes
		WHERE change_id > ? AND change_id <= ? AND COALESCE(file_id, drive_id) IS NOT NULL ORDER BY change_id LIMIT ?`, from, newest, channelLook)
	if err != nil {
		return
	}
	var changes []screenChange
	for rows.Next() {
		var one screenChange
		if err := rows.Scan(&one.id, &one.kind, &one.of, &one.left, &one.taken); err != nil {
			rows.Close()
			return
		}
		changes = append(changes, one)
	}
	rows.Close()
	if rows.Err() != nil {
		return
	}
	wanted := changesWanted{Shared: true, Removed: true}
	var told []string
	for _, userID := range people {
		since := teller.seen[userID]
		teller.seen[userID] = newest
		person, acts, err := api.channelPerson(ctx, userID)
		if err != nil || !acts {
			continue
		}
		// Their open screens show apps' files too, where they ask for them.
		person.apps = &appDoor{}
		looked := map[string]bool{}
		for _, one := range changes {
			key := one.kind + " " + one.of + " " + one.left + " " + one.taken
			if one.id <= since || looked[key] {
				continue
			}
			looked[key] = true
			// More than one look reads is told: the screen reads which are its own.
			heard, err := api.hearsOf(ctx, person, wanted, one.kind, one.of, one.left, one.taken)
			if err == nil && heard || len(changes) == channelLook {
				told = append(told, userID)
				break
			}
		}
	}
	if len(told) > 0 {
		api.screens.Tell(told)
	}
}
