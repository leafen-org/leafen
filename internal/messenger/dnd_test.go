package messenger

import (
	"fmt"
	"testing"
	"time"
)

// Working hours pause notifications outside them, as Slack's default: on a
// weekday at noon they come, the pause starts at five and ends at nine the
// next morning; on a Sunday they are paused until Monday at nine; every day
// at noon on a Sunday they come; a resumed pause holds no more until it
// would have ended.
func TestDNDSchedule(t *testing.T) {
	seoul, err := time.LoadLocation("Asia/Seoul")
	if err != nil {
		t.Fatal(err)
	}
	at := func(day, hour, minute int) time.Time { return time.Date(2026, 12, day, hour, minute, 0, 0, seoul) }
	schedule := scheduleFrom(map[string]string{"tz": "Asia/Seoul"})
	none := time.Time{}
	// 2026-12-14 is a Monday.
	monday := dndAt(schedule, at(14, 12, 0), none, none)
	if monday.Paused || !monday.NextStart.Equal(at(14, 17, 0)) || !monday.NextEnd.Equal(at(15, 9, 0)) {
		t.Fatalf("a Monday noon: %+v", monday)
	}
	night := dndAt(schedule, at(14, 22, 0), none, none)
	if !night.Paused || !night.ScheduledPauseNow || !night.NextEnd.Equal(at(15, 9, 0)) {
		t.Fatalf("a Monday night: %+v", night)
	}
	sunday := dndAt(schedule, at(13, 14, 0), none, none)
	if !sunday.Paused || !sunday.NextEnd.Equal(at(14, 9, 0)) {
		t.Fatalf("a Sunday: %+v", sunday)
	}
	everyDay := scheduleFrom(map[string]string{"tz": "Asia/Seoul", "dnd_days": "every_day"})
	if state := dndAt(everyDay, at(13, 14, 0), none, none); state.Paused {
		t.Fatalf("every day, a Sunday noon: %+v", state)
	}
	resumed := dndAt(schedule, at(13, 14, 0), none, sunday.ScheduledPauseUntil)
	if resumed.Paused || !resumed.NextStart.Equal(at(14, 17, 0)) {
		t.Fatalf("resumed on a Sunday: %+v", resumed)
	}
	snoozed := dndAt(schedule, at(14, 12, 0), at(14, 12, 30), none)
	if !snoozed.Paused || !snoozed.Snoozed {
		t.Fatalf("snoozed: %+v", snoozed)
	}
	if state := dndAt(scheduleFrom(map[string]string{"dnd_enabled": "false"}), at(13, 14, 0), none, none); state.Paused || state.Enabled {
		t.Fatalf("no working hours: %+v", state)
	}
	// Hours that pause within a day (one to six at night) take
	// notifications from six to one the next night.
	short := scheduleFrom(map[string]string{"tz": "Asia/Seoul", "dnd_days": "every_day", "dnd_start_hour": "01:00", "dnd_end_hour": "06:00"})
	if state := dndAt(short, at(14, 3, 0), none, none); !state.Paused || !state.NextEnd.Equal(at(14, 6, 0)) {
		t.Fatalf("a short night: %+v", state)
	}
}

// A snooze pauses notifications and ends; resuming ends a scheduled pause;
// another person sees whether one is paused; prefs it can't read are
// refused.
func TestDNDMethods(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	id := ok(t, call(t, routes, member, "auth.test", nil), "auth.test")["user_id"].(string)
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	ok(t, call(t, routes, member, "users.prefs.set", map[string]string{"name": "dnd_enabled", "value": "false"}), "no working hours")
	if info := ok(t, call(t, routes, member, "dnd.info", nil), "info"); info["is_paused"] != false || info["snooze_enabled"] != false {
		t.Fatalf("before: %v", info)
	}
	ok(t, call(t, routes, member, "dnd.setSnooze", map[string]string{"num_minutes": "30"}), "snooze")
	if info := ok(t, call(t, routes, member, "dnd.info", nil), "info"); info["is_paused"] != true || info["snooze_enabled"] != true {
		t.Fatalf("snoozed: %v", info)
	}
	team := ok(t, call(t, routes, admin, "dnd.teamInfo", map[string]string{"users": id}), "teamInfo")["users"].(map[string]any)
	if team[id].(map[string]any)["is_paused"] != true {
		t.Fatalf("another sees: %v", team)
	}
	ok(t, call(t, routes, member, "dnd.endSnooze", nil), "end snooze")
	if got := ok(t, call(t, routes, member, "dnd.endSnooze", nil), "ending no snooze"); got["snooze_enabled"] != false || got["dnd_enabled"] == nil {
		t.Fatalf("ending no snooze: %v", got)
	}
	// Working hours that pause now, every day, in UTC: resuming ends it.
	now := time.Now().UTC()
	clock := func(at time.Time) string { return fmt.Sprintf("%02d:%02d", at.Hour(), at.Minute()) }
	for name, value := range map[string]string{"dnd_enabled": "true", "dnd_days": "every_day", "tz": "UTC",
		"dnd_start_hour": clock(now.Add(-time.Hour)), "dnd_end_hour": clock(now.Add(time.Hour))} {
		ok(t, call(t, routes, member, "users.prefs.set", map[string]string{"name": name, "value": value}), name)
	}
	if info := ok(t, call(t, routes, member, "dnd.info", nil), "info"); info["is_paused"] != true {
		t.Fatalf("in the scheduled pause: %v", info)
	}
	ok(t, call(t, routes, member, "dnd.endDnd", nil), "resume")
	if info := ok(t, call(t, routes, member, "dnd.info", nil), "info"); info["is_paused"] != false {
		t.Fatalf("resumed: %v", info)
	}
	for _, args := range []map[string]string{{"name": "tz", "value": "Mars/Base"}, {"name": "dnd_start_hour", "value": "25:00"}, {"name": "dnd_days", "value": "sometimes"}} {
		if got := call(t, routes, member, "users.prefs.set", args); got["error"] != "invalid_value" {
			t.Fatalf("%v: %v", args, got)
		}
	}
	if got := call(t, routes, member, "dnd.setSnooze", map[string]string{"num_minutes": "0"}); got["error"] != "invalid_num_minutes" {
		t.Fatalf("a snooze of nothing: %v", got)
	}
}
