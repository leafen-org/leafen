package messenger

import (
	"testing"
)

// A call without what its method needs is refused before anything, as the Web
// API's schema refuses it: invalid_arguments, each missing field named in
// response_metadata.messages — or the error the Web API names for that method
// —; a conversation's ID in no shape of the Web API's is refused where it is
// refused there, and a read-up-to time before its conversation is looked for.
func TestArgumentsMissingAsSlack(t *testing.T) {
	routes := server(t)
	const admin = "admin00000000001"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	for method, first := range map[string]string{
		"bookmarks.add": "channel_id", "bookmarks.edit": "bookmark_id", "bookmarks.list": "channel_id", "bookmarks.remove": "bookmark_id",
		"chat.delete": "channel", "chat.getPermalink": "channel", "chat.meMessage": "channel", "chat.postMessage": "channel", "chat.update": "channel",
		"chat.deleteScheduledMessage": "channel", "chat.scheduleMessage": "channel",
		"conversations.archive": "channel", "conversations.canvases.create": "channel_id", "conversations.close": "channel", "conversations.history": "channel",
		"conversations.info": "channel", "conversations.invite": "channel", "conversations.join": "channel", "conversations.kick": "channel",
		"conversations.leave": "channel", "conversations.mark": "channel", "conversations.members": "channel", "conversations.rename": "channel",
		"conversations.replies": "channel", "conversations.setPurpose": "channel", "conversations.setTopic": "channel", "conversations.unarchive": "channel",
		"conversations.create": "name", "pins.add": "channel", "pins.list": "channel", "pins.remove": "channel", "reactions.add": "channel", "reactions.remove": "name",
		"reminders.add": "text", "reminders.complete": "reminder", "reminders.delete": "reminder", "reminders.info": "reminder",
		"dnd.teamInfo": "users", "dnd.setSnooze": "num_minutes", "search.messages": "query", "search.files": "query", "search.all": "query",
		"files.info": "file", "files.delete": "file", "files.revokePublicURL": "file", "files.sharedPublicURL": "file", "files.comments.delete": "file",
		"canvases.access.delete": "canvas_id", "canvases.access.set": "canvas_id", "canvases.delete": "canvas_id", "canvases.edit": "canvas_id",
		"canvases.getContent": "canvas_id", "canvases.sections.lookup": "canvas_id",
		"slackLists.access.delete": "list_id", "slackLists.access.set": "list_id", "slackLists.download.get": "list_id", "slackLists.download.start": "list_id",
		"slackLists.items.create": "list_id", "slackLists.items.delete": "list_id", "slackLists.items.deleteMultiple": "list_id", "slackLists.items.info": "list_id",
		"slackLists.items.list": "list_id", "slackLists.items.update": "list_id", "slackLists.update": "id",
	} {
		got := call(t, routes, admin, method, nil)
		metadata, _ := got["response_metadata"].(map[string]any)
		if messages, _ := metadata["messages"].([]any); got["error"] != "invalid_arguments" || len(messages) == 0 || messages[0] != "[ERROR] missing required field: "+first {
			t.Errorf("%s without arguments: %v", method, got)
		}
	}
	for method, want := range map[string]string{"reactions.get": "no_item_specified", "stars.add": "no_item_specified", "stars.remove": "no_item_specified", "conversations.open": "channel_not_found"} {
		if got := call(t, routes, admin, method, nil); got["error"] != want {
			t.Errorf("%s without arguments: %v", method, got)
		}
	}
	if got := ok(t, call(t, routes, admin, "dnd.endSnooze", nil), "no snooze to end"); got["snooze_enabled"] != false {
		t.Errorf("no snooze to end: %v", got)
	}
	for _, method := range []string{"conversations.archive", "conversations.close", "conversations.leave"} {
		if got := call(t, routes, admin, method, map[string]string{"channel": "CNOPE"}); got["error"] != "invalid_arguments" {
			t.Errorf("%s of no ID: %v", method, got)
		}
	}
	if got := call(t, routes, admin, "conversations.info", map[string]string{"channel": "CNOPE"}); got["error"] != "channel_not_found" {
		t.Errorf("info of no ID: %v", got)
	}
	if got := call(t, routes, admin, "conversations.mark", map[string]string{"channel": "CNOPE", "ts": "1.1"}); got["error"] != "invalid_timestamp" {
		t.Errorf("read up to no time: %v", got)
	}
}
