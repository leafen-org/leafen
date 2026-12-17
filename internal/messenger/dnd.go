package messenger

import (
	"context"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Do Not Disturb, as Slack's Web API keeps it: a person's working hours
// (their prefs: dnd_enabled, dnd_days, dnd_start_hour, dnd_end_hour, in
// their tz) pause notifications outside them; a snooze pauses them for a
// while (dnd.setSnooze, dnd.endSnooze); dnd.endDnd resumes them until the
// scheduled pause would end; dnd.info and dnd.teamInfo say where one stands.
// Their windows hear dnd_updated, their workspace dnd_updated_user.
func (w *web) registerDND(api *slackapi.API) {
	api.Handle("dnd.info", reading(w.dndInfo))
	api.Handle("dnd.teamInfo", reading(w.dndTeamInfo))
	api.Handle("dnd.setSnooze", changing(w.dndSetSnooze))
	api.Handle("dnd.endSnooze", changing(w.dndEndSnooze))
	api.Handle("dnd.endDnd", changing(w.dndEndDnd))
}

// dndOf works out a person's Do Not Disturb now from their prefs.
func (w *web) dndOf(prefs map[string]string) dndState {
	return dndFromPrefs(prefs, w.now())
}

// dndFromPrefs works out a person's Do Not Disturb at a time from their
// prefs: their schedule, a snooze, a pause they resumed.
func dndFromPrefs(prefs map[string]string, now time.Time) dndState {
	unix := func(name string) time.Time {
		seconds, _ := strconv.ParseInt(prefs[name], 10, 64)
		return time.Unix(seconds, 0)
	}
	return dndAt(scheduleFrom(prefs), now, unix("snooze_endtime"), unix("dnd_resumed_until"))
}

// dndStatus writes a state as Slack's dnd.info does; mine adds the snooze.
func dndStatus(state dndState, mine bool) map[string]any {
	status := map[string]any{"dnd_enabled": state.Enabled, "next_dnd_start_ts": unixOrZero(state.NextStart),
		"next_dnd_end_ts": unixOrZero(state.NextEnd), "is_paused": state.Paused, "in_scheduled_pause": state.ScheduledPauseNow}
	if mine || state.Snoozed {
		status["snooze_enabled"] = state.Snoozed
		if state.Snoozed {
			status["snooze_endtime"] = state.SnoozeEnd.Unix()
			status["snooze_remaining"] = int64(time.Until(state.SnoozeEnd).Seconds())
			status["snooze_is_indefinite"] = state.SnoozeEnd.Unix() >= pausedForGood
		}
	}
	return status
}

func unixOrZero(at time.Time) int64 {
	if at.IsZero() {
		return 0
	}
	return at.Unix()
}

func (w *web) dndInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	who, mine := me.user.PK, true
	if id := arg(call, "user"); id != "" && id != me.user.ID {
		person, err := me.data.PersonByID(ctx, me.workspace, id)
		if err != nil {
			return nil, slackapi.Refuse("user_not_found")
		}
		// One a guest doesn't see is no one to them (guests_people.go).
		if seen, err := seesPerson(ctx, me, person.PK); err != nil {
			return nil, err
		} else if !seen {
			return nil, slackapi.Refuse("user_not_found")
		}
		who, mine = person.PK, false
	}
	prefs, err := me.data.Prefs(ctx, who)
	if err != nil {
		return nil, err
	}
	return slackapi.Result(dndStatus(w.dndOf(prefs), mine)), nil
}

func (w *web) dndTeamInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	users := map[string]any{}
	for _, id := range strings.Split(arg(call, "users"), ",") {
		if id = strings.TrimSpace(id); id == "" {
			continue
		}
		person, err := me.data.PersonByID(ctx, me.workspace, id)
		if err != nil {
			continue
		}
		if seen, err := seesPerson(ctx, me, person.PK); err != nil {
			return nil, err
		} else if !seen {
			continue
		}
		prefs, err := me.data.Prefs(ctx, person.PK)
		if err != nil {
			return nil, err
		}
		users[id] = dndStatus(w.dndOf(prefs), person.PK == me.user.PK)
	}
	return slackapi.Result{"users": users}, nil
}

