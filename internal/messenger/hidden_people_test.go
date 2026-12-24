package messenger

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"leafen.org/leafen/internal/delivery"
)

// Someone one hides gives one no activity and no notice — mention or direct
// message — and one shown again does.
func TestHiddenPeople(t *testing.T) {
	routes, service := serverWith(t)
	service.notices.subscribed = func(context.Context, string) (bool, error) { return true, nil }
	service.UseDelivery(delivery.New(delivery.Config{Push: &http.Client{}}))
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	memberID := ok(t, call(t, routes, member, "auth.test", nil), "auth.test")["user_id"].(string)
	adminID := ok(t, call(t, routes, admin, "auth.test", nil), "auth.test")["user_id"].(string)
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	ok(t, call(t, routes, member, "users.prefs.set", map[string]string{"name": "dnd_enabled", "value": "false"}), "no working hours")
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": plans, "users": memberID}), "invite")
	feed := func() int {
		return len(ok(t, call(t, routes, member, "activity.feed", nil), "activity.feed")["items"].([]any))
	}
	before := feed()
	ok(t, call(t, routes, member, "users.prefs.set", map[string]string{"name": "hidden_users", "value": adminID}), "hide")
	named := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "hi <@" + memberID + ">"}), "post")["ts"].(string)
	talk := ok(t, call(t, routes, admin, "conversations.open", map[string]string{"users": memberID}), "open")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": talk, "text": "a word"}), "dm")
	if n := feed(); n != before {
		t.Fatalf("a hidden person's activity: %d", n)
	}
	ctx := context.Background()
	notices := waitFor(t, service, "messenger_mail_outbox", 2)
	goes := func() int {
		went := 0
		for _, notice := range notices {
			if _, goes, _ := service.pushOf(ctx, delivery.Queued{ID: strings.TrimSuffix(notice, ":anyway")}, time.Now()); goes {
				went++
			}
		}
		return went
	}
	if n := goes(); n != 0 {
		t.Fatalf("a hidden person's notices went: %d", n)
	}
	ok(t, call(t, routes, member, "users.prefs.set", map[string]string{"name": "hidden_users", "value": ""}), "unhide")
	if n := goes(); n != len(notices) {
		t.Fatalf("shown again, notices going: %d of %d", n, len(notices))
	}
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "again <@" + memberID + ">"}), "post")
	// And the channel, for what they wrote there meanwhile.
	if n := feed(); n != before+2 {
		t.Fatalf("shown again, its activity: %d (first at %s)", n, named)
	}
}
