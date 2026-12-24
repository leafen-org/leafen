package slackapi

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

// What a call must carry before its method looks at anything, as Slack
// checks it: who may call a method at all, then the arguments it can't be
// called without. Both are answered the same way whatever the call names,
// so a call that names nothing hears what is missing, not that the nothing
// it named wasn't found.

// apps are the methods only apps call, as Slack refuses them its own
// clients' sessions: an app's token, or an app installed on the server
// calling as the person who let it in, calls them; a person's own sign-in or
// their agent's key is told not_allowed_token_type. The messenger's screens
// call their own methods for the same (client.teams,
// agents.conversations.views, agents.sessions.setTitle).
var apps = map[string]bool{
	"auth.teams.list": true, "openid.connect.userInfo": true, "oauth.v2.completeShortTokenRotation": true,
	"assistant.search.context": true, "assistant.search.info": true,
	"apps.collaborators.add": true, "apps.collaborators.list": true, "apps.collaborators.remove": true,
	"agents.conversations.listViews": true, "agents.conversations.getCanvas": true, "agents.conversations.setCanvasContent": true,
	"agents.sessions.rename": true,
	"apps.datastore.get":     true, "apps.datastore.bulkGet": true, "apps.datastore.query": true, "apps.datastore.count": true, "apps.datastore.put": true,
	"apps.datastore.update": true, "apps.datastore.bulkPut": true, "apps.datastore.delete": true, "apps.datastore.bulkDelete": true,
	"functions.distributions.permissions.list": true, "functions.distributions.permissions.set": true,
	"functions.distributions.permissions.add": true, "functions.distributions.permissions.remove": true, "apps.activities.list": true,
	// Deploying an app's code to run on the server, as the Slack CLI does it.
	"apps.developerInstall": true, "apps.developerUninstall": true, "apps.delete": true, "apps.hosted.generatePresignedPost": true, "apps.hosted.upload": true,
	"apps.hosted.variables.add": true, "apps.hosted.variables.list": true, "apps.hosted.variables.remove": true,
	"apps.status": true, "developer.apps.owners.list": true,
}

// Need is what a method can't be called without.
type Need struct {
	// Args are the arguments it needs; "a|b" is one of them.
	Args []string
	// Code is the refusal of a call without one; "" is invalid_arguments.
	Code string
}

func needs(args ...string) Need { return Need{Args: args} }

var (
	aConversation = needs("channel")
	aFile         = needs("file")
	aCanvas       = needs("canvas_id")
	aList         = needs("list_id")
	// An item reacted to or saved: a message, a file or a file's comment.
	anItem   = Need{Args: []string{"channel|file|file_comment"}, Code: "no_item_specified"}
	aChannel = needs("channel_id|channel")
	anApp    = needs("app_id")
	anInvite = needs("invite_id")
	aTeam    = needs("team_id")
	aCode    = Need{Args: []string{"code|refresh_token"}, Code: "invalid_code"}
)

