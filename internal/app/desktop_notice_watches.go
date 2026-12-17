package app

import (
	"errors"
	"regexp"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// One computer shows a person's notice in one place. The desktop app's menu
// bar asks for the person's notices itself (desktop_notices.go), naming the
// computer it runs on by a mark of its own for this server: a random value
// the app made, which says nothing of the person or the computer. A browser
// the app opened there carries the same mark into its push subscription
// (web_push.go). While the app asks for a workspace, that computer's browsers
// get no push of that workspace's notices — the app shows them — and while
// it asks for the services' notices, none of theirs; once it stops
// asking, their pushes come again within a minute. The app says when its
// computer goes to sleep, and its browsers stay left out until it wakes; and
// when the app ends, and they are pushed again at once
// (desktop_notice_asleep.go). A subscription without a mark is pushed as
// ever.

const (
	desktopNoticeWatchFresh          = time.Minute
	desktopNoticeWatchesStoreKey     = "leafenDesktopNoticeWatches"
	desktopNoticeWatchesPerPersonMax = 16
)

var desktopComputerMarkPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)

// desktopComputerMark is a mark as the app and the browser give it, "" for
// none or one that isn't a mark.
func desktopComputerMark(raw string) string {
	if desktopComputerMarkPattern.MatchString(raw) {
		return raw
	}
	return ""
}

// desktopNoticeWatches are the apps asking now: by person and mark, when
// each workspace was last asked for. They live in the server's memory: a
// restart forgets them, and the next ask, at most twenty seconds on, notes
// them again; but what a computer asleep asked for last is kept in the log
// database too (desktop_notice_asleep.go), as it asks again only once it
// wakes.
type desktopNoticeWatches struct {
	app      core.App
	mu       sync.Mutex
	byPerson map[string]map[string]map[string]time.Time
	// asleep is, by person and mark, when that computer's app said it goes
	// to sleep; loaded, whether the log database was read.
	asleep map[string]map[string]time.Time
	loaded bool
}

func desktopNoticeWatchesOf(app core.App) *desktopNoticeWatches {
	return app.Store().GetOrSet(desktopNoticeWatchesStoreKey, func() any {
		return &desktopNoticeWatches{app: app, byPerson: map[string]map[string]map[string]time.Time{},
			asleep: map[string]map[string]time.Time{}}
	}).(*desktopNoticeWatches)
}

// note keeps that the app with this mark asked now for these workspaces; an
// app watching more than an ask names asks in turn.
func (watches *desktopNoticeWatches) note(userID, mark string, workspaceIDs []string, now time.Time) {
	watches.noteAsked(userID, mark, now, func(asked map[string]time.Time) {
		for _, id := range workspaceIDs {
			if id = strings.TrimSpace(id); id != "" {
				asked[id] = now
			}
		}
	})
}

// noteServices keeps that the app with this mark asked now for the
// services' notices (desktop_notice_services.go), and, past the minute,
// that an app of the person did (desktop_notice_service_asks.go).
func (watches *desktopNoticeWatches) noteServices(userID, mark string, now time.Time) {
	if mark == "" || userID == "" {
		return
	}
	watches.noteAsked(userID, mark, now, func(asked map[string]time.Time) { asked[desktopNoticeServicesWatch] = now })
	desktopServiceAsksOf(watches.app).note(userID, now)
}

// noteAsked keeps what the app with this mark asked for now (ask), with
// what it stopped asking for a while ago let go: the app asking, its
// computer is awake.
func (watches *desktopNoticeWatches) noteAsked(userID, mark string, now time.Time, ask func(map[string]time.Time)) {
	if mark == "" || userID == "" {
		return
	}
	watches.mu.Lock()
	watches.load(now)
	marks := watches.byPerson[userID]
	if marks == nil {
		marks = map[string]map[string]time.Time{}
		watches.byPerson[userID] = marks
	}
	for other, asked := range marks {
		for id, at := range asked {
			if now.Sub(at) > desktopNoticeWatchFresh && !watches.heldAsleep(userID, other, at, now) {
				delete(asked, id)
			}
		}
		if len(asked) == 0 {
			delete(marks, other)
		}
		if asleepAt, asleep := watches.asleep[userID][other]; asleep && (len(asked) == 0 || now.Sub(asleepAt) > desktopNoticeAsleepMost) {
			delete(watches.asleep[userID], other)
		}
	}
	asked := marks[mark]
	if asked == nil {
		if len(marks) >= desktopNoticeWatchesPerPersonMax {
			watches.mu.Unlock()
			return
		}
		asked = map[string]time.Time{}
		marks[mark] = asked
	}
	woke := watches.wake(userID, mark, now)
	ask(asked)
	watches.mu.Unlock()
	if woke {
		watches.forgetAsleep(userID, mark)
	}
}

// showsHere says whether the app with this mark shows the person's notices
// of the workspace now, so that computer's browsers get no push of them:
// it asked for them within the minute, or did as its computer went to sleep
// and it hasn't woken.
func (watches *desktopNoticeWatches) showsHere(userID, mark, workspaceID string, now time.Time) bool {
	if mark == "" {
		return false
	}
	watches.mu.Lock()
	defer watches.mu.Unlock()
	watches.load(now)
	at, found := watches.byPerson[userID][mark][workspaceID]
	return found && (now.Sub(at) <= desktopNoticeWatchFresh || watches.heldAsleep(userID, mark, at, now))
}

// A subscription keeps the mark its browser gave; one kept before has none,
// and is pushed as ever.
const webPushSubscriptionComputerSQL = `ALTER TABLE {{leafen_web_push_subscriptions}} ADD COLUMN [[computer]]
	TEXT NOT NULL DEFAULT '' CHECK (length([[computer]]) <= 64)`

func ensureNativeWebPushComputerSchema(app core.App) error {
	if _, err := app.DB().NewQuery(webPushSubscriptionComputerSQL).Execute(); err != nil {
		return err
	}
	return validateNativeWebPushComputerSchema(app)
}

func validateNativeWebPushComputerSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_web_push_subscriptions')
		WHERE [[name]] = 'computer' AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
