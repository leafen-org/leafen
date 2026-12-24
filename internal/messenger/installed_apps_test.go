package messenger

import (
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"leafen.org/leafen/internal/account"
)

// closedToApps are the methods no installed app calls as a person: each
// begins one of these, or is one.
var closedToApps = []string{"admin.", "agents.", "conversations.startOver", "conversations.inviteShared", "conversations.inviteSharedDM", "conversations.inviteSharedLink", "conversations.disableSharedInviteLink", "conversations.acceptSharedInvite", "conversations.ignoreSharedInvite", "users.blockedInviters.", "conversations.listConnectInvites", "conversations.approveSharedInvite", "conversations.declineSharedInvite", "conversations.externalInvitePermissions.set", "conversations.requestSharedInvite.", "tooling.tokens.rotate", "team.externalTeams.", "users.discoverableContacts.lookup", "users.setNameRecording", "users.deleteNameRecording", "links.requests.decide", "conversations.linkShares", "files.access.request", "files.bring", "files.comments.schedule", "files.comments.scheduled.", "users.channelSections.share",
	"users.channelSections.shareLink", "users.channelSections.shared", "users.channelSections.addShared", "imports.", "bridges.", "apps.", "oauth.", "rtm.", "assistant.threads.", "views.", "functions.",
	"auth.revoke", "calls.add", "calls.end", "calls.update", "calls.participants.", "calls.reject", "entity.", "entities.", "apps.connectManager", "apps.disconnectManager", "files.upload", "dialog.open", "openid.", "canvases.connect", "chat.appendStream", "chat.sendScheduledMessage", "chat.startStream", "chat.stopStream", "chat.unfurl",
	"emoji.adminList", "files.remote.", "huddles.invite", "huddles.join", "huddles.leave", "huddles.setTheme", "huddles.setTopic", "team.profile.set", "team.billableInfo", "team.integrationLogs", "users.invites.list", "users.invites.accounts", "test.", "workspaces.", "analytics.",
	"team.autoReplies.", "team.channelPrefixes.", "team.accessLogs", "users.invites.links", "client.teams",
	"bookmarks.folders.", "bookmarks.move", "developer.", "users.shareContact", "workflows.sheets.", "workflows.triggers.connect", "workflows.triggers.create",
	"workflows.triggers.update", "workflows.triggers.delete", "workflows.triggers.list", "workflows.triggers.permissions.",
	"subscriptions.listRecord.", "slackLists.items.history", "slackLists.items.restore", "slackLists.fill", "slackLists.access.lacking", "workflows.bookmarks.", "conversations.addToDirect", "windows."}

// TestAppRule has every method of the Web API in one place: open to an app
// a person let in, asked of them each time, or closed.
func TestAppRule(t *testing.T) {
	_, service := serverWith(t)
	for _, name := range service.web.api.Names() {
		rule := AppRule(httptest.NewRequest("POST", Prefix+"api/"+name, nil))
		closed := slices.ContainsFunc(closedToApps, func(start string) bool {
			return name == start || strings.HasSuffix(start, ".") && strings.HasPrefix(name, start)
		})
		if listed := rule != account.AppClosed; listed == closed && !(listed && slices.Contains([]string{"apps.list", "apps.threads.list"}, name)) {
			t.Errorf("%s: %q, and closed is %v", name, rule, closed)
		}
	}
	known := service.web.api.Names()
	for name := range appsMay {
		if !slices.Contains(known, name) {
			t.Errorf("%s is no method", name)
		}
	}
	for path, want := range map[string]account.AppRule{"api/chat.delete": account.AppAsks, "api/no.such": account.AppClosed, "rtm": account.AppClosed, "socket": account.AppClosed, "huddle": account.AppClosed,
		"files/F1/a.png": account.AppOpen, "services/T/B/s": account.AppClosed, "workspace-exports/T/x": account.AppClosed, "archives/C1": account.AppClosed} {
		if got := AppRule(httptest.NewRequest("GET", Prefix+path, nil)); got != want {
			t.Errorf("%s: %q, not %q", path, got, want)
		}
	}
}

// What letting an app change things says, in words the screens have too;
// letting it read says nothing more.
func TestAppsSay(t *testing.T) {
	says := AppsSay(account.AppChanges)
	if !says.Known() {
		t.Fatalf("no screen says it: %+v", says)
	}
	if got := says.In("ko-KR"); !strings.Contains(got, "당신 이름으로") {
		t.Fatalf("in Korean: %q", got)
	}
	if got := says.In("en"); !strings.Contains(got, "in your name") {
		t.Fatalf("in English: %q", got)
	}
	if got := AppsSay(account.AppReads).In("ko"); got != "" {
		t.Fatalf("reading: %q", got)
	}
}