// needed are the methods that need arguments, by what Slack answers a call
// of them that carries none.
var needed = map[string]Need{
	"apps.icon.set": anApp, "apps.manifest.delete": anApp, "apps.manifest.export": anApp, "apps.manifest.update": needs("app_id", "manifest"),
	"apps.uninstall":         needs("client_id", "client_secret"),
	"workflows.featured.add": needs("channel_id", "trigger_ids"), "workflows.featured.remove": needs("channel_id", "trigger_ids"),
	"workflows.featured.set": needs("channel_id", "trigger_ids"), "workflows.featured.list": needs("channel_ids"),
	"workflows.bookmarks.add": needs("channel_id", "trigger_ids"), "workflows.bookmarks.remove": needs("channel_id", "trigger_ids"),
	"workflows.bookmarks.set": needs("channel_id", "trigger_ids"), "workflows.bookmarks.list": needs("channel_ids"),
	"oauth.v2.access": aCode, "oauth.v2.user.access": aCode, "openid.connect.token": aCode,
	"oauth.v2.exchange": needs("client_id", "client_secret", "token"), "tooling.tokens.rotate": needs("refresh_token"),
	"users.setPresence": needs("presence"),

	"admin.apps.approve":         {Args: []string{"app_id|request_id"}, Code: "request_id_or_app_id_is_required"},
	"admin.apps.restrict":        {Args: []string{"app_id|request_id"}, Code: "request_id_or_app_id_is_required"},
	"admin.apps.clearResolution": anApp, "admin.apps.config.set": anApp, "admin.apps.collaborators.remove": needs("app_id", "user_id"), "admin.apps.takeOver": anApp, "admin.apps.uninstall": needs("app_id|client_id"),
	"admin.apps.permissions.add": anApp, "admin.apps.permissions.list": anApp, "admin.apps.permissions.remove": anApp, "admin.apps.permissions.set": anApp,
	"admin.apps.requests.cancel":       needs("request_id"),
	"admin.auth.policy.assignEntities": needs("entity_ids", "entity_type", "policy_name"), "admin.auth.policy.getEntities": needs("policy_name"),
	"admin.auth.policy.removeEntities": needs("entity_ids", "entity_type", "policy_name"),
	"admin.conversations.archive":      aChannel, "admin.conversations.convertToPrivate": aChannel, "admin.conversations.convertToPublic": aChannel,
	"admin.conversations.delete": aChannel, "admin.conversations.getConversationPrefs": aChannel, "admin.conversations.getCustomRetention": aChannel,
	"admin.conversations.getTeams": aChannel, "admin.conversations.invite": needs("channel_id|channel", "user_ids"),
	"admin.conversations.kick": aChannel, "admin.conversations.removeCustomRetention": aChannel,
	"admin.conversations.rename": needs("channel_id|channel", "name"), "admin.conversations.setConversationPrefs": needs("channel_id|channel", "prefs"),
	"admin.conversations.setCustomRetention": needs("channel_id|channel", "duration_days"), "admin.conversations.unarchive": aChannel,
	"admin.conversations.create":           needs("name"),
	"admin.conversations.disconnectShared": needs("channel_id"),
	"admin.roles.addAssignments":           needs("entity_ids", "role_id", "user_ids"), "admin.roles.removeAssignments": needs("entity_ids", "role_id", "user_ids"),
	"admin.usergroups.create": needs("name"), "admin.usergroups.fetch": needs("id"), "admin.usergroups.update": needs("id"),
	"admin.usergroups.addTeams": needs("usergroup_id"), "admin.usergroups.removeTeams": needs("usergroup_id"), "admin.idpGroups.members": needs("id"),
	"admin.usergroups.addUsers": needs("id"), "admin.usergroups.removeUsers": needs("id"), "admin.usergroups.uploadUsers": needs("id"),
	"admin.users.access.resume": needs("user_ids"),
	"admin.users.invite":        {Args: []string{"team_id", "email", "channel_ids"}, Code: "missing_argument"},
	"usergroups.create":         needs("name"), "usergroups.users.list": needs("usergroup"),

	// Slack's admin, app and agent methods, by the fields their schemas ask:
	// a call without one is refused before what it names is looked for.
	"admin.conversations.bulkMove": needs("target_team_id", "channel_ids"), "admin.emoji.rename": needs("name", "new_name"),
	"admin.inviteRequests.approve": needs("invite_request_id"), "admin.inviteRequests.deny": needs("invite_request_id"),
	"admin.teams.create": needs("team_domain", "team_name"), "admin.teams.admins.list": aTeam, "admin.teams.owners.list": aTeam,
	"admin.teams.settings.info": aTeam, "admin.teams.settings.setDefaultChannels": needs("team_id", "channel_ids"),
	"admin.settings.addDefaultChannels":   needs("team_id", "channel_ids"),
	"admin.teams.settings.setDescription": needs("team_id", "description"), "admin.teams.settings.setDiscoverability": needs("team_id", "discoverability"),
	// A workspace's icon is given by its address (image_url) or uploaded, which
	// its method looks for.
	"admin.teams.settings.setIcon": aTeam, "admin.teams.settings.setName": needs("team_id", "name"),
	"admin.users.session.getSettings": needs("user_ids"), "admin.users.session.setSettings": needs("user_ids"),
	"admin.users.session.clearSettings": needs("user_ids"),
	"apps.collaborators.add":            needs("app_id", "user_id"), "apps.collaborators.remove": needs("app_id", "user_id"), "apps.collaborators.list": anApp,
	"apps.managed.permissions.set":     needs("app_id", "permissions"),
	"apps.user.connection.requestAuth": needs("primary_provider"),
	"apps.user.connection.bulkUpdate":  {Args: []string{"connected_user_ids|disconnected_user_ids"}, Code: "no_user_ids"},
	"agents.sessions.rename":           needs("title"), "agents.conversations.setCommands": needs("channel_id", "commands"),
	"agents.conversations.setProperties": needs("channel_id"), "agents.conversations.setView": needs("channel_id"),
	"agents.conversations.archive": needs("channel_id"), "agents.conversations.removeView": needs("channel_id"),
	"calls.info": needs("id"), "views.publish": needs("user_id", "view"),

	"apps.datastore.get": needs("datastore", "id"), "apps.datastore.bulkGet": needs("datastore", "ids"), "apps.datastore.query": needs("datastore"),
	"apps.datastore.count": needs("datastore"), "apps.datastore.put": needs("datastore", "item"), "apps.datastore.update": needs("datastore", "item"),
	"apps.datastore.bulkPut": needs("datastore", "items"), "apps.datastore.delete": needs("datastore", "id"), "apps.datastore.bulkDelete": needs("datastore", "ids"),

	"admin.functions.list": needs("app_ids"), "admin.functions.permissions.lookup": needs("function_ids"),
	"admin.functions.permissions.set": needs("function_id"), "functions.workflows.steps.list": needs("function_id"),
	"apps.activities.list":  needs("app_id"),
	"apps.developerInstall": anApp, "apps.developerUninstall": anApp, "apps.delete": anApp, "apps.hosted.generatePresignedPost": needs("app_id"),
	"apps.hosted.upload": needs("app_id"), "apps.hosted.variables.list": needs("app_id"),
	"apps.hosted.variables.add": needs("app_id", "variables"), "apps.hosted.variables.remove": needs("app_id", "variable_names"),
	"apps.status": needs("app_ids"), "developer.apps.owners.list": needs("app_id"),
	"functions.workflows.steps.responses.export": needs("step_id"),

	"conversations.inviteShared": needs("channel"), "conversations.acceptSharedInvite": needs("channel_name|invite_id|channel_id|link"),
	"conversations.approveSharedInvite": anInvite, "conversations.declineSharedInvite": anInvite,
	"conversations.inviteSharedLink": needs("channel"), "conversations.disableSharedInviteLink": anInvite,
	"conversations.ignoreSharedInvite": anInvite, "users.blockedInviters.remove": needs("id"),
	"conversations.requestSharedInvite.approve": anInvite, "conversations.requestSharedInvite.deny": anInvite,

	// Slack's everyday methods, by the fields its schema asks of each.
	"bookmarks.add": needs("channel_id", "title", "type"), "bookmarks.edit": needs("bookmark_id", "channel_id"), "bookmarks.list": needs("channel_id"),
	"bookmarks.remove": needs("bookmark_id", "channel_id"),
	"chat.delete":      needs("channel", "ts"), "chat.getPermalink": needs("channel", "message_ts"), "chat.meMessage": needs("channel", "text"),
	"chat.postMessage": aConversation, "chat.update": needs("channel", "ts"), "chat.deleteScheduledMessage": needs("channel", "scheduled_message_id"),
	"chat.sendScheduledMessage": needs("channel", "scheduled_message_id"),
	"chat.scheduleMessage":      needs("channel", "post_at"),
	"conversations.archive":     aConversation, "conversations.close": aConversation, "conversations.history": aConversation, "conversations.info": aConversation,
	"conversations.join": aConversation, "conversations.leave": aConversation, "conversations.members": aConversation, "conversations.unarchive": aConversation,
	"conversations.canvases.create": needs("channel_id"), "conversations.invite": needs("channel", "users"), "conversations.kick": needs("channel", "user"),
	"conversations.mark": needs("channel", "ts"), "conversations.rename": needs("channel", "name"), "conversations.replies": needs("channel", "ts"),
	"conversations.setPurpose": needs("channel", "purpose"), "conversations.setTopic": needs("channel", "topic"), "conversations.create": needs("name"),
	"pins.add": aConversation, "pins.list": aConversation, "pins.remove": aConversation,
	"reactions.add": needs("channel", "name", "timestamp"), "reactions.remove": needs("name"),
	"reactions.get": anItem, "stars.add": anItem, "stars.remove": anItem,
	"reminders.add": needs("text", "time"), "reminders.complete": needs("reminder"), "reminders.delete": needs("reminder"), "reminders.info": needs("reminder"),
	"dnd.teamInfo": needs("users"), "dnd.setSnooze": needs("num_minutes"),
	"search.messages": needs("query"), "search.files": needs("query"), "search.all": needs("query"),
	"files.getUploadURLExternal": needs("filename", "length"), "files.info": aFile, "files.delete": aFile, "files.restore": aFile, "files.share": needs("file", "channel"), "files.revokePublicURL": aFile, "files.sharedPublicURL": aFile, "files.comments.delete": needs("file", "id"),
	"canvases.access.delete": aCanvas, "canvases.access.set": needs("canvas_id", "access_level"), "canvases.delete": aCanvas,
	"canvases.edit": needs("canvas_id", "changes"), "canvases.getContent": aCanvas, "canvases.sections.lookup": needs("canvas_id", "criteria"),
	"slackLists.access.delete": aList, "slackLists.access.set": needs("list_id", "access_level"), "slackLists.access.lacking": needs("list_id", "user_ids"),
	"slackLists.fill": aList, "slackLists.download.get": needs("list_id", "job_id"),
	"slackLists.download.start": aList, "slackLists.items.create": aList, "slackLists.items.delete": needs("list_id", "id"),
	"slackLists.items.deleteMultiple": needs("list_id", "ids"), "slackLists.items.restore": needs("list_id", "ids"), "slackLists.items.info": needs("list_id", "id"), "slackLists.items.list": aList,
	"slackLists.items.update": needs("list_id", "cells"), "slackLists.update": needs("id"),
}

