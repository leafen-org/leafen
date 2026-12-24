package messenger

import (
	"context"
	"strconv"
	"time"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Focus mode, the moon button: until a time (or until it is turned off)
// notifications are paused and every window of the person's goes quiet (the
// focus_until pref), and their status says so when they let it
// (auto_status_focus) and have none of their own. users.setFocus starts it or
// changes how long it lasts, users.endFocus ends it.
func (w *web) registerFocus(api *slackapi.API) {
	api.Handle(usersSetFocusMethod, changing(w.setFocus))
	api.Handle(usersEndFocusMethod, changing(w.endFocus))
}

// The statuses the messenger puts on by itself, by the names each person
// reads in their own language.
const (
	focusStatus      = "In focus mode"
	offHoursStatus   = "Outside working hours"
	focusEmoji       = ":telescope:"
	offHoursEmoji    = ":mantelpiece_clock:"
	prefFocusUntil   = "focus_until"
	prefFocusStatus  = "auto_status_focus"
	prefOffHours     = store.OffHoursPref
	focusMostMinutes = 60 * 24 * 366
)

func (w *web) setFocus(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	until := int64(pausedForGood)
	if given := arg(call, "num_minutes"); given != "" {
		minutes, err := strconv.Atoi(given)
		if err != nil || minutes < 0 || minutes > focusMostMinutes {
			return nil, slackapi.Refuse("invalid_num_minutes")
		}
		if minutes > 0 {
			until = w.now().Add(time.Duration(minutes) * time.Minute).Unix()
		}
	}
	prefs, err := me.data.Prefs(ctx, me.user.PK)
	if err != nil {
		return nil, err
	}
	self, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		return nil, err
	}
	text, canonical, emoji, _ := statusNow(self.Profile, w.now())
	says := prefs[prefFocusStatus] != "false" && (canonical == focusStatus || (text == "" && emoji == ""))
	if err := w.keepFocus(ctx, me, until, says, func(writer *store.Writer) error {
		if !says {
			if err := writer.SnoozeOnItsOwn(me.user.PK); err != nil {
				return err
			}
			return writer.SetPref(me.user.PK, "snooze_endtime", strconv.FormatInt(until, 10))
		}
		words, name, picture, ends := focusStatus, focusStatus, focusEmoji, until
		if ends == pausedForGood {
			ends = 0
		}
		if err := writer.EditProfile(me.user.PK, me.workspace.Org, store.ProfileEdit{StatusText: &words, StatusEmoji: &picture,
			StatusCanonical: &name, StatusExpires: &ends}, w.now()); err != nil {
			return err
		}
		_, err := writer.SnoozeWithStatus(me.user.PK, until)
		return err
	}); err != nil {
		return nil, err
	}
	return slackapi.Answer(focusAnswer{FocusUntil: until}), nil
}

func (w *web) endFocus(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	self, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		return nil, err
	}
	if err := w.keepFocus(ctx, me, 0, self.Profile.StatusCanonical == focusStatus, func(writer *store.Writer) error {
		if self.Profile.StatusCanonical == focusStatus {
			none, never := "", int64(0)
			if err := writer.EditProfile(me.user.PK, me.workspace.Org, store.ProfileEdit{StatusText: &none, StatusEmoji: &none,
				StatusCanonical: &none, StatusExpires: &never}, w.now()); err != nil {
				return err
			}
		}
		if err := writer.SnoozeOnItsOwn(me.user.PK); err != nil {
			return err
		}
		return writer.SetPref(me.user.PK, "snooze_endtime", "")
	}); err != nil {
		return nil, err
	}
	return slackapi.Result{}, nil
}

// keepFocus keeps until when a person focuses (0 for no longer) with what
// comes with it — their status set or cleared, when status says so —, and
// tells their windows and their workspace.
func (w *web) keepFocus(ctx context.Context, me caller, until int64, status bool, with func(*store.Writer) error) error {
	kept := ""
	if until != 0 {
		kept = strconv.FormatInt(until, 10)
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.SetPref(me.user.PK, prefFocusUntil, kept); err != nil {
			return err
		}
		return with(writer)
	}); err != nil {
		return err
	}
	w.live.Send([]string{me.account.UserID}, prefChanged(prefFocusUntil, kept))
	announce := w.announceUser
	if status {
		announce = w.announceStatus
	}
	if _, err := announce(ctx, me); err != nil {
		return err
	}
	_, err := w.announceDND(ctx, me)
	return err
}

