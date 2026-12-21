package messenger

import (
	"testing"
	"time"
)

// Frontline access, as Slack's: refused while the organization doesn't
// manage it; on, its administrators pause and resume frontline members'
// alone, the others said with why; one paused is refused every call and a
// live line, gets no notice, and is in again once resumed.
func TestFrontlineAccess(t *testing.T) {
	routes, service, ids := listServer(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	pause := func(who, method, users string) map[string]any {
		return call(t, routes, who, method, map[string]string{"user_ids": users, "reason": "off shift"})
	}
	if got := pause(admin, "admin.users.access.pause", ids[member]); got["error"] != "feature_not_enabled" {
		t.Fatalf("pausing before it is on: %v", got)
	}
	if got := call(t, routes, member, "admin.frontline.set", map[string]string{"enabled": "true"}); got["error"] != "not_an_admin" {
		t.Fatalf("a member turned it on: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.frontline.set", map[string]string{"enabled": "true"}), "turn it on")
	if got := pause(admin, "admin.users.access.pause", ids[member]); got["error"] != "failed_for_all_users" || len(got["invalid_users"].([]any)) != 1 {
		t.Fatalf("pausing a regular member: %v", got)
	}
	if got := call(t, routes, admin, "admin.users.setFrontline", map[string]string{"user_id": ids[admin], "frontline": "true"}); got["error"] != "cannot_be_changed" {
		t.Fatalf("an owner made a frontline member: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.users.setFrontline", map[string]string{"user_id": ids[member], "frontline": "true"}), "mark them")
	channel := channelOf(t, routes, admin, "plans")
	// A frontline member joins no channel; an administrator adds them.
	if got := call(t, routes, member, "conversations.join", map[string]string{"channel": channel}); got["error"] != "user_is_restricted" {
		t.Fatalf("a frontline member joined: %v", got)
	}
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": channel, "users": ids[member]}), "add them")

	some := pause(admin, "admin.users.access.pause", ids[member]+","+ids[third])
	invalid, _ := some["invalid_users"].([]any)
	if some["error"] != "failed_for_some_users" || len(invalid) != 1 || invalid[0].(map[string]any)["user_id"] != ids[third] ||
		invalid[0].(map[string]any)["reason"] != "user_not_frontline_member" {
		t.Fatalf("pausing one who is and one who isn't: %v", some)
	}
	for _, method := range []string{"conversations.list", "rtm.connect", "client.counts", "chat.postMessage"} {
		if got := call(t, routes, member, method, map[string]string{"channel": channel, "text": "hi"}); got["error"] != "access_paused" {
			t.Fatalf("%s while paused: %v", method, got)
		}
	}
	ok(t, call(t, routes, third, "conversations.list", nil), "the other goes on")
	paused := func() any {
		for _, one := range ok(t, call(t, routes, admin, "admin.users.list", nil), "list")["users"].([]any) {
			if user := one.(map[string]any); user["id"] == ids[member] {
				return user["access_paused_ts"]
			}
		}
		return nil
	}
	first := paused()
	if first == 0.0 || first == nil {
		t.Fatalf("not shown paused: %v", first)
	}
	// Paused again, the first time stays.
	service.web.now = func() time.Time { return time.Now().Add(time.Hour) }
	if got := pause(admin, "admin.users.access.pause", ids[member]); got["ok"] != true || paused() != first {
		t.Fatalf("pausing twice: %v %v", got, paused())
	}
	people, err := service.Data().AccessPaused(t.Context(), workspaceOrg(t, service), memberPK(t, service, ids[member]))
	if err != nil || !people {
		t.Fatalf("paused in the store: %v %v", people, err)
	}
	if got := pause(admin, "admin.users.access.resume", ids[member]); got["ok"] != true {
		t.Fatalf("resume: %v", got)
	}
	ok(t, call(t, routes, member, "conversations.list", nil), "in again")
	if got := pause(admin, "admin.users.access.resume", ids[member]); got["ok"] != true {
		t.Fatalf("resume twice: %v", got)
	}
	// Off, no one is kept out.
	ok(t, pause(admin, "admin.users.access.pause", ids[member]), "pause again")
	ok(t, call(t, routes, admin, "admin.frontline.set", map[string]string{"enabled": "false"}), "turn it off")
	ok(t, call(t, routes, member, "conversations.list", nil), "in once it is off")
}

func workspaceOrg(t *testing.T, service *Service) string {
	t.Helper()
	all, err := service.Data().Workspaces(t.Context())
	if err != nil || len(all) == 0 {
		t.Fatal("no workspace", err)
	}
	return all[0].Org
}

func memberPK(t *testing.T, service *Service, id string) int64 {
	t.Helper()
	all, err := service.Data().Workspaces(t.Context())
	if err != nil || len(all) == 0 {
		t.Fatal("no workspace", err)
	}
	person, err := service.Data().PersonByID(t.Context(), all[0], id)
	if err != nil {
		t.Fatal(err)
	}
	return person.PK
}