// emptied are the fields given empty to empty what they say — a topic, a
// purpose, a group conversation's name, a workspace's description or its
// default channels —, which are there all the same.
var emptied = map[string]bool{"conversations.setTopic topic": true, "conversations.setPurpose purpose": true, "conversations.rename name": true,
	"admin.teams.settings.setDescription description": true, "admin.teams.settings.setDefaultChannels channel_ids": true}

// shaped are fields some methods take only in Slack's shape, checked with
// what is missing: a conversation's ID to archive, close, leave or take
// someone out of — elsewhere one that is no ID is not found —, and the
// message a conversation is read up to, whose time is looked at before its
// conversation (Code).
var shaped = map[string]map[string]Shape{
	"conversations.archive": {"channel": conversationID}, "conversations.close": {"channel": conversationID},
	"conversations.kick": {"channel": conversationID}, "conversations.leave": {"channel": conversationID},
	"conversations.mark": {"ts": {Pattern: regexp.MustCompile(`^\d+\.\d{6}$`), Code: "invalid_timestamp"}},
}

// Shape is the shape a field must have, and the refusal of one that hasn't
// it: "" is invalid_arguments, saying the pattern.
type Shape struct {
	Pattern *regexp.Regexp
	Code    string
}

var conversationID = Shape{Pattern: regexp.MustCompile(`^[CGD][A-Z0-9]{8,}$`)}

