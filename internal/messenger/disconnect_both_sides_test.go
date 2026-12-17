package messenger

import (
	"testing"
)

// Disconnecting another server's organization ends it for both, as Slack's:
// the other side lists it as disconnected too, its copy of the channel is
// archived by the organization that cut it, by name, and is frozen — never
// unarchived there —, and a new invitation connects both again.
func TestDisconnectEndsItForBoth(t *testing.T) {
	s := newSharing(t, "cut-both")
	s.share()
	s.post("Synthetic before")
	statusOn := func(at, email string) any {
		t.Helper()
		teams := ok(t, callAt(t, at, lineAdmin, email, "team.externalTeams.list", nil), "teams")["organizations"].([]any)
		if len(teams) != 1 {
			t.Fatalf("teams at %s: %v", at, teams)
		}
		return teams[0].(map[string]any)["connection_status"]
	}
	team := ok(t, callAt(t, s.atA, lineAdmin, "ada@a.test", "team.externalTeams.list", nil), "teams")["organizations"].([]any)[0].(map[string]any)["team_id"].(string)
	s.onA("team.externalTeams.disconnect", map[string]string{"target_team": team})
	eventually(t, "B knows it was cut", func() bool { return statusOn(s.atB, "ada@a.test") == "DISCONNECTED" })
	info := s.onB("conversations.info", map[string]string{"channel": s.channel})["channel"].(map[string]any)
	if info["is_archived"] != true || info["is_frozen"] != true || info["is_ext_shared"] == true {
		t.Fatalf("B's copy: %v", info)
	}
	line := s.onB("conversations.history", map[string]string{"channel": s.channel, "limit": "1"})["messages"].([]any)[0].(map[string]any)
	if line["subtype"] != "channel_archive" || line["username"] == nil || line["username"] == "" || line["frozen"] != "1" {
		t.Fatalf("the line of its archiving: %v", line)
	}
	if got := s.refusedOnB("conversations.unarchive", map[string]string{"channel": s.channel}); got != "channel_frozen" {
		t.Fatalf("B unarchiving its copy: %v", got)
	}
	// A new invitation connects both again.
	again := s.onA("conversations.create", map[string]string{"name": "cut-again"})["channel"].(map[string]any)["id"].(string)
	link := s.onA("conversations.inviteShared", map[string]string{"channel": again, "emails": "mo@b.test", "external_limited": "false"})["url"].(string)
	s.onB("conversations.acceptSharedInvite", map[string]string{"link": link})
	if got := statusOn(s.atA, "ada@a.test"); got != "CONNECTED" {
		t.Fatalf("A after a new invitation: %v", got)
	}
	if got := statusOn(s.atB, "ada@a.test"); got != "CONNECTED" {
		t.Fatalf("B after a new invitation: %v", got)
	}
}
