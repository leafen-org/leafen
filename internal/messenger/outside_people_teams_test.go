package messenger

import (
	"testing"
)

// Someone of another server met in a shared channel is of their own
// organization: users.list leaves them out, as Slack's, but for this
// server's screens (include_external), which with users.info name their
// team, never this workspace's.
func TestOutsidePersonOfTheirTeam(t *testing.T) {
	s := newSharing(t, "outside-team")
	s.share()
	s.onB("chat.postMessage", map[string]string{"channel": s.channel, "text": "Synthetic hello from B"})
	own := s.onA("auth.test", nil)["team_id"].(string)
	var theirs string
	eventually(t, "B's member on A", func() bool {
		for _, one := range s.onA("users.list", map[string]string{"include_external": "true"})["members"].([]any) {
			if user := one.(map[string]any); user["is_external"] == true {
				theirs, _ = user["team_id"].(string)
				return true
			}
		}
		return false
	})
	if theirs == "" || theirs == own {
		t.Fatalf("B's member listed on A of team %q (A's is %s)", theirs, own)
	}
	for _, one := range s.onA("users.list", nil)["members"].([]any) {
		if user := one.(map[string]any); user["is_external"] == true {
			t.Fatalf("users.list on A lists B's member: %v", user)
		}
	}
}
