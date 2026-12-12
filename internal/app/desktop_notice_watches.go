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
// get no push of that workspace's notices — the app shows them; once it stops
// asking (closed, or the computer asleep) their pushes come again within a
// minute. A subscription without a mark is pushed as ever.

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
// them again.
type desktopNoticeWatches struct {
	mu       sync.Mutex
	byPerson map[string]map[string]map[string]time.Time
}

func desktopNoticeWatchesOf(app core.App) *desktopNoticeWatches {
	return app.Store().GetOrSet(desktopNoticeWatchesStoreKey, func() any {
		return &desktopNoticeWatches{byPerson: map[string]map[string]map[string]time.Time{}}
	}).(*desktopNoticeWatches)
}

// note keeps that the app with this mark asked now for these workspaces; an
// app watching more than an ask names asks in turn.
func (watches *desktopNoticeWatches) note(userID, mark string, workspaceIDs []string, now time.Time) {
	if mark == "" || userID == "" {
		return
	}
	watches.mu.Lock()
	defer watches.mu.Unlock()
	marks := watches.byPerson[userID]
	if marks == nil {
		marks = map[string]map[string]time.Time{}
		watches.byPerson[userID] = marks
	}
	for other, asked := range marks {
		for id, at := range asked {
			if now.Sub(at) > desktopNoticeWatchFresh {
				delete(asked, id)
			}
		}
		if len(asked) == 0 {
			delete(marks, other)
		}
	}
	asked := marks[mark]
	if asked == nil {
		if len(marks) >= desktopNoticeWatchesPerPersonMax {
			return
		}
		asked = map[string]time.Time{}
		marks[mark] = asked
	}
	for _, id := range workspaceIDs {
		if id = strings.TrimSpace(id); id != "" {
			asked[id] = now
		}
	}
}

// showsHere says whether the app with this mark shows the person's notices
// of the workspace now, so that computer's browsers get no push of them.
func (watches *desktopNoticeWatches) showsHere(userID, mark, workspaceID string, now time.Time) bool {
	if mark == "" {
		return false
	}
	watches.mu.Lock()
	defer watches.mu.Unlock()
	at, found := watches.byPerson[userID][mark][workspaceID]
	return found && now.Sub(at) <= desktopNoticeWatchFresh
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
