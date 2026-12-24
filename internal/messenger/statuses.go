package messenger

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Statuses: one set now goes through users.profile.set, with
// pause_notifications pausing the person's notifications as long as it lasts;
// one that begins later is kept (users.scheduledStatus.set, .list, .delete —
// the Web API has no method for it) and put on as its time comes; one that ran
// out is taken off, and either way the workspace hears it (user_change).
// team.prefs.get answers the statuses a workspace suggests
// (custom_status_presets).
func (w *web) registerStatuses(api *slackapi.API) {
	api.Handle(usersScheduledStatusSetMethod, changing(w.scheduledStatusSet))
	api.Handle(usersScheduledStatusListMethod, reading(w.scheduledStatusList))
	api.Handle(usersScheduledStatusDeleteMethod, changing(w.scheduledStatusDelete))
	api.Handle(teamPrefsGetMethod, reading(w.teamPrefsGet))
	api.Handle("admin.customize.set", changing(w.customizeSet))
}

// statusPresets are the statuses a new workspace suggests: the emoji, the
// words, the words it is called by (status_text_canonical), by which each
// person reads it in their own language, and how long it lasts.
var statusPresets = [][4]string{
	{":date:", "Meeting now", "Meeting now", "one_hour"},
	{":car:", "On the way", "On the way", "thirty_minutes"},
	{":house:", "Working from home", "Working from home", "all_day"},
	{":beach_with_umbrella:", "On vacation", "On vacation", "no_expiration"},
	{":pill:", "Sick day", "Sick day", "all_day"},
}

// earlierStatusPresets are those of a workspace made before (FirstLists).
var earlierStatusPresets = [][4]string{
	{":spiral_calendar_pad:", "In a meeting", "In a meeting", "one_hour"},
	{":bus:", "Commuting", "Commuting", "thirty_minutes"},
	{":face_with_thermometer:", "Out sick", "Out sick", "all_day"},
	{":palm_tree:", "Vacationing", "Vacationing", "no_expiration"},
	{":house_with_garden:", "Working remotely", "Working remotely", "all_day"},
}

// plainStatusEmoji is the emoji of a status given words only.
const plainStatusEmoji = ":speech_balloon:"

// pausedForGood is the end of a pause that lasts until it is ended.
const pausedForGood = 253370764800

// canonicalStatus is the suggestion a status says it was taken from, "" for
// one that isn't a suggestion.
func canonicalStatus(name string) string {
	for _, preset := range slices.Concat(statusPresets, earlierStatusPresets) {
		if preset[2] == name {
			return name
		}
	}
	if name == focusStatus || name == offHoursStatus || name == huddleStatusWords {
		return name
	}
	return ""
}

func scheduledStatusObject(status store.ScheduledStatus) scheduledStatusWire {
	return scheduledStatusWire{ID: status.ID, StatusText: status.Text, StatusTextCanonical: status.Canonical,
		StatusEmoji: status.Emoji, StartTS: status.Start, EndTS: status.End, PauseNotifications: status.Pause}
}

func (w *web) scheduledStatusSet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	status := store.ScheduledStatus{ID: arg(call, "id"), Org: me.workspace.Org, User: me.user.PK, Text: arg(call, "status_text"),
		Canonical: canonicalStatus(arg(call, "status_text_canonical")), Emoji: arg(call, "status_emoji"), Pause: flag(call, "pause_notifications")}
	status.Start, _ = strconv.ParseInt(arg(call, "start_ts"), 10, 64)
	status.End, _ = strconv.ParseInt(arg(call, "end_ts"), 10, 64)
	switch {
	case status.Text == "" && status.Emoji == "":
		return nil, slackapi.Refuse("no_text")
	case utf8.RuneCountInString(status.Text) > profileLimits["status_text"]:
		return nil, slackapi.Refuse("too_long")
	case status.Emoji != "" && !emojiName.MatchString(status.Emoji):
		return nil, slackapi.Refuse("invalid_emoji")
	case status.Start <= w.now().Unix():
		return nil, slackapi.Refuse("time_in_past")
	case status.End <= status.Start:
		return nil, slackapi.Refuse("invalid_time")
	}
	if status.Emoji == "" {
		status.Emoji = plainStatusEmoji
	}
	if status.ID == "" {
		if status.ID, err = statusID(); err != nil {
			return nil, err
		}
	} else if found, err := w.scheduledStatus(ctx, me, status.ID); err != nil || !found {
		return nil, errors.Join(err, slackapi.Refuse("status_not_found"))
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.KeepScheduledStatus(status, w.now()) }); err != nil {
		return nil, err
	}
	return slackapi.Answer(scheduledStatusAnswer{ScheduledStatus: scheduledStatusObject(status)}), nil
}

// scheduledStatus says whether a scheduled status is one of the caller's.
func (w *web) scheduledStatus(ctx context.Context, me caller, id string) (bool, error) {
	all, err := me.data.ScheduledStatuses(ctx, me.user.PK, me.workspace.Org)
	if err != nil {
		return false, err
	}
	for _, one := range all {
		if one.ID == id {
			return true, nil
		}
	}
	return false, nil
}