// RefusedFirst is the refusal of a call before its method runs: a person's
// own call of an app's method, then one that lacks what its method needs.
// What asks a person about a call answers it the same, asking nothing.
func RefusedFirst(call *Call) *Error {
	if apps[call.Method] && call.Token == nil && call.Person.App.ID == "" {
		if !call.Authed {
			return &Error{Code: "not_authed"}
		}
		return &Error{Code: "not_allowed_token_type"}
	}
	return lacks(call.Method, call.Args, call.Given)
}

// lacks is the refusal of a call that doesn't carry what its method needs;
// nil for one that does. Slack checks a call against its method's schema
// first and names, in response_metadata.messages, each field missing — the
// first of those that would do. A method that needs a token as its argument
// (oauth.v2.exchange's token to exchange) has it in the token the call came
// with, given in its header or its arguments alike: the API takes it out of
// the arguments as the call's own token (tokenOf).
func lacks(method string, args map[string]any, token string) *Error {
	need := needed[method]
	var missing []string
	for _, one := range need.Args {
		names := strings.Split(one, "|")
		if !slices.ContainsFunc(names, func(name string) bool {
			if _, given := args[name]; given && emptied[method+" "+name] {
				return true
			}
			if name == "token" && token != "" {
				return true
			}
			return carries(args[name])
		}) {
			missing = append(missing, MissingField(names[0]))
		}
	}
	if missing == nil {
		return misshapen(method, args)
	}
	if need.Code != "" {
		return &Error{Code: need.Code}
	}
	return &Error{Code: "invalid_arguments", Messages: missing}
}

// misshapen is the refusal of a field given in a shape its method doesn't
// take (shaped); nil for none.
func misshapen(method string, args map[string]any) *Error {
	for _, name := range slices.Sorted(maps.Keys(shaped[method])) {
		shape := shaped[method][name]
		if given, ok := args[name].(string); ok && !shape.Pattern.MatchString(given) {
			if shape.Code != "" {
				return &Error{Code: shape.Code}
			}
			return &Error{Code: "invalid_arguments", Messages: []string{"[ERROR] must match pattern \"" + shape.Pattern.String() + "\" [json-pointer:/" + name + "]"}}
		}
	}
	return nil
}

// MissingField is what Slack says of a field a call lacks.
func MissingField(name string) string { return "[ERROR] missing required field: " + name }

// NotOneOf is Slack's refusal of a field whose value is none of those it
// takes.
func NotOneOf(name string) *Error {
	return &Error{Code: "invalid_arguments", Messages: []string{"[ERROR] must be a valid enum value [json-pointer:/" + name + "]"}}
}

// carries says whether an argument was given: a list counts, even one with
// nothing in it (a set of none), an empty word doesn't.
func carries(value any) bool {
	switch value := value.(type) {
	case nil:
		return false
	case string:
		return strings.TrimSpace(value) != ""
	}
	return true
}
