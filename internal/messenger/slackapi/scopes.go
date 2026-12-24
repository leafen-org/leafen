package slackapi

import "strings"

// What an app's token may do is by the scopes it was granted, as Slack's
// methods ask for them. A method not here is the messenger's screens' own:
// a person's sign-in or key calls it, an app's token doesn't.

// Asks is what a method asks of an app's token: one of some scopes — for a
// bot's and for a person's (a bot's when none are its own) —, or, In, what
// it does in a conversation, whose scope is by the conversation's kind
// ("history": channels:history, groups:history, im:history, mpim:history).
type Asks struct {
	Bot  []string
	User []string
	In   string
	// UserOnly refuses a bot's token.
	UserOnly bool
}

func one(scopes ...string) Asks { return Asks{Bot: scopes} }
func in(what string) Asks       { return Asks{In: what} }

// kinds are the scopes' names of the kinds of conversation.
var kinds = map[string]string{"public": "channels", "private": "groups", "im": "im", "mpim": "mpim"}

// asks are the methods an app's token may call.
var asks = map[string]Asks{
	"api.test": {}, "auth.test": {}, "auth.revoke": {}, "apps.uninstall": {}, "bots.info": one("users:read"),
	// A manager app's, as Slack's: taking up another app (its person's token)
	// and letting it go, and changing the apps it manages.
	"apps.connectManager": {User: []string{"app_configurations:write"}, UserOnly: true}, "apps.disconnectManager": one("app_configurations:write"),
	"apps.manifest.update": one("app_configurations:write"), "apps.manifest.delete": one("app_configurations:write"),
	"apps.manifest.export": one("app_configurations:read"), "apps.icon.set": one("app_configurations:write"),
	"apps.managedInstall": one("managed_apps:install"), "apps.managed.teamAccess.revoke": one("managed_apps:install"),
	"apps.managed.permissions.set": one("app_configurations:write"),
	// Who looks after an app: a manager app's person's token, for the apps
	// it manages, or a configuration token, as Slack's.
	"apps.collaborators.add": {User: []string{"app_configurations:write"}, UserOnly: true}, "apps.collaborators.remove": {User: []string{"app_configurations:write"}, UserOnly: true},
	"apps.collaborators.list": {User: []string{"app_configurations:read", "app_configurations:write"}, UserOnly: true},
	// A server-run app's datastores: its bot's, or a person's token of it.
	"apps.datastore.get": one("datastore:read"), "apps.datastore.bulkGet": one("datastore:read"), "apps.datastore.query": one("datastore:read"),
	"apps.datastore.count": one("datastore:read"), "apps.datastore.put": one("datastore:write"), "apps.datastore.update": one("datastore:write"),
	"apps.datastore.bulkPut": one("datastore:write"), "apps.datastore.delete": one("datastore:write"), "apps.datastore.bulkDelete": one("datastore:write"),
	// What starts the workflows an app brings, and for whom.
	"workflows.triggers.create": one("triggers:write"), "workflows.triggers.update": one("triggers:write"), "workflows.triggers.delete": one("triggers:write"),
	"workflows.triggers.list": one("triggers:read"), "workflows.triggers.permissions.list": one("triggers:read"), "workflows.triggers.permissions.set": one("triggers:write"),
	"workflows.triggers.permissions.add": one("triggers:write"), "workflows.triggers.permissions.remove": one("triggers:write"),
	// Outside services' tokens an app signed people in for, no scope either.
	"apps.auth.external.get": {}, "apps.auth.external.delete": {},
	// Standardized sign-in's, no scope, as Slack's.
	"apps.user.connection.update": {}, "apps.user.connection.bulkUpdate": {}, "apps.user.connection.requestAuth": {},
	// Slack's older windows, still opened by its apps (app_dialogs.go).
	"dialog.open": {},
	// Short token rotation: every token here is long (oauth_rotation.go).
	"oauth.v2.beginShortTokenRotation": {}, "oauth.v2.completeShortTokenRotation": {}, "oauth.v2.exchange": {},
	"migration.exchange":      {Bot: []string{"tokens.basic"}, User: []string{"tokens.basic"}},
	"openid.connect.userInfo": {User: []string{"openid"}, UserOnly: true},
	// Retired by Slack; its tokens hear so (app_older.go).
	"files.upload": {},
	// Work Objects' answers need no scope, as Slack's.
	"entity.presentDetails": {}, "entity.presentComments": {}, "entity.acknowledgeCommentAction": {},
	"apps.auth.test":            {},
	"chat.postMessage":          one("chat:write"),
	"chat.postEphemeral":        one("chat:write"),
	"chat.meMessage":            one("chat:write"),
	"chat.update":               one("chat:write"),
	"chat.delete":               one("chat:write"),
	"chat.scheduleMessage":      one("chat:write"),
	"chat.unfurl":               one("links:write"),
	"chat.startStream":          one("chat:write"),
	"functions.completeSuccess": {}, "functions.completeError": {}, "functions.workflows.steps.list": {}, "apps.activities.list": {}, "functions.workflows.steps.responses.export": {},
	"calls.add":              one("calls:write"),
	"calls.update":           one("calls:write"),
	"calls.end":              one("calls:write"),
	"calls.info":             one("calls:read"),
	"calls.participants.add": one("calls:write"), "calls.participants.remove": one("calls:write"),
	"chat.appendStream":      one("chat:write"),
	"chat.stopStream":        one("chat:write"),
	"chat.getPermalink":      {},
	"conversations.info":     in("read"),
	"conversations.list":     in("read"),
	"conversations.members":  in("read"),
	"users.conversations":    in("read"),
	"conversations.history":  in("history"),
	"conversations.replies":  in("history"),
	"conversations.create":   in("write"),
	"conversations.archive":  in("write"),
	"conversations.rename":   in("write"),
	"conversations.kick":     in("write"),
	"conversations.leave":    in("write"),
	"conversations.open":     in("write"),
	"conversations.close":    in("write"),
	"conversations.mark":     in("write"),
	"conversations.setTopic": in("write.topic"), "conversations.setPurpose": in("write.topic"), "conversations.invite": in("write.invites"),
	"conversations.unarchive":       {User: []string{"channels:write", "groups:write"}, Bot: []string{"channels:manage", "groups:write"}},
	"conversations.join":            {Bot: []string{"channels:join"}, User: []string{"channels:write"}},
	"conversations.canvases.create": one("canvases:write"),
	"chat.deleteScheduledMessage":   one("chat:write"),
	"chat.scheduledMessages.list":   {},
	"reactions.add":                 one("reactions:write"),
	"reactions.remove":              one("reactions:write"),
	"reactions.get":                 one("reactions:read"),
	"reactions.list":                one("reactions:read"),
	"pins.add":                      one("pins:write"),
	"pins.remove":                   one("pins:write"),
	"pins.list":                     one("pins:read"),
	"stars.add":                     {UserOnly: true, User: []string{"stars:write"}},
	"stars.remove":                  {UserOnly: true, User: []string{"stars:write"}},
	"stars.list":                    {UserOnly: true, User: []string{"stars:read"}},
	"todos.create":                  {UserOnly: true, User: []string{"todos:write"}},
	"todos.list":                    {UserOnly: true, User: []string{"todos:read"}},
	"todos.update":                  {UserOnly: true, User: []string{"todos:write"}},
	"files.sharedPublicURL":         {UserOnly: true, User: []string{"files:write"}},
	"files.revokePublicURL":         one("files:write"),
	"files.list":                    one("files:read"),
	"files.info":                    one("files:read"),
	"files.comments.delete":         one("files:write"),
	"files.delete":                  one("files:write"),
	"files.getUploadURLExternal":    one("files:write"),
	"files.completeUploadExternal":  one("files:write"),
	"files.edit":                    one("files:write"),
	"files.remote.add":              one("remote_files:write"),
	"files.remote.update":           one("remote_files:write"),
	"files.remote.remove":           one("remote_files:write"),
	"files.remote.info":             one("remote_files:read"),
	"files.remote.list":             one("remote_files:read"),
	"files.remote.share":            one("remote_files:share"),
	"canvases.create":               one("canvases:write"),
	"canvases.edit":                 one("canvases:write"),
	"canvases.delete":               one("canvases:write"),
	"canvases.access.set":           one("canvases:write"),
	"canvases.access.delete":        one("canvases:write"),
	"canvases.sections.lookup":      one("canvases:read"),
	"agents.sessions.setStatus":     one("chat:write"),
	// Channels shared with other servers' organizations (Slack Connect).
	"conversations.inviteShared":                  one("conversations.connect:write"),
	"conversations.acceptSharedInvite":            one("conversations.connect:write"),
	"conversations.listConnectInvites":            one("conversations.connect:manage"),
	"conversations.approveSharedInvite":           one("conversations.connect:manage"),
	"conversations.declineSharedInvite":           one("conversations.connect:manage"),
	"conversations.externalInvitePermissions.set": one("conversations.connect:manage"),
	"conversations.requestSharedInvite.list":      one("conversations.connect:manage"),
	"conversations.requestSharedInvite.approve":   one("conversations.connect:manage"),
	"conversations.requestSharedInvite.deny":      one("conversations.connect:manage"),
	"team.externalTeams.list":                     {Bot: []string{"conversations.connect:manage"}},
	"team.externalTeams.disconnect":               one("conversations.connect:manage"),
	"users.discoverableContacts.lookup":           one("conversations.connect:manage"),
	// A code channel's agent: code_channels:manage, which channels:manage and
	// assistant:write include, as Slack's.
	"agents.conversations.create":           one("code_channels:manage", "channels:manage", "assistant:write"),
	"agents.conversations.archive":          one("code_channels:manage", "channels:manage", "assistant:write"),
	"agents.conversations.setProperties":    one("code_channels:manage", "channels:manage", "assistant:write"),
	"agents.conversations.setCommands":      one("code_channels:manage", "channels:manage", "assistant:write"),
	"agents.conversations.setView":          one("code_channels:manage", "channels:manage", "assistant:write"),
	"agents.conversations.listViews":        one("code_channels:manage", "channels:manage", "assistant:write"),
	"agents.conversations.removeView":       one("code_channels:manage", "channels:manage", "assistant:write"),
	"agents.conversations.getCanvas":        one("code_channels:manage", "channels:manage", "assistant:write"),
	"agents.conversations.setCanvasContent": one("code_channels:manage", "channels:manage", "assistant:write"),
	"agents.sessions.rename":                one("chat:write"),
	// The messenger's own: a canvas as Markdown, as Slack's MCP server reads one.
	"canvases.getContent":                   one("canvases:read"),
	"slackLists.create":                     one("lists:write"),
	"slackLists.update":                     one("lists:write"),
	"slackLists.access.set":                 one("lists:write"),
	"slackLists.access.delete":              one("lists:write"),
	"slackLists.items.create":               one("lists:write"),
	"slackLists.items.update":               one("lists:write"),
	"slackLists.items.delete":               one("lists:write"),
	"slackLists.items.deleteMultiple":       one("lists:write"),
	"slackLists.items.info":                 one("lists:read"),
	"slackLists.items.list":                 one("lists:read"),
	"slackLists.download.start":             one("lists:read"),
	"slackLists.download.get":               one("lists:read"),
	"search.messages":                       {UserOnly: true, User: []string{"search:read"}},
	"search.files":                          {UserOnly: true, User: []string{"search:read"}},
	"search.all":                            {UserOnly: true, User: []string{"search:read"}},
	"team.info":                             one("team:read"),
	"team.billing.info":                     one("team.billing:read"),
	"team.profile.get":                      one("users.profile:read"),
	"reminders.add":                         {UserOnly: true, User: []string{"reminders:write"}},
	"reminders.complete":                    {UserOnly: true, User: []string{"reminders:write"}},
	"reminders.delete":                      {UserOnly: true, User: []string{"reminders:write"}},
	"reminders.list":                        {UserOnly: true, User: []string{"reminders:read"}},
	"reminders.info":                        {UserOnly: true, User: []string{"reminders:read"}},
	"assistant.search.context":              {UserOnly: true, User: []string{"search:read.public", "search:read"}},
	"assistant.search.info":                 {UserOnly: true, User: []string{"search:read.public", "search:read"}},
	"blocks.validate":                       {},
	"auth.teams.list":                       {},
	"users.list":                            one("users:read"),
	"users.info":                            one("users:read"),
	"users.lookupByEmail":                   one("users:read.email"),
	"users.getPresence":                     one("users:read"),
	"users.setPresence":                     one("users:write"),
	"users.setActive":                       one("users:write"),
	"users.identity":                        {UserOnly: true, User: []string{"identity.basic"}},
	"users.profile.get":                     one("users.profile:read"),
	"users.profile.set":                     {UserOnly: true, User: []string{"users.profile:write"}},
	"users.setPhoto":                        {UserOnly: true, User: []string{"users.profile:write"}},
	"users.deletePhoto":                     {UserOnly: true, User: []string{"users.profile:write"}},
	"usergroups.list":                       one("usergroups:read"),
	"usergroups.users.list":                 one("usergroups:read"),
	"usergroups.create":                     one("usergroups:write"),
	"usergroups.update":                     one("usergroups:write"),
	"usergroups.enable":                     one("usergroups:write"),
	"usergroups.disable":                    one("usergroups:write"),
	"usergroups.users.update":               one("usergroups:write"),
	"dnd.info":                              one("dnd:read"),
	"dnd.teamInfo":                          one("dnd:read"),
	"dnd.setSnooze":                         {UserOnly: true, User: []string{"dnd:write"}},
	"dnd.endSnooze":                         {UserOnly: true, User: []string{"dnd:write"}},
	"dnd.endDnd":                            {UserOnly: true, User: []string{"dnd:write"}},
	"emoji.list":                            one("emoji:read"),
	"views.open":                            {},
	"views.push":                            {},
	"views.update":                          {},
	"views.publish":                         {},
	"workflows.featured.add":                one("bookmarks:write"),
	"workflows.featured.list":               one("bookmarks:read"),
	"workflows.featured.remove":             one("bookmarks:write"),
	"workflows.featured.set":                one("bookmarks:write"),
	"workflows.bookmarks.add":               one("bookmarks:write"),
	"workflows.bookmarks.list":              one("bookmarks:read"),
	"workflows.bookmarks.remove":            one("bookmarks:write"),
	"workflows.bookmarks.set":               one("bookmarks:write"),
	"bookmarks.add":                         one("bookmarks:write"),
	"bookmarks.edit":                        one("bookmarks:write"),
	"bookmarks.remove":                      one("bookmarks:write"),
	"bookmarks.list":                        one("bookmarks:read"),
	"assistant.threads.setStatus":           one("assistant:write", "chat:write"),
	"assistant.threads.setTitle":            one("assistant:write"),
	"assistant.threads.setSuggestedPrompts": one("assistant:write"),
}

