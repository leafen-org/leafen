package messenger

import (
	"slices"
	"testing"
)

// The users methods answer as Slack's do: users.setActive, which Slack
// retired, ok; a presence missing or none of Slack's two refused before
// anything, in Slack's words; a picture missing no_image; a profile field
// it doesn't know passed over. Its server keeps files, as every server's
// messenger does.
func TestUsersAnswerAsSlack(t *testing.T) {
	routes, service := serverWith(t)
	filesFor(service)
	const admin = "admin00000000001"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ok(t, call(t, routes, admin, "users.setActive", nil), "users.setActive")
	said := func(answer map[string]any) []any {
		metadata, _ := answer["response_metadata"].(map[string]any)
		messages, _ := metadata["messages"].([]any)
		return messages
	}
	for presence, message := range map[string]string{"": "[ERROR] missing required field: presence", "bogus": "[ERROR] must be a valid enum value [json-pointer:/presence]"} {
		got := call(t, routes, admin, "users.setPresence", map[string]string{"presence": presence})
		if got["error"] != "invalid_arguments" || !slices.Contains(said(got), any(message)) {
			t.Fatalf("presence %q: %v", presence, got)
		}
	}
	if got := call(t, routes, admin, "users.setPhoto", nil); got["error"] != "no_image" {
		t.Fatalf("no picture: %v", got)
	}
	if got := ok(t, call(t, routes, admin, "users.profile.set", map[string]string{"name": "unknown_field", "value": "x"}), "a field unknown"); got["profile"] == nil {
		t.Fatalf("the profile as it stands: %v", got)
	}
}