func (w *web) scheduledStatusList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	all, err := me.data.ScheduledStatuses(ctx, me.user.PK, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	list := make([]scheduledStatusWire, 0, len(all))
	for _, one := range all {
		list = append(list, scheduledStatusObject(one))
	}
	return slackapi.Answer(scheduledStatusesAnswer{ScheduledStatuses: list}), nil
}

func (w *web) scheduledStatusDelete(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error { return writer.DropScheduledStatus(me.user.PK, arg(call, "id")) })
	if errors.Is(err, store.ErrNotFound) {
		return nil, slackapi.Refuse("status_not_found")
	}
	return slackapi.Result{}, err
}

// statusID is a scheduled status's ID: Ss and thirteen letters and digits.
func statusID() (string, error) {
	made, err := todoID()
	return "Ss" + strings.TrimPrefix(made, "Td"), err
}

// fillStatus completes a status being set: words alone get the plain emoji;
// taking both away takes its end too.
func fillStatus(edit *store.ProfileEdit) {
	if edit.StatusText == nil && edit.StatusEmoji == nil {
		return
	}
	text, emoji := "", ""
	if edit.StatusText != nil {
		text = *edit.StatusText
	}
	if edit.StatusEmoji != nil {
		emoji = *edit.StatusEmoji
	}
	if edit.StatusCanonical == nil {
		none := ""
		edit.StatusCanonical = &none
	}
	if text == "" && emoji == "" && edit.StatusText != nil && edit.StatusEmoji != nil {
		var never int64
		edit.StatusExpires = &never
	} else if text != "" && edit.StatusEmoji != nil && emoji == "" {
		plain := plainStatusEmoji
		edit.StatusEmoji = &plain
	}
}

// pauseWithStatus pauses notifications as long as the status being set
// lasts, or ends the pause the one before it brought.
func pauseWithStatus(writer *store.Writer, user int64, edit store.ProfileEdit, pause bool) (bool, error) {
	if edit.StatusText == nil && edit.StatusEmoji == nil {
		return false, nil
	}
	if !pause || (edit.StatusText != nil && *edit.StatusText == "" && edit.StatusEmoji != nil && *edit.StatusEmoji == "") {
		return writer.SnoozeWithStatus(user, 0)
	}
	until := int64(pausedForGood)
	if edit.StatusExpires != nil && *edit.StatusExpires > 0 {
		until = *edit.StatusExpires
	}
	return writer.SnoozeWithStatus(user, until)
}

// statusesDue puts on the scheduled statuses whose time has come and takes
// off those that ran out, telling the workspaces of each person.
func (w *web) statusesDue(ctx context.Context) {
	data := w.service.Data()
	if data == nil {
		return
	}
	defer w.offHoursDue(ctx)
	now := w.now()
	over, err := data.StatusesOver(ctx, now)
	if err != nil {
		return
	}
	none, never := "", int64(0)
	for _, one := range over {
		w.changeStatus(ctx, data, one.User, one.Org, store.ProfileEdit{StatusText: &none, StatusEmoji: &none, StatusCanonical: &none, StatusExpires: &never}, false, "")
	}
	begin, err := data.StatusesToBegin(ctx, now)
	if err != nil {
		return
	}
	for _, one := range begin {
		edit := store.ProfileEdit{StatusText: &one.Text, StatusEmoji: &one.Emoji, StatusCanonical: &one.Canonical, StatusExpires: &one.End}
		if one.End <= now.Unix() {
			// Its whole time passed while the server was off.
			edit = store.ProfileEdit{}
		}
		w.changeStatus(ctx, data, one.User, one.Org, edit, one.Pause, one.ID)
	}
}

// changeStatus changes a person's status for them, dropping the scheduled
// one it was (id), and tells their workspaces.
func (w *web) changeStatus(ctx context.Context, data *store.Store, user int64, org string, edit store.ProfileEdit, pause bool, id string) {
	paused := false
	err := data.Write(ctx, func(writer *store.Writer) error {
		if id != "" {
			if err := writer.DropScheduledStatus(user, id); err != nil {
				return err
			}
		}
		if edit.StatusText == nil {
			return nil
		}
		if err := writer.EditProfile(user, org, edit, w.now()); err != nil {
			return err
		}
		var err error
		paused, err = pauseWithStatus(writer, user, edit, pause)
		return err
	})
	if err != nil || edit.StatusText == nil {
		return
	}
	accounts, err := data.AccountsOf(ctx, []int64{user})
	if err != nil {
		return
	}
	workspaces, err := data.MemberOf(ctx, user)
	if err != nil {
		return
	}
	for _, workspace := range workspaces {
		if workspace.Org != org {
			continue
		}
		people, err := data.PeopleByPK(ctx, workspace, []int64{user})
		if err != nil {
			return
		}
		me := caller{data: data, account: account.Identity{UserID: accounts[user]}, user: store.User{PK: user, ID: people[user].ID}, workspace: workspace}
		_, _ = w.announceStatus(ctx, me)
		if paused {
			_, _ = w.announceDND(ctx, me)
		}
	}
}

// statusNow is a profile's status, gone once it ran out.
func statusNow(profile store.Profile, now time.Time) (text, canonical, emoji string, expires int64) {
	if profile.StatusExpires > 0 && profile.StatusExpires <= now.Unix() {
		return "", "", "", 0
	}
	return profile.StatusText, profile.StatusCanonical, profile.StatusEmoji, profile.StatusExpires
}
