package messenger

import (
	"strconv"
	"testing"
	"time"
)

// A status is set with how long it lasts and whether it pauses
// notifications, reads back in the suggestion's name, and goes by itself —
// with the pause it brought, not one the person chose; one that begins later
// is kept, changed, deleted, and put on as its time comes.
func TestStatuses(t *testing.T) {
	routes, service := serverWith(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	memberID := ok(t, call(t, routes, member, "auth.test", nil), "auth.test")["user_id"].(string)
	now := time.Now()
	methods := &web{service: service, live: service.live, people: newPeople(service, service.live), now: func() time.Time { return now }}
	profile := func() map[string]any {
		return ok(t, call(t, routes, admin, "users.profile.get", map[string]string{"user": memberID}), "get")["profile"].(map[string]any)
	}
	paused := func() any {
		return ok(t, call(t, routes, member, "dnd.info", nil), "dnd.info")["snooze_enabled"]
	}
	presets := ok(t, call(t, routes, member, "team.prefs.get", nil), "team.prefs.get")["prefs"].(map[string]any)["custom_status_presets"].([]any)
	if len(presets) != 5 || presets[0].([]any)[2] != "In a meeting" {
		t.Fatalf("the suggestions: %v", presets)
	}
	ends := strconv.FormatInt(now.Add(time.Hour).Unix(), 10)
	ok(t, call(t, routes, member, "users.profile.set", map[string]string{"pause_notifications": "true",
		"profile": `{"status_text":"미팅 중","status_text_canonical":"In a meeting","status_emoji":":spiral_calendar_pad:","status_expiration":` + ends + `}`}), "set")
	if got := profile(); got["status_text_canonical"] != "In a meeting" || got["status_expiration"] != float64(now.Add(time.Hour).Unix()) || paused() != true {
		t.Fatalf("the status set: %v, paused %v", got, paused())
	}
	now = now.Add(2 * time.Hour)
	methods.statusesDue(t.Context())
	if got := profile(); got["status_text"] != "" || got["status_emoji"] != "" || paused() != false {
		t.Fatalf("the status ran out: %v, paused %v", got, paused())
	}
	// Words alone get the plain emoji; a pause of one's own outlives a status.
	ok(t, call(t, routes, member, "dnd.setSnooze", map[string]string{"num_minutes": "600"}), "dnd.setSnooze")
	ok(t, call(t, routes, member, "users.profile.set", map[string]string{"profile": `{"status_text":"synthetic","status_emoji":""}`}), "set")
	if got := profile(); got["status_emoji"] != plainStatusEmoji {
		t.Fatalf("words alone: %v", got)
	}
	ok(t, call(t, routes, member, "users.profile.set", map[string]string{"profile": `{"status_text":"","status_emoji":""}`}), "clear")
	if paused() != true {
		t.Fatal("clearing a status ended a pause it didn't bring")
	}
	at := func(hours int) string {
		return strconv.FormatInt(time.Now().Add(time.Duration(hours)*time.Hour).Unix(), 10)
	}
	kept := ok(t, call(t, routes, member, "users.scheduledStatus.set", map[string]string{"status_text": "휴가 중", "status_text_canonical": "Vacationing",
		"status_emoji": ":palm_tree:", "start_ts": at(5), "end_ts": at(9), "pause_notifications": "true"}), "schedule")["scheduled_status"].(map[string]any)
	id := kept["id"].(string)
	ok(t, call(t, routes, member, "users.scheduledStatus.set", map[string]string{"id": id, "status_text": "synthetic trip", "status_emoji": ":palm_tree:",
		"start_ts": at(6), "end_ts": at(9)}), "change")
	for args, want := range map[[2]string]string{{at(-1), at(3)}: "time_in_past", {at(3), at(2)}: "invalid_time"} {
		if answer := call(t, routes, member, "users.scheduledStatus.set", map[string]string{"status_text": "x", "start_ts": args[0], "end_ts": args[1]}); answer["error"] != want {
			t.Fatalf("%v: %v, want %s", args, answer, want)
		}
	}
	if answer := call(t, routes, admin, "users.scheduledStatus.delete", map[string]string{"id": id}); answer["error"] != "status_not_found" {
		t.Fatalf("another's scheduled status: %v", answer)
	}
	listed := ok(t, call(t, routes, member, "users.scheduledStatus.list", nil), "list")["scheduled_statuses"].([]any)
	if len(listed) != 1 || listed[0].(map[string]any)["status_text"] != "synthetic trip" {
		t.Fatalf("the scheduled: %v", listed)
	}
	now = time.Now().Add(7 * time.Hour)
	methods.statusesDue(t.Context())
	if got := profile(); got["status_text"] != "synthetic trip" || got["status_emoji"] != ":palm_tree:" {
		t.Fatalf("its time came: %v", got)
	}
	if listed := ok(t, call(t, routes, member, "users.scheduledStatus.list", nil), "list")["scheduled_statuses"].([]any); len(listed) != 0 {
		t.Fatalf("still scheduled: %v", listed)
	}
	// Away by one's own word.
	ok(t, call(t, routes, member, "users.setPresence", map[string]string{"presence": "away"}), "users.setPresence")
	if mine := ok(t, call(t, routes, member, "users.getPresence", nil), "users.getPresence"); mine["presence"] != "away" || mine["manual_away"] != true {
		t.Fatalf("away: %v", mine)
	}
	if answer := call(t, routes, member, "users.setPresence", map[string]string{"presence": "gone"}); answer["error"] != "invalid_arguments" {
		t.Fatalf("a presence there is none of: %v", answer)
	}
	if _, has := ok(t, call(t, routes, member, "users.prefs.get", nil), "prefs")["prefs"].(map[string]any)["_away"]; has {
		t.Fatal("being away shows among the preferences")
	}
}

// Focus mode pauses notifications and says so while one has no status of
// their own, and ending it takes both away; outside working hours a person
// who asked for it says so until they begin again.
func TestFocus(t *testing.T) {
	routes, service := serverWith(t)
	const admin = "admin00000000001"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	status := func() any {
		return ok(t, call(t, routes, admin, "users.profile.get", nil), "get")["profile"].(map[string]any)["status_text_canonical"]
	}
	dnd := func() map[string]any { return ok(t, call(t, routes, admin, "dnd.info", nil), "dnd.info") }
	ok(t, call(t, routes, admin, "users.setFocus", nil), "users.setFocus")
	if status() != focusStatus || dnd()["snooze_enabled"] != true || dnd()["snooze_is_indefinite"] != true {
		t.Fatalf("focusing: %v, %v", status(), dnd())
	}
	ok(t, call(t, routes, admin, "users.setFocus", map[string]string{"num_minutes": "30"}), "for half an hour")
	if dnd()["snooze_is_indefinite"] != false {
		t.Fatalf("for half an hour: %v", dnd())
	}
	ok(t, call(t, routes, admin, "users.endFocus", nil), "users.endFocus")
	if status() != "" || dnd()["snooze_enabled"] != false {
		t.Fatalf("no longer: %v, %v", status(), dnd())
	}
	ok(t, call(t, routes, admin, "users.profile.set", map[string]string{"profile": `{"status_text":"synthetic","status_emoji":":bus:"}`}), "a status of one's own")
	ok(t, call(t, routes, admin, "users.setFocus", nil), "focusing with it")
	if got := ok(t, call(t, routes, admin, "users.profile.get", nil), "get")["profile"].(map[string]any); got["status_text"] != "synthetic" {
		t.Fatalf("one's own status stays: %v", got)
	}
	ok(t, call(t, routes, admin, "users.endFocus", nil), "users.endFocus")
	ok(t, call(t, routes, admin, "users.profile.set", map[string]string{"profile": `{"status_text":"","status_emoji":""}`}), "cleared")
	for name, value := range map[string]string{"tz": "UTC", "dnd_days": "every_day", prefOffHours: "true"} {
		ok(t, call(t, routes, admin, "users.prefs.set", map[string]string{"name": name, "value": value}), name)
	}
	// Asking for it looks at once by the clock of the test's run, which may
	// be outside the hours: what that put on goes, so the evening below
	// decides alone.
	ok(t, call(t, routes, admin, "users.profile.set", map[string]string{"profile": `{"status_text":"","status_emoji":""}`}), "as it began")
	// Half past eight in the evening, hours being nine to five.
	evening := time.Date(2026, 12, 14, 20, 30, 0, 0, time.UTC)
	methods := &web{service: service, live: service.live, people: newPeople(service, service.live), now: func() time.Time { return evening }}
	methods.offHoursDue(t.Context())
	data := service.Data()
	workspaces, err := data.Workspaces(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	person, err := data.PersonByID(t.Context(), workspaces[0], ok(t, call(t, routes, admin, "auth.test", nil), "auth.test")["user_id"].(string))
	if err != nil || person.Profile.StatusCanonical != offHoursStatus || person.Profile.StatusExpires != time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC).Unix() {
		t.Fatalf("outside working hours: %+v, %v", person.Profile, err)
	}
	// Until their hours begin, nobody is looked at again: the status they
	// cleared stays cleared.
	ok(t, call(t, routes, admin, "users.profile.set", map[string]string{"profile": `{"status_text":"","status_emoji":""}`}), "cleared again")
	evening = evening.Add(time.Minute)
	if due, err := data.OffHoursDue(t.Context(), evening.Unix(), 10); err != nil || len(due) != 0 {
		t.Fatalf("looked at again within the evening: %v, %v", due, err)
	}
	// The next evening, it is put on again.
	evening = time.Date(2026, 12, 15, 17, 30, 0, 0, time.UTC)
	methods.offHoursDue(t.Context())
	if person, err = data.PersonByID(t.Context(), workspaces[0], person.ID); err != nil || person.Profile.StatusCanonical != offHoursStatus {
		t.Fatalf("the next evening: %+v, %v", person.Profile, err)
	}
}
