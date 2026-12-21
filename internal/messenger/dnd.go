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
	api.Handle(dndInfoMethod, reading(w.dndInfo))
	api.Handle(dndTeamInfoMethod, reading(w.dndTeamInfo))
	api.Handle(dndSetSnoozeMethod, changing(w.dndSetSnooze))
	api.Handle(dndEndSnoozeMethod, changing(w.dndEndSnooze))
	api.Handle(dndEndDndMethod, changing(w.dndEndDnd))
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
func dndStatus(state dndState, mine bool) dndStatusWire {
	status := dndStatusWire{DNDEnabled: state.Enabled, NextDNDStartTS: unixOrZero(state.NextStart), NextDNDEndTS: unixOrZero(state.NextEnd),
		IsPaused: state.Paused, InScheduledPause: state.ScheduledPauseNow}
	if mine || state.Snoozed {
		status.SnoozeEnabled = &state.Snoozed
		if state.Snoozed {
			end, remaining, indefinite := state.SnoozeEnd.Unix(), int64(time.Until(state.SnoozeEnd).Seconds()), state.SnoozeEnd.Unix() >= pausedForGood
			status.SnoozeEndtime, status.SnoozeRemaining, status.SnoozeIsIndefinite = &end, &remaining, &indefinite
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
	return slackapi.Answer(dndStatus(w.dndOf(prefs), mine)), nil
}

func (w *web) dndTeamInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	users := map[string]map[string]any{}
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
		users[id] = slackapi.Fields(dndStatus(w.dndOf(prefs), person.PK == me.user.PK))
	}
	return slackapi.Answer(dndTeamInfoAnswer{Users: users}), nil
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
	own := realtime.Event(slackapi.Fields(dndUpdatedEventWire{Type: dndUpdatedEvent, User: me.user.ID, DNDStatus: dndStatus(state, true)}))
	own[selfKey], own[placesKey] = me.user.ID, places
	w.live.Send([]string{me.account.UserID}, own)
	theirs := realtime.Event(slackapi.Fields(dndUpdatedEventWire{Type: dndUpdatedUserEvent, User: me.user.ID, DNDStatus: dndStatus(state, false)}))
	theirs[placesKey] = places
	w.sendPersonToOrg(ctx, me, me.user.PK, theirs)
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
	return slackapi.Answer(dndSnoozeAnswer{SnoozeEnabled: true, SnoozeEndtime: end.Unix(), SnoozeRemaining: minutes * 60, IsPaused: state.Paused}), nil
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
		return slackapi.Answer(dndStatus(state, true)), nil
	}
	state, err := w.setDND(ctx, me, map[string]string{"snooze_endtime": ""})
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(dndStatus(state, true)), nil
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
