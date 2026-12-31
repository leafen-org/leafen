package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"time"

	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/outbound"
)

// leafen_hook: an app's worker sends JSON to one of the webhooks people gave
// it (hook_addresses.go), by its ID. It names no address, so there is no other
// place it could send to; what is sent goes by whatever anything of the app's
// does — whose run it is, what its person let it, the organizations' data
// rules, the switch that shuts every way out — and is on the same record.
//
// What the other side answers decides whether the address stands: one it has
// no webhook at any more (404, 410) is sent nothing until whoever gave it
// enters it again; one that said no hookFailures times on end is left alone
// for an hour, and twice as long after each no that follows, up to a day; and
// one that asks to be left alone a while is. What never got an answer says
// nothing of it: this server may be the one that was cut off, and an app that
// watches things should be heard once it is back.

const (
	// hookPerMinute is how often one address is sent something in a minute, and hookTogether how much at once.
	hookPerMinute = 30
	hookTogether  = 4
	// hookFailures is how many answers of no on end leave an address alone, for
	// hookRests at first and mostHookRests at most.
	hookFailures  = 10
	hookRests     = time.Hour
	mostHookRests = 24 * time.Hour
	// hookHeldBack bounds how long an address is left alone for its asking to be.
	hookHeldBack = time.Hour
)

const hookTakes = `leafen_hook takes {"hook": "<the ID askHook gave>", "json": {…}}.`

var hookSendLimits = outbound.NewLimits(hookPerMinute, hookTogether)

type hookAsked struct {
	Hook string          `json:"hook"`
	JSON json.RawMessage `json:"json"`
}

// hookSender is leafen_hook for a run.
func (service *Service) hookSender(run performance) appengine.HostFunc {
	return func(ctx context.Context, payload []byte) ([]byte, error) {
		asked := hookAsked{}
		if err := json.Unmarshal(payload, &asked); err != nil || asked.Hook == "" || len(asked.JSON) == 0 || bytes.Equal(bytes.TrimSpace(asked.JSON), []byte("null")) {
			return nil, saysNo(reasonRequest, "%s", hookTakes)
		}
		if run.kind() == runOfGuest && !slices.Contains(run.reaches, reachesHooks) {
			return nil, saysNo(reasonGuests, `What someone with no account sets going sends to no webhook but where the manifest says so beside it (reaches "hooks").`)
		}
		if err := service.goesOut(ctx, run); err != nil {
			return nil, err
		}
		ctx, done := appengine.Waiting(ctx)
		defer done()
		hook, address, err := service.hookStands(ctx, run.app, asked.Hook)
		if err != nil {
			return nil, err
		}
		said, record, err := outbound.SendHook(ctx, service.hookCall(ctx, run, hook.ID), address, asked.JSON)
		if errors.Is(err, errLeavingRefused) {
			record.Outcome = "dlp"
		}
		kept := context.WithoutCancel(ctx)
		service.recordRelay(kept, run.app.manifest.ID, run.person, record)
		service.hookAnswered(kept, hook, record.Status, said.RetryAfterSeconds)
		if err != nil {
			return nil, relayNo(err, "")
		}
		return json.Marshal(said)
	}
}

// hookStands is one of an app's webhooks by its ID, with its address, where something may be sent there now.
func (service *Service) hookStands(ctx context.Context, app *installed, id string) (hookAddress, string, error) {
	gone := func(why string) *hostNo { return saysNo(reasonGone, "%s", why) }
	hook, err := service.hookNamed(ctx, app.manifest.ID, id)
	_, asked := app.manifest.hookList(hook.Key)
	switch {
	case errors.Is(err, errHookNotFound) || err == nil && !asked:
		return hook, "", gone("The app has no such webhook, or it was removed: ask someone to add it again (askHook).")
	case err != nil:
		return hook, "", saysNo(reasonFailed, "The app's webhooks couldn't be read.")
	case hook.Stopped != "":
		return hook, "", gone("The other service has no such webhook any more: whoever added it enters its new address (askHook).")
	}
	stays, err := service.mayStay(ctx, app, hook.By)
	if err != nil {
		return hook, "", saysNo(reasonFailed, "Whether whoever added the webhook may still use the app couldn't be read.")
	}
	if !stays {
		return hook, "", gone("Whoever added the webhook doesn't use the app any more: ask someone else to add it again (askHook).")
	}
	address, reads := service.opened(hook)
	if !reads {
		return hook, "", gone("The webhook's address was encrypted on another server: whoever added it enters it again (askHook).")
	}
	if rests := hook.rests(appNow()); rests > 0 {
		no := saysNo(reasonTooMany, "The other service asked for nothing more for now.")
		if hook.Failures >= hookFailures {
			no = saysNo(reasonTooMany, "The other service took nothing %d times on end, so it is left alone for a while.", hook.Failures)
		}
		no.RetryAfter = int(math.Ceil(rests.Seconds()))
		return hook, "", no
	}
	return hook, address, nil
}

// hookCall is what a call to a webhook goes by, for a run.
func (service *Service) hookCall(ctx context.Context, run performance, id string) outbound.Call {
	app := run.app
	return outbound.Call{Errors: relayErrors, Agent: app.agent(), Owner: outsideOwner(app.manifest.ID), Closed: service.hookNow(ctx, run), Leaving: service.leaving(ctx, run),
		Admit: func() (func(), bool) {
			now := appNow()
			release, admitted := relayLimits.Admit(app.manifest.ID, run.person.UserID, now)
			if !admitted {
				return nil, false
			}
			end, admitted := hookSendLimits.Admit(id, "", now)
			if !admitted {
				release()
				return nil, false
			}
			return func() { end(); release() }, true
		}}
}

// hookAnswered keeps what the other side answered a call to an address, by
// which it stands or is left alone: 0 for one that never got an answer.
func (service *Service) hookAnswered(ctx context.Context, hook hookAddress, status, retryAfter int) {
	now, set, args := appNow(), "", []any{}
	switch {
	case status == 0:
		return
	case status >= 200 && status < 300:
		set, args = `failures = 0, stopped = '', rests_until = '', used_at = ?`, []any{stamp(now)}
	case status == http.StatusNotFound || status == http.StatusGone:
		set, args = `failures = failures + 1, stopped = ?`, []any{hookRefused}
	case status == http.StatusTooManyRequests:
		if retryAfter == 0 {
			return
		}
		set, args = `rests_until = ?`, []any{stamp(now.Add(min(time.Duration(retryAfter)*time.Second, hookHeldBack)))}
	default:
		rests := ""
		if over := hook.Failures + 1 - hookFailures; over >= 0 {
			rests = stamp(now.Add(min(hookRests<<min(over, 5), mostHookRests)))
		}
		set, args = `failures = failures + 1, rests_until = ?`, []any{rests}
	}
	// The address may have been entered anew meanwhile, of which this says nothing.
	_, _ = service.records().ExecContext(ctx, fmt.Sprintf(`UPDATE hook_addresses SET %s WHERE id = ? AND sealed = ?`, set), append(args, hook.ID, hook.Sealed)...)
}
