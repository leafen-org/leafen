package messenger

import "testing"

// A message forwarded with a note is a new message where it goes carrying
// the original (author, channel, time, words, blocks) as the Web API's share
// attachment, read back by the history; one from a direct message goes as
// private with no channel name; the sharer reads the original and is in the
// conversation it goes to, and a deleted original can't be forwarded.
func TestShareMessage(t *testing.T) {
	routes := server(t)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ok(t, call(t, routes, member, "team.info", nil), "team.info") // the first visit joins the workspace
	memberID := ok(t, call(t, routes, member, "auth.test", nil), "auth.test")["user_id"].(string)
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	notes := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "notes"}), "create")["channel"].(map[string]any)["id"].(string)
	secret := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "secret", "is_private": "true"}), "create")["channel"].(map[string]any)["id"].(string)
	blocks := `[{"type":"rich_text","elements":[{"type":"rich_text_section","elements":[{"type":"text","text":"Budget review","style":{"bold":true}}]}]}]`
	original := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "*Budget review*", "blocks": blocks}), "post")["ts"].(string)

	shared := ok(t, call(t, routes, admin, "chat.shareMessage", map[string]string{"channel": plans, "timestamp": original, "share_channel": notes, "text": "See this"}), "chat.shareMessage")
	message := shared["message"].(map[string]any)
	attachment := message["attachments"].([]any)[0].(map[string]any)
	if shared["channel"] != notes || message["text"] != "See this" || attachment["is_share"] != true || attachment["channel_id"] != plans ||
		attachment["channel_name"] != "plans" || attachment["ts"] != original || attachment["author_id"] != message["user"] ||
		attachment["text"] != "*Budget review*" || attachment["message_blocks"] == nil || attachment["is_private"] != nil {
		t.Fatalf("the forwarded message: %v", message)
	}
	history := ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": notes, "limit": "1"}), "history")["messages"].([]any)
	if history[0].(map[string]any)["attachments"] == nil {
		t.Fatalf("the history leaves the original out: %v", history)
	}
	ok(t, call(t, routes, admin, "chat.shareMessage", map[string]string{"channel": plans, "timestamp": original, "share_channel": notes}), "a forward with no note")

	dm := ok(t, call(t, routes, admin, "conversations.open", map[string]string{"users": memberID}), "open")["channel"].(map[string]any)["id"].(string)
	said := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": dm, "text": "between us"}), "post")["ts"].(string)
	fromDM := ok(t, call(t, routes, admin, "chat.shareMessage", map[string]string{"channel": dm, "timestamp": said, "share_channel": notes}), "share")
	private := fromDM["message"].(map[string]any)["attachments"].([]any)[0].(map[string]any)
	if private["is_private"] != true || private["channel_name"] != nil {
		t.Fatalf("a direct message's forward: %v", private)
	}

	hidden := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": secret, "text": "inside"}), "post")["ts"].(string)
	if got := call(t, routes, member, "chat.shareMessage", map[string]string{"channel": secret, "timestamp": hidden, "share_channel": dm}); got["error"] != "channel_not_found" {
		t.Fatalf("forwarding from a private channel one isn't in: %v", got)
	}
	if got := call(t, routes, member, "chat.shareMessage", map[string]string{"channel": plans, "timestamp": original, "share_channel": notes}); got["error"] != "not_in_channel" {
		t.Fatalf("forwarding to a channel one isn't in: %v", got)
	}
	ok(t, call(t, routes, admin, "chat.delete", map[string]string{"channel": plans, "ts": original}), "delete")
	if got := call(t, routes, admin, "chat.shareMessage", map[string]string{"channel": plans, "timestamp": original, "share_channel": notes}); got["error"] != "message_not_found" {
		t.Fatalf("forwarding a deleted message: %v", got)
	}
}