// setDND keeps the given prefs (snooze_endtime, dnd_resumed_until; ""
// takes one away), tells the person's windows and their workspace, and
// answers the new state.
func (w *web) setDND(ctx context.Context, me caller, set map[string]string) (dndState, error) {
	err := me.data.Write(ctx, func(writer *store.Writer) error {
		if _, snoozed := set["snooze_endtime"]; snoozed {
			if err := writer.SnoozeOnItsOwn(me.user.PK); err != nil {
				return err
			}
		}
		for name, value := range set {
			if err := writer.SetPref(me.user.PK, name, value); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return dndState{}, err
	}
	return w.announceDND(ctx, me)
}

// announceDND tells a person's windows (dnd_updated) and their workspace
// (dnd_updated_user) where their Do Not Disturb stands.
func (w *web) announceDND(ctx context.Context, me caller) (dndState, error) {
	prefs, err := me.data.Prefs(ctx, me.user.PK)
	if err != nil {
		return dndState{}, err
	}
	state := w.dndOf(prefs)
	// Heard in every workspace the person is in; an app hears the person's
	// own by their token alone (selfKey).
	places := []string{}
	for _, place := range me.places() {
		places = append(places, place.ID)
	}
	w.live.Send([]string{me.account.UserID}, realtime.Event{"type": "dnd_updated", "user": me.user.ID, "dnd_status": dndStatus(state, true), selfKey: me.user.ID, placesKey: places})
	w.sendPersonToOrg(ctx, me, me.user.PK, realtime.Event{"type": "dnd_updated_user", "user": me.user.ID, "dnd_status": dndStatus(state, false), placesKey: places})
	return state, nil
}

func (w *web) dndSetSnooze(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	minutes, err := strconv.Atoi(arg(call, "num_minutes"))
	if err != nil || minutes < 1 || minutes > 60*24*366 {
		return nil, slackapi.Refuse("invalid_num_minutes")
	}
	end := w.now().Add(time.Duration(minutes) * time.Minute)
	state, err := w.setDND(ctx, me, map[string]string{"snooze_endtime": strconv.FormatInt(end.Unix(), 10)})
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"snooze_enabled": true, "snooze_endtime": end.Unix(), "snooze_remaining": minutes * 60,
		"snooze_is_indefinite": false, "is_paused": state.Paused}, nil
}

func (w *web) dndEndSnooze(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	prefs, err := me.data.Prefs(ctx, me.user.PK)
	if err != nil {
		return nil, err
	}
	// No snooze to end: Slack answers where Do Not Disturb stands.
	if state := w.dndOf(prefs); !state.Snoozed {
		return slackapi.Result(dndStatus(state, true)), nil
	}
	state, err := w.setDND(ctx, me, map[string]string{"snooze_endtime": ""})
	if err != nil {
		return nil, err
	}
	return slackapi.Result(dndStatus(state, true)), nil
}

// dndEndDnd resumes notifications now, as Slack's "알림 재개": a snooze
// ends, and a scheduled pause holds no more until it would have ended.
func (w *web) dndEndDnd(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	prefs, err := me.data.Prefs(ctx, me.user.PK)
	if err != nil {
		return nil, err
	}
	set := map[string]string{"snooze_endtime": ""}
	if state := w.dndOf(prefs); state.ScheduledPauseNow && !state.ScheduledPauseUntil.IsZero() {
		set["dnd_resumed_until"] = strconv.FormatInt(state.ScheduledPauseUntil.Unix(), 10)
	}
	if _, err := w.setDND(ctx, me, set); err != nil {
		return nil, err
	}
	return slackapi.Result{}, nil
}
