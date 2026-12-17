package messenger

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/store"
)

// An app is told at most eventsAnHour events of one workspace an hour, as
// Slack's Events API: past that, what happens is not told it, and once a
// minute it hears app_rate_limited, the minute it was held back in.
var eventsAnHour = 30000

type eventCount struct {
	hour, minuteTold int64
	n                int
}

type eventCounts struct {
	mu    sync.Mutex
	byOne map[string]*eventCount
}

var appEventCounts = eventCounts{byOne: map[string]*eventCount{}}

// counted says whether an installation may be told one more event now, and
// whether it is to hear it is held back (once a minute).
func (counts *eventCounts) counted(installation string, now time.Time) (told, limited bool) {
	counts.mu.Lock()
	defer counts.mu.Unlock()
	hour := now.Unix() / 3600
	one := counts.byOne[installation]
	if one == nil || one.hour != hour {
		one = &eventCount{hour: hour}
		counts.byOne[installation] = one
	}
	one.n++
	if one.n <= eventsAnHour {
		return true, false
	}
	minute := now.Unix() / 60 * 60
	if one.minuteTold == minute {
		return false, false
	}
	one.minuteTold = minute
	return false, true
}

// tellLimited tells an app it is held back this minute (Slack's
// app_rate_limited: the whole of what it is sent, no event inside).
func (apps *apps) tellLimited(ctx context.Context, one heardBy, now time.Time) {
	payload, err := json.Marshal(map[string]any{"token": one.app.ClientID, "type": "app_rate_limited", "team_id": one.workspace.ID,
		"minute_rate_limited": now.Unix() / 60 * 60, "api_app_id": one.app.ID})
	if err != nil {
		return
	}
	guard.Go("app event pushed", func() { apps.push(context.WithoutCancel(ctx), one, store.Delivery{Payload: payload}) })
}
