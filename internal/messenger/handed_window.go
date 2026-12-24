package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"sync"
	"time"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A window of an app's, or a workflow's form, taken out of the page into a
// browser window of its own. The page keeps what is written in it here under a
// key it makes up (windows.handOver), and opens an address that holds the key
// and nothing else; the new window, signed in by the same sign-in, takes it once
// (windows.take), and every page of the person's hears that it was. A page
// whose window never came takes it back (windows.takeBack). It is a matter of
// seconds, so it is kept in memory alone: a server that starts again ends it,
// and the page still has what was written.

const (
	// handedLife is how long a window waits to be taken.
	handedLife = time.Minute
	// mostHanded and mostHandedBytes are how many a person has waiting, and
	// how much is written in one.
	mostHanded      = 8
	mostHandedBytes = 1 << 20
)

// handedKey is a key a page makes up: long enough that nobody meets one.
var handedKey = regexp.MustCompile(`^[A-Za-z0-9_-]{32,64}$`)

// handedView is one of an app's windows, the ones under it first, with what
// is written in it.
type handedView struct {
	ID    string          `json:"view_id"`
	State json.RawMessage `json:"state"`
}

// handed is a window on its way.
type handed struct {
	account, session string
	views            []handedView
	run              string
	answers          json.RawMessage
	channel          string
	expires          time.Time
}

type handedWindows struct {
	mu      sync.Mutex
	waiting map[string]handed
}

// put keeps one under its key; false for a key another is under. The oldest
// of a person with many gives way.
func (kept *handedWindows) put(key string, one handed, now time.Time) bool {
	kept.mu.Lock()
	defer kept.mu.Unlock()
	if kept.waiting == nil {
		kept.waiting = map[string]handed{}
	}
	oldest, theirs := "", 0
	for other, was := range kept.waiting {
		if now.After(was.expires) {
			delete(kept.waiting, other)
		} else if was.account == one.account {
			theirs++
			if oldest == "" || was.expires.Before(kept.waiting[oldest].expires) {
				oldest = other
			}
		}
	}
	if _, there := kept.waiting[key]; there {
		return false
	}
	if theirs >= mostHanded {
		delete(kept.waiting, oldest)
	}
	kept.waiting[key] = one
	return true
}

// take gives one to the sign-in it was handed over by, once. Asked by
// another, it stays where it is, and they learn nothing of it.
func (kept *handedWindows) take(key string, me caller, now time.Time) (handed, bool) {
	kept.mu.Lock()
	defer kept.mu.Unlock()
	one, there := kept.waiting[key]
	if !there || one.account != me.account.UserID || one.session != me.account.SessionID {
		return handed{}, false
	}
	delete(kept.waiting, key)
	return one, !now.After(one.expires)
}

func (w *web) registerOwnWindows(api *slackapi.API) {
	api.Handle(windowsHandOverMethod, changing(w.windowsHandOver))
	api.Handle(windowsTakeMethod, changing(w.windowsTake))
	api.Handle(windowsTakeBackMethod, changing(w.windowsTakeBack))
}

// windowKeeper is a person at a page of their own sign-in, the only one that
// hands a window over or takes one: no app and no agent's connection.
func (w *web) windowKeeper(ctx context.Context, call *slackapi.Call) (caller, string, error) {
	if call.Token != nil {
		return caller{}, "", slackapi.Refuse("not_allowed_token_type")
	}
	me, err := w.people.member(ctx, call)
	if err != nil {
		return me, "", err
	}
	if me.account.SessionID == "" || me.account.App.ID != "" {
		return me, "", slackapi.Refuse("not_allowed_token_type")
	}
	key := arg(call, "key")
	if !handedKey.MatchString(key) {
		return me, "", slackapi.Refuse("invalid_arguments")
	}
	return me, key, nil
}

func (w *web) windowsHandOver(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, key, err := w.windowKeeper(ctx, call)
	if err != nil {
		return nil, err
	}
	one := handed{account: me.account.UserID, session: me.account.SessionID, run: arg(call, "run_id"), channel: arg(call, "channel"), expires: w.now().Add(handedLife)}
	if _, err := structured(call, "views", &one.views); err != nil {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if _, err := structured(call, "answers", &one.answers); err != nil {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	written := len(one.answers) + len(one.run) + len(one.channel)
	for _, view := range one.views {
		written += len(view.State) + len(view.ID)
	}
	if (len(one.views) == 0) == (one.run == "") || len(one.views) > mostViews {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if written > mostHandedBytes {
		return nil, slackapi.Refuse("view_too_large")
	}
	for _, view := range one.views {
		if _, err := w.ownView(ctx, me, view.ID); err != nil {
			return nil, err
		}
	}
	if !w.handed.put(key, one, w.now()) {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	return slackapi.Result{}, nil
}

// ownView is a window of an app's open for the caller.
func (w *web) ownView(ctx context.Context, me caller, id string) (store.View, error) {
	view, err := me.data.ViewByID(ctx, id)
	if err != nil {
		return view, found(err, "view_not_found")
	}
	if view.User != me.user.PK || view.Closed || view.Kind != "modal" {
		return view, slackapi.Refuse("view_not_found")
	}
	return view, nil
}

// windowsTake gives the new window what was handed over: an app's windows as
// they stand now, which the app may have drawn anew on the way.
func (w *web) windowsTake(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, key, err := w.windowKeeper(ctx, call)
	if err != nil {
		return nil, err
	}
	one, there := w.handed.take(key, me, w.now())
	if !there {
		return nil, slackapi.Refuse("window_not_found")
	}
	answer := windowTakenAnswer{Channel: one.channel, RunID: one.run, Answers: one.answers, Views: []windowViewWire{}}
	for _, kept := range one.views {
		view, err := w.ownView(ctx, me, kept.ID)
		if refused := (&slackapi.Error{}); errors.As(err, &refused) {
			continue
		} else if err != nil {
			return nil, err
		}
		installation, err := me.data.InstallationByID(ctx, view.Installation)
		if errors.Is(err, store.ErrNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		answer.Views = append(answer.Views, windowViewWire{View: w.viewObject(view, installation, me.workspace), State: kept.State})
	}
	w.live.Send([]string{me.account.UserID}, realtime.Event(slackapi.Fields(windowTakenEventWire{Type: windowTakenEvent, Key: key})))
	return slackapi.Answer(answer), nil
}

// windowsTakeBack has the page that handed a window over keep it after all;
// refused once it was taken.
func (w *web) windowsTakeBack(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, key, err := w.windowKeeper(ctx, call)
	if err != nil {
		return nil, err
	}
	if _, there := w.handed.take(key, me, w.now()); !there {
		return nil, slackapi.Refuse("window_not_found")
	}
	return slackapi.Result{}, nil
}
