package messenger

import (
	"testing"
	"time"
)

// Someone of another server shows their name, and their work details only
// once their workspace lets other organizations see them.
func TestConnectProfile(t *testing.T) {
	_, b, atA, atB := twoServers(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	for _, at := range []string{atA, atB} {
		ok(t, callAt(t, at, admin, "ada@a.test", "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "team")
		ok(t, callAt(t, at, member, "mo@b.test", "team.info", nil), "team.info")
	}
	ok(t, callAt(t, atA, third, "tess@a.test", "team.info", nil), "third")
	channel := ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.create", map[string]string{"name": "partners"}), "create")["channel"].(map[string]any)["id"].(string)
	tess := ok(t, callAt(t, atA, third, "tess@a.test", "auth.test", nil), "who")["user_id"].(string)
	ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.invite", map[string]string{"channel": channel, "users": tess}), "invite Tess")
	ok(t, callAt(t, atA, third, "tess@a.test", "users.profile.set", map[string]string{"profile": `{"title":"Synthetic planner"}`}), "title")
	link := ok(t, callAt(t, atA, admin, "ada@a.test", "conversations.inviteShared", map[string]string{"channel": channel, "emails": "mo@b.test"}), "invite")["url"].(string)
	ok(t, callAt(t, atB, member, "mo@b.test", "conversations.acceptSharedInvite", map[string]string{"link": link}), "accept")
	tessOnB := ""
	for _, one := range ok(t, callAt(t, atB, member, "mo@b.test", "users.list", map[string]string{"include_external": "true"}), "users")["members"].([]any) {
		if person := one.(map[string]any); person["is_external"] == true && person["real_name"] == "Tess Third" {
			tessOnB = person["id"].(string)
		}
	}
	if tessOnB == "" {
		t.Fatal("Tess isn't known on B")
	}
	title := func() any {
		return ok(t, callAt(t, atB, member, "mo@b.test", "users.info", map[string]string{"user": tessOnB}), "info")["user"].(map[string]any)["profile"].(map[string]any)["title"]
	}
	if got := title(); got != "" {
		t.Fatalf("a title A doesn't let out: %v", got)
	}
	ok(t, callAt(t, atA, admin, "ada@a.test", "admin.settings.set", map[string]string{"settings": `{"slack_connect_profile":"standard"}`}), "standard")
	b.web.profiles.mu.Lock()
	b.web.profiles.when = map[int64]time.Time{}
	b.web.profiles.mu.Unlock()
	if got := title(); got != "Synthetic planner" {
		t.Fatalf("the title A lets out: %v", got)
	}
}