// appOnly are the methods an app's own token calls, by the scope each needs
// of it, as Slack's app-level token scopes.
var appOnly = map[string]string{"apps.connections.open": "connections:write", "apps.event.authorizations.list": "authorizations:read"}

// Token is who a token calls as, and what it was granted.
type Token struct {
	// As is the messenger's own word for the caller (Call.As).
	As any
	// Bot is whether it is an app's bot, not a person an app acts for.
	Bot    bool
	Scopes map[string]bool
	// App is an app's own token, which opens its connection and lists its
	// event authorizations, each as its scopes let it, and nothing else.
	App bool
	// Config is a person's app configuration token, which calls the
	// apps.manifest, apps.collaborators, apps.datastore, its deploy's and its
	// functions' methods, what the Slack CLI logged in with it reads of its
	// apps and their makers, and auth.revoke as it logs out, and nothing else.
	Config bool
	// Placed is the caller (As) as a call it makes names where it is about
	// (team_id), its refusal answering the call; nil keeps As as it is.
	Placed func(method string, args map[string]any) (any, error)
	// Refused is a refusal of its call as it is told it; nil tells it as it is.
	Refused func(error) error
}

// admit lets a token make a call: one it may make (may), its caller placed
// where the call names (Placed).
func (token *Token) admit(method string, args map[string]any, through bool) error {
	if refusal := token.may(method, through); refusal != nil {
		return refusal
	}
	if token.Placed == nil {
		return nil
	}
	var err error
	token.As, err = token.Placed(method, args)
	return err
}