// hoursOf is where a person stands by their working hours alone, now: a
// snooze, or notifications taken again outside them, changes nothing of it.
func (w *web) hoursOf(prefs map[string]string) dndState {
	return dndAt(scheduleFrom(prefs), w.now(), time.Time{}, time.Time{})
}

// offHoursLook is the longest a person who asked for the off-hours status
// goes unlooked at: their hours are worked out again at least so often.
const offHoursLook = time.Hour

// offHoursDue puts "outside working hours" on those who asked for it, as
// their hours end, until they begin again; a status of one's own stays.
// Each is looked at when their hours begin or end, as their preferences
// say (a change to them has them looked at at once), at least hourly.
func (w *web) offHoursDue(ctx context.Context) {
	data := w.service.Data()
	if data == nil {
		return
	}
	asked, err := data.OffHoursDue(ctx, w.now().Unix(), 200)
	if err != nil {
		return
	}
	for _, one := range asked {
		prefs, err := data.Prefs(ctx, one.User)
		if err != nil {
			continue
		}
		hours := w.hoursOf(prefs)
		next := w.now().Add(offHoursLook)
		if hours.ScheduledPauseNow && !hours.ScheduledPauseUntil.IsZero() && hours.ScheduledPauseUntil.Before(next) {
			next = hours.ScheduledPauseUntil
		} else if !hours.ScheduledPauseNow && !hours.NextStart.IsZero() && hours.NextStart.Before(next) {
			next = hours.NextStart
		}
		_ = data.Write(ctx, func(writer *store.Writer) error { return writer.OffHoursNext(one.User, next.Unix()) })
		w.offHoursOf(ctx, data, one, prefs)
	}
}

// offHoursChanged looks at once at the off-hours status of one whose hours,
// or whose asking for it, changed, in each organization of theirs: their
// hours beginning again, or their no longer asking, takes off the one the
// messenger put on, and their hours ending puts it on.
func (w *web) offHoursChanged(ctx context.Context, me caller) {
	prefs, err := me.data.Prefs(ctx, me.user.PK)
	if err != nil {
		return
	}
	workspaces, err := me.data.MemberOf(ctx, me.user.PK)
	if err != nil {
		return
	}
	seen := map[string]bool{}
	for _, workspace := range workspaces {
		if !seen[workspace.Org] {
			seen[workspace.Org] = true
			w.offHoursOf(ctx, me.data, store.StatusHolder{User: me.user.PK, Org: workspace.Org}, prefs)
		}
	}
}

// offHoursOf puts the off-hours status on one person in an organization as
// their hours end, while they ask for it and have no status of their own,
// and takes it off as their hours begin or as they stop asking — only the
// one the messenger put on.
func (w *web) offHoursOf(ctx context.Context, data *store.Store, one store.StatusHolder, prefs map[string]string) {
	people, err := data.PeopleByPK(ctx, store.Workspace{Org: one.Org}, []int64{one.User})
	if err != nil {
		return
	}
	person, ok := people[one.User]
	if !ok {
		return
	}
	asked := prefs[prefOffHours] == "true"
	// Outside their hours by the hours alone: notifications taken again
	// there, or a snooze, leave them outside them all the same.
	hours := w.hoursOf(prefs)
	outside := hours.ScheduledPauseNow
	text, canonical, emoji, _ := statusNow(person.Profile, w.now())
	switch {
	case canonical == offHoursStatus && emoji == offHoursEmoji && (!asked || !outside):
		none, never := "", int64(0)
		w.changeStatus(ctx, data, one.User, one.Org, store.ProfileEdit{StatusText: &none, StatusEmoji: &none, StatusCanonical: &none,
			StatusExpires: &never}, false, "")
	case asked && outside && !hours.ScheduledPauseUntil.IsZero() && text == "" && emoji == "":
		words, name, picture, ends := offHoursStatus, offHoursStatus, offHoursEmoji, hours.ScheduledPauseUntil.Unix()
		w.changeStatus(ctx, data, one.User, one.Org, store.ProfileEdit{StatusText: &words, StatusEmoji: &picture, StatusCanonical: &name,
			StatusExpires: &ends}, false, "")
	}
}
