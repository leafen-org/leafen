package messenger

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"leafen.org/leafen/internal/delivery"
)

// outboxIDs are the notices waiting in one of the messenger's outboxes.
func outboxIDs(t *testing.T, service *Service, table string) []string {
	t.Helper()
	rows, err := service.Data().DB().Query(`SELECT notification_id FROM ` + table + ` ORDER BY notification_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	return ids
}

// waitFor waits a little for notices to be queued after a write.
func waitFor(t *testing.T, service *Service, table string, count int) []string {
	t.Helper()
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if ids := outboxIDs(t, service, table); len(ids) >= count {
			return ids
		}
	}
	t.Fatalf("%s: %v, wanted %d", table, outboxIDs(t, service, table), count)
	return nil
}

// A message that calls on someone queues a push at once and a mail for
// later; as it falls due it reads as the conversation shows it, and doesn't
// go once read, while paused — unless sent anyway — or where the person
// hears of nothing.
func TestNotices(t *testing.T) {
	routes, service := serverWith(t)
	service.notices.subscribed = func(context.Context, string) (bool, error) { return true, nil }
	service.UseDelivery(delivery.New(delivery.Config{Push: &http.Client{}}))
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	id := ok(t, call(t, routes, member, "auth.test", nil), "auth.test")["user_id"].(string)
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	ok(t, call(t, routes, member, "users.prefs.set", map[string]string{"name": "dnd_enabled", "value": "false"}), "no working hours")
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": plans, "users": id}), "invite")
	before := len(outboxIDs(t, service, "messenger_push_outbox"))
	ts := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "hi <@" + id + "> see <https://example.com|this>"}), "post")["ts"].(string)
	pushes := waitFor(t, service, "messenger_push_outbox", before+1)
	notice := pushes[len(pushes)-1]
	if !strings.HasSuffix(notice, strings.ReplaceAll(ts, ".", "")) {
		t.Fatalf("the notice %s of %s", notice, ts)
	}
	if mails := outboxIDs(t, service, "messenger_mail_outbox"); len(mails) == 0 || mails[len(mails)-1] != notice {
		t.Fatalf("the mail: %v", mails)
	}
	ctx := context.Background()
	push, goes, err := service.pushOf(ctx, delivery.Queued{ID: notice}, time.Now())
	if err != nil || !goes || push.Title != "#plans" || push.Body != "Ada Admin: hi @Mo Member see this" || !strings.Contains(push.URL, "/messenger/archives/"+plans+"/p") {
		t.Fatalf("the push: %+v %v %v", push, goes, err)
	}
	// One with no device yet is asked again at the next message: the
	// computer app that joins in between hears of it.
	reached := false
	service.notices.subscribed = func(context.Context, string) (bool, error) { return reached, nil }
	const third = "third00000000003"
	thirdID := ok(t, call(t, routes, third, "auth.test", nil), "auth.test")["user_id"].(string)
	ok(t, call(t, routes, third, "team.info", nil), "team.info")
	ok(t, call(t, routes, third, "users.prefs.set", map[string]string{"name": "dnd_enabled", "value": "false"}), "no working hours")
	direct := ok(t, call(t, routes, admin, "conversations.open", map[string]string{"users": thirdID}), "open")["channel"].(map[string]any)["id"].(string)
	before, mails := len(outboxIDs(t, service, "messenger_push_outbox")), len(outboxIDs(t, service, "messenger_mail_outbox"))
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": direct, "text": "before a device"}), "post")
	waitFor(t, service, "messenger_mail_outbox", mails+1)
	if got := len(outboxIDs(t, service, "messenger_push_outbox")); got != before {
		t.Fatalf("a push for one with no device: %d, not %d", got, before)
	}
	reached = true
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": direct, "text": "with a device"}), "post")
	waitFor(t, service, "messenger_push_outbox", before+1)
	service.notices.subscribed = func(context.Context, string) (bool, error) { return true, nil }
	// Paused, it doesn't go; read, it doesn't either.
	ok(t, call(t, routes, member, "dnd.setSnooze", map[string]string{"num_minutes": "30"}), "snooze")
	if _, goes, _ := service.pushOf(ctx, delivery.Queued{ID: notice}, time.Now()); goes {
		t.Fatal("a paused person's notice went")
	}
	ok(t, call(t, routes, member, "dnd.endSnooze", nil), "end snooze")
	ok(t, call(t, routes, member, "conversations.mark", map[string]string{"channel": plans, "ts": ts}), "read")
	if _, goes, _ := service.pushOf(ctx, delivery.Queued{ID: notice}, time.Now()); goes {
		t.Fatal("a read notice went")
	}
	// A direct message to someone paused goes when its sender sends it anyway.
	ok(t, call(t, routes, member, "dnd.setSnooze", map[string]string{"num_minutes": "30"}), "snooze")
	talk := ok(t, call(t, routes, admin, "conversations.open", map[string]string{"users": id}), "open")["channel"].(map[string]any)["id"].(string)
	count := len(outboxIDs(t, service, "messenger_push_outbox"))
	word := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": talk, "text": "are you there"}), "dm")["ts"].(string)
	plainNotice := waitFor(t, service, "messenger_push_outbox", count+1)
	ok(t, call(t, routes, admin, "chat.notifyAnyway", map[string]string{"channel": talk, "ts": word}), "notify anyway")
	ids := outboxIDs(t, service, "messenger_push_outbox")
	anyway := ""
	for _, one := range ids {
		if strings.HasSuffix(one, ":anyway") {
			anyway = one
		}
	}
	if anyway == "" {
		t.Fatalf("no notice sent anyway: %v (then %v)", ids, plainNotice)
	}
	if _, goes, _ := service.pushOf(ctx, delivery.Queued{ID: strings.TrimSuffix(anyway, ":anyway")}, time.Now()); goes {
		t.Fatal("the plain notice went while paused")
	}
	// A VIP is heard of while paused, once the person lets them always.
	adminID := ok(t, call(t, routes, admin, "auth.test", nil), "auth.test")["user_id"].(string)
	ok(t, call(t, routes, member, "users.prefs.set", map[string]string{"name": "vip_users", "value": adminID}), "a VIP")
	if _, goes, _ := service.pushOf(ctx, delivery.Queued{ID: strings.TrimSuffix(anyway, ":anyway")}, time.Now()); goes {
		t.Fatal("a VIP's notice went while paused, not let always")
	}
	ok(t, call(t, routes, member, "users.prefs.set", map[string]string{"name": "vip_always", "value": "true"}), "VIPs always")
	if _, goes, _ := service.pushOf(ctx, delivery.Queued{ID: strings.TrimSuffix(anyway, ":anyway")}, time.Now()); !goes {
		t.Fatal("a VIP's notice didn't go while paused")
	}
	ok(t, call(t, routes, member, "users.prefs.set", map[string]string{"name": "vip_users", "value": ""}), "no VIPs")
	if got := call(t, routes, member, "users.prefs.set", map[string]string{"name": "vip_users", "value": "nobody here"}); got["error"] != "invalid_value" {
		t.Fatalf("a VIP list of no IDs: %v", got)
	}
	// Where a conversation opens: one of three.
	ok(t, call(t, routes, member, "users.prefs.set", map[string]string{"name": "read_start", "value": "newest_keep"}), "read start")
	if got := call(t, routes, member, "users.prefs.set", map[string]string{"name": "read_start", "value": "oldest"}); got["error"] != "invalid_value" {
		t.Fatalf("a read start of no kind: %v", got)
	}
	// The rail's tabs: any of its own, once each, 홈 among them.
	ok(t, call(t, routes, member, "users.prefs.set", map[string]string{"name": "nav_tabs", "value": "home,files,dms"}), "rail tabs")
	for _, bad := range []string{"files,dms", "home,home", "home,canvas"} {
		if got := call(t, routes, member, "users.prefs.set", map[string]string{"name": "nav_tabs", "value": bad}); got["error"] != "invalid_value" {
			t.Fatalf("rail tabs %q: %v", bad, got)
		}
	}
	push, goes, err = service.pushOf(ctx, delivery.Queued{ID: anyway}, time.Now())
	if err != nil || !goes || push.Title != "Ada Admin" || push.Body != "are you there" {
		t.Fatalf("sent anyway: %+v %v %v", push, goes, err)
	}
	if got := call(t, routes, member, "chat.notifyAnyway", map[string]string{"channel": talk, "ts": word}); got["error"] != "cant_notify" {
		t.Fatalf("another's message sent anyway: %v", got)
	}
	// Hearing of nothing there, no notice goes.
	ok(t, call(t, routes, member, "dnd.endSnooze", nil), "end snooze")
	ok(t, call(t, routes, member, "users.prefs.setNotifications", map[string]string{"channel_id": talk, "name": "desktop", "value": "nothing"}), "nothing")
	if _, goes, _ := service.pushOf(ctx, delivery.Queued{ID: strings.TrimSuffix(anyway, ":anyway")}, time.Now()); goes {
		t.Fatal("a notice went where the person hears of nothing")
	}
}

// What a message notifies people of is kept with the message: a server that
// stopped before it was spread spreads it as it starts again, once. Those
// who hear of every post get a push by an outbox of their own, and only who
// has a device for it.
func TestNoticesKeptWithTheirMessages(t *testing.T) {
	routes, service := serverWith(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	general := ""
	for _, who := range []string{member, third} {
		ok(t, call(t, routes, who, "team.info", nil), "team.info")
	}
	for _, one := range ok(t, call(t, routes, admin, "conversations.list", nil), "list")["channels"].([]any) {
		if channel := one.(map[string]any); channel["is_general"] == true {
			general = channel["id"].(string)
		}
	}
	mentioned := ok(t, call(t, routes, member, "auth.test", nil), "auth.test")["user_id"].(string)
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": general, "text": "hi <@" + mentioned + ">"}), "post")
	waiting, err := service.Data().Spreads(t.Context(), 100)
	if err != nil || len(waiting) == 0 || len(waiting[len(waiting)-1].Called) != 1 || !waiting[len(waiting)-1].Everyone {
		t.Fatalf("kept with the message: %+v, %v", waiting, err)
	}
	// The server starts its delivery: what waited goes out.
	service.notices.subscribed = func(_ context.Context, account string) (bool, error) { return account != admin, nil }
	service.UseDelivery(delivery.New(delivery.Config{Push: &http.Client{}}))
	waitFor(t, service, "messenger_push_outbox", 2)
	posts := waitFor(t, service, "messenger_post_outbox", 2)
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if waiting, _ = service.Data().Spreads(t.Context(), 100); len(waiting) == 0 {
			break
		}
	}
	if len(waiting) != 0 {
		t.Fatalf("still waiting: %+v", waiting)
	}
	// Each queues one item for the person's computers and one for their
	// phones ("m:"), due as they say.
	if pushes := outboxIDs(t, service, "messenger_push_outbox"); len(pushes) != 2 || len(posts) != 2 || pushes[1] == posts[1] ||
		!strings.HasPrefix(pushes[0], phoneNotice+":") {
		t.Fatalf("called on: %v, hearing of every post: %v", pushes, posts)
	}
}