// told is a call's refusal as its token is told it (Refused).
func told(call *Call, err error) error {
	if err != nil && call.Token != nil && call.Token.Refused != nil {
		return call.Token.Refused(err)
	}
	return err
}

// may says whether a token may call a method — made by the messenger's MCP
// server for it (through) or not; what it was missing otherwise, as Slack
// says it.
func (token *Token) may(name string, through bool) *Error {
	if token.Config {
		if strings.HasPrefix(name, "apps.manifest.") || strings.HasPrefix(name, "apps.collaborators.") || strings.HasPrefix(name, "apps.datastore.") ||
			strings.HasPrefix(name, "functions.distributions.") || strings.HasPrefix(name, "apps.auth.external.") && name != "apps.auth.external.get" || strings.HasPrefix(name, "workflows.triggers.") && name != "workflows.triggers.trip" && name != "workflows.triggers.connect" || name == "functions.workflows.steps.list" || name == "apps.activities.list" || name == "auth.test" ||
			strings.HasPrefix(name, "apps.hosted.") || name == "apps.developerInstall" || name == "apps.icon.set" || name == "apps.status" ||
			name == "apps.developerUninstall" || name == "apps.delete" || name == "auth.teams.list" || name == "developer.apps.owners.list" || name == "users.info" || name == "auth.revoke" {
			return nil
		}
		return &Error{Code: "not_allowed_token_type"}
	}
	asked, known := asksOf(name, through)
	own, only := appOnly[name]
	switch {
	case token.App && name == "oauth.v2.exchange":
		// An app-level token is what it trades, for a rotating one.
		return nil
	case token.App != only:
		return &Error{Code: "not_allowed_token_type"}
	case token.App && !token.Scopes[own]:
		return &Error{Code: "missing_scope", Needed: own, Provided: token.provided()}
	case token.App:
		return nil
	}
	if !known || asked.UserOnly && token.Bot {
		return &Error{Code: "not_allowed_token_type"}
	}
	needs := asked.Bot
	if !token.Bot && asked.User != nil {
		needs = asked.User
	}
	if asked.In != "" {
		for _, kind := range kinds {
			needs = append(needs[:len(needs):len(needs)], token.kindScopes(kind, asked.In)...)
		}
	}
	if len(needs) == 0 {
		return nil
	}
	for _, scope := range needs {
		if token.Scopes[scope] {
			return nil
		}
	}
	return &Error{Code: "missing_scope", Needed: strings.Join(needs, ","), Provided: token.provided()}
}

// BotMay says whether a bot granted some scopes may call a method, in a
// conversation of a kind ("" for any), nil for yes: for what is done as the
// bot without a token of its.
func BotMay(scopes []string, name, kind string) *Error {
	token := &Token{Bot: true, Scopes: map[string]bool{}}
	for _, scope := range scopes {
		token.Scopes[scope] = true
	}
	refusal := token.may(name, false)
	if refusal == nil && kind != "" && !(&Call{Token: token, Method: name}).MayIn(kind) {
		refusal = &Error{Code: "missing_scope", Needed: strings.Join(token.kindScopes(kinds[kind], asks[name].In), ","), Provided: token.provided()}
	}
	return refusal
}

func (token *Token) provided() string {
	list := []string{}
	for scope := range token.Scopes {
		list = append(list, scope)
	}
	return strings.Join(list, ",")
}

// kindScopes are the scopes that let a token do something in a kind of
// conversation: a bot manages public channels (channels:manage) where a
// person's token writes them (channels:write), and who may write one may
// set its topic and invite to it.
func (token *Token) kindScopes(kind, what string) []string {
	write := kind + ":write"
	if token.Bot && kind == "channels" {
		write = "channels:manage"
	}
	switch what {
	case "write":
		return []string{write}
	case "write.topic", "write.invites":
		return []string{write, kind + ":" + what}
	}
	return []string{kind + ":" + what}
}

// MayIn says whether a call may do what its method does in a conversation of
// a kind ("public", "private", "im", "mpim"): any of a person's own, an
// app's token by its scopes.
func (call *Call) MayIn(kind string) bool {
	if call.Token == nil || toolReads[call.Method] && call.Request != nil && throughServer(call.Request.Context()) {
		return true
	}
	what := asks[call.Method].In
	if what == "" {
		return true
	}
	for _, scope := range call.Token.kindScopes(kinds[kind], what) {
		if call.Token.Scopes[scope] {
			return true
		}
	}
	return false
}

// tokenOf is the token a request carries: in its Authorization header, or
// among a call's arguments, as Slack takes both.
func tokenOf(header string, args map[string]any) string {
	if rest, ok := strings.CutPrefix(header, "Bearer "); ok && isToken(rest) {
		return strings.TrimSpace(rest)
	}
	if given, _ := args["token"].(string); isToken(given) {
		return strings.TrimSpace(given)
	}
	return ""
}

func isToken(text string) bool {
	text = strings.TrimSpace(text)
	return strings.HasPrefix(text, "xox") || strings.HasPrefix(text, "xapp-") || strings.HasPrefix(text, "xwfp-")
}
