package messenger

import (
	"context"
	"errors"
	"strings"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// What a guest may do: someone let into some channels alone (a multi-channel
// guest, the Web API's restricted account) or into one (a single-channel guest,
// ultra restricted). By the guest roles and the account types, a guest works in
// the conversations they were let into and with what is their own, and nothing
// more: they make, join, rename, archive or leave no channel and add nobody to
// one — but a guest of many channels makes a private channel where the
// workspace lets them, adds people to a private channel they are in and leaves
// one —; they delete no message, their own neither; they invite nobody, make no
// user group, emoji, app, workflow or template for the team, set no channel's
// topic, call no @everyone (say.go), share nobody's contact, take no part in
// another organization's invitations — accepting, declining or ignoring one, or
// letting a sender they blocked back —, and send direct messages only to people
// they share a channel with (a group's only as a guest of many). What the
// account types say nothing of — bookmarks, pins, a channel's tabs, canvases
// and lists in their channels — they do as anyone there does.
//
// This is the one place that decides it, for every method as the Web API is
// put together (guarded): a method that changes something is open to
// guests where guestsMay names it, decided by its arguments where
// guestRules has it, and refused everywhere else — with the error the Web API's
// method answers (guestsNot), user_is_restricted where it names none —, so a
// method added and forgotten here is closed to guests. Of the methods that only
// read, guestsNot names those a guest may not call; which conversations they
// read at all is the store's one rule (a guest reads no public channel they
// aren't in — readableSet).
//
// Who is judged: a person by their own sign-in, by an app's token acting
// for them or by their configuration token, by their role in the workspace
// the call names (team_id), else their first. An app's bot, the messenger's
// own calls for a workflow's step (a workflow runs as its builders let it)
// and another server's person in a shared channel (whose own server judged
// them before it sent the call) are no guests here.

const guestsMay = `
activity.mark agents.conversations.act agents.sessions.rename agents.sessions.setStatus agents.sessions.setTitle agents.sessions.stop
apps.actions.run apps.commands.run apps.dialogs.cancel apps.dialogs.submit apps.home.open apps.threads.start apps.views.close apps.views.submit auth.revoke
bookmarks.add bookmarks.edit bookmarks.folders.add bookmarks.folders.remove bookmarks.folders.rename bookmarks.move bookmarks.remove calls.reject
canvases.access.delete canvases.access.set canvases.copy canvases.create canvases.delete canvases.edit canvases.versions.restore
chat.deleteAttachment chat.deleteScheduledMessage chat.meMessage chat.notifyAnyway chat.postEphemeral chat.postMessage chat.scheduleMessage chat.sendScheduledMessage
chat.shareMessage chat.update conversations.canvases.create conversations.close conversations.mark conversations.markAll
conversations.tabs.add conversations.tabs.remove conversations.tabs.rename conversations.tabs.reorder conversations.tabs.setHidden conversations.tabs.setPostUpdates
dnd.endDnd dnd.endSnooze dnd.setSnooze drafts.create drafts.delete drafts.update entities.act entities.comment entities.comments entities.edit entities.open
files.access.request files.bring
files.comments.add files.comments.delete files.comments.edit files.comments.resolve files.comments.schedule files.comments.scheduled.delete files.comments.scheduled.send files.completeUploadExternal files.delete files.edit files.restore
files.getUploadURLExternal files.reactions.add files.reactions.remove files.share files.sharing.limit files.upload huddles.invite huddles.join huddles.leave huddles.setTheme huddles.setTopic links.requests.decide links.share pins.add pins.remove
reactions.add reactions.remove reminders.complete reminders.delete
slackLists.access.delete slackLists.access.set slackLists.columns.edit slackLists.create slackLists.delete slackLists.fill slackLists.import slackLists.items.archive
slackLists.items.create slackLists.items.delete slackLists.items.deleteMultiple slackLists.items.move slackLists.items.restore slackLists.items.update slackLists.update
slackLists.versions.restore slackLists.views.edit stars.add stars.remove subscriptions.listRecord.set subscriptions.thread.add subscriptions.thread.mark
subscriptions.thread.remove todos.create todos.remove todos.update users.channelSections.addShared users.channelSections.channels.bulkUpdate users.channelSections.create
users.channelSections.delete users.channelSections.update users.deleteNameRecording users.deletePhoto users.endFocus users.prefs.set users.prefs.setNotifications users.profile.set users.scheduledStatus.delete
users.scheduledStatus.set users.setFocus users.setNameRecording users.setPhoto users.setPresence workflows.runs.cancel workflows.steps.press workflows.steps.submit workflows.triggers.connect workflows.triggers.trip
windows.handOver windows.take windows.takeBack
`

// guestsNot are the methods refused to a guest, by the error each answers;
// a name ending in "." is every method that begins with it and changes
// something. The methods that only read are named whole.
var guestsNot = map[string]string{
	// Slack's conversations.create, archive and kick: "A team preference
	// prevents the authenticated user from …".
	"restricted_action": `conversations.archive conversations.unarchive conversations.kick conversations.mpimToPrivate
		conversations.startOver conversations.inviteShared agents.conversations.create agents.conversations.archive
		team.autoReplies.save team.autoReplies.remove team.channelPrefixes.add team.channelPrefixes.remove team.channelPrefixes.list
		workflows.create workflows.update workflows.delete workflows.duplicate workflows.publish workflows.unpublish workflows.setPhoto workflows.featured. workflows.bookmarks.
		workflows.triggers.create workflows.triggers.update workflows.triggers.delete workflows.triggers.permissions.
		apps.managedInstall apps.managed. users.channelSections.share users.channelSections.shareLink`,
	"not_authorized":    `conversations.rename`,
	"permission_denied": `usergroups.create usergroups.update usergroups.disable usergroups.enable usergroups.users.update`,
	"no_permission":     `apps.connectManager apps.disconnectManager`,
	// The account types keep deleting messages, one's own too, from guests.
	"cant_delete_message": `chat.delete`,
	"user_is_restricted": `admin. agents.conversations. apps. assistant.threads. bridges. calls. chat.appendStream chat.startStream chat.stopStream chat.unfurl
		conversations.join conversations.setTopic conversations.setPurpose conversations.retention.set conversations.acceptSharedInvite
		conversations.approveSharedInvite conversations.declineSharedInvite conversations.ignoreSharedInvite users.blockedInviters.remove
		conversations.externalInvitePermissions.set conversations.inviteSharedDM users.shareContact
		conversations.inviteSharedLink conversations.disableSharedInviteLink
		conversations.requestSharedInvite. dialog.open emoji.add emoji.remove entity. files.remote. files.sharedPublicURL files.revokePublicURL functions. canvases.setTemplate
		imports. oauth.v2. openid. team.externalTeams.disconnect team.profile.set tooling.tokens.rotate users.invites. views. workspaces.` +
		// Those that only read: the workspace's administration, apps looked
		// after, invitations, bridges and imports, and what its members know
		// of it — who looks after it and how long what is said is kept.
		` admin.analytics.channels.activity admin.analytics.channels.metadata admin.analytics.getFile admin.analytics.members.activity
		admin.analytics.members.metadata admin.analytics.messages.activity admin.analytics.messages.metadata admin.apps.approved.list
		admin.apps.config.lookup admin.apps.permissions.list admin.apps.requests.list admin.apps.restricted.list admin.auth.policy.getEntities
		admin.barriers.list admin.conversations.getCustomRetention admin.conversations.getTeams admin.conversations.lookup
		admin.conversations.restrictAccess.listGroups admin.conversations.search admin.discovery.list admin.dlp.alerts.list admin.dlp.rules.list
		admin.emoji.list admin.frontline.get admin.inviteRequests.approved.list admin.inviteRequests.denied.list admin.inviteRequests.list
		admin.legalHolds.list admin.logs.list admin.roles.listAssignments admin.settings.get admin.teams.admins.list admin.teams.list
		admin.teams.owners.list admin.teams.settings.info admin.usergroups.fetch admin.usergroups.listChannels admin.idpGroups.list admin.idpGroups.members admin.users.getExpiration
		admin.users.list admin.users.session.getSettings admin.users.session.list admin.workflows.permissions.lookup admin.workflows.search
		admin.workspace.deletion admin.workspace.ownership admin.export.list admin.export.schedule.get workspaces.about analytics.members apps.collaborators.list apps.manifest.export bridges.channels bridges.info
		conversations.requestSharedInvite.list conversations.retention.info imports.info imports.list imports.people.list oauth.v2.ask
		team.accessLogs team.billableInfo team.externalTeams.list team.integrationLogs users.invites.accounts users.invites.list users.invites.links`,
}

// guestRules decide by a call's arguments whether a guest may make it; single
// is a guest of one channel.
var guestRules = map[string]func(w *web, ctx context.Context, me caller, single bool, call *slackapi.Call) error{
	"conversations.create": privateMadeByMany,
	"conversations.invite": privateForMany,
	"conversations.leave":  privateForMany,
	"conversations.open":   (*web).guestOpens,
	// Adding people to a direct message opens the group of them all.
	"conversations.addToDirect": (*web).guestAddsToDirect,
	// A guest sets no reminder for someone else, nor in a channel.
	"reminders.add": func(_ *web, _ context.Context, _ caller, _ bool, call *slackapi.Call) error {
		if arg(call, "channel") != "" {
			return slackapi.Refuse("cannot_add_others")
		}
		return nil
	},
}

var guestsMayNow = map[string]bool{}

func init() {
	for _, name := range strings.Fields(guestsMay) {
		guestsMayNow[name] = true
	}
}

// guestRule is what decides a method for a guest: nil where they may call it
// as anyone does, else what refuses them or what they ask.
func guestRule(name string, reads bool) func(w *web, ctx context.Context, me caller, single bool, call *slackapi.Call) error {
	if guestsMayNow[name] {
		return nil
	}
	if rule, ok := guestRules[name]; ok {
		return rule
	}
	code, named := guestRefusal(name, reads)
	if !named && reads {
		return nil
	}
	return func(*web, context.Context, caller, bool, *slackapi.Call) error { return slackapi.Refuse(code) }
}

// guestRefusal is the error a guest's call of a method gets, and whether
// guestsNot names the method (a prefix only one that changes something).
func guestRefusal(name string, reads bool) (string, bool) {
	best, code := "", "user_is_restricted"
	for refusal, names := range guestsNot {
		for _, one := range strings.Fields(names) {
			prefix := strings.HasSuffix(one, ".")
			if one == name || prefix && !reads && strings.HasPrefix(name, one) && len(one) > len(best) {
				if one == name {
					return refusal, true
				}
				best, code = one, refusal
			}
		}
	}
	return code, best != ""
}

// guarded puts the guests' rule in front of every method it decides, and
// behind every method what keeps those they don't see out of its answer —
// in front of every reading one, what refuses asking of them
// (guests_hidden.go).
func (w *web) guarded(api *slackapi.API) {
	for _, name := range api.Names() {
		reads, _ := api.Effect(name)
		rule := guestRule(name, reads)
		// A method called as nobody (an app proving itself) is no one's.
		if !api.Personal(name) {
			continue
		}
		api.After(name, w.hiddenFromGuest)
		if reads {
			api.Around(name, func(ctx context.Context, call *slackapi.Call) (slackapi.Result, bool, error) {
				err := w.unseenAsked(ctx, name, call)
				return nil, err != nil, err
			})
		}
		if rule == nil {
			continue
		}
		api.Around(name, func(ctx context.Context, call *slackapi.Call) (slackapi.Result, bool, error) {
			me, single, guest, err := w.guestCalling(ctx, call)
			if err == nil && guest {
				err = rule(w, ctx, me, single, call)
			}
			return nil, err != nil, err
		})
	}
}

// guestCalling is a call's caller where a guest makes it, with whether they
// are a guest of one channel alone. A caller not yet known is left to the
// method, which answers what keeps them out.
func (w *web) guestCalling(ctx context.Context, call *slackapi.Call) (caller, bool, bool, error) {
	me, role, err := w.roleCalling(ctx, call)
	if err != nil || !isGuest(role) {
		return me, false, false, err
	}
	return me, role == "single_channel_guest", true, nil
}

// roleCalling is a call's caller, a person, with their role in the
// workspace the call names (team_id), else their first; no role for an
// app's bot, the messenger's own calls, another server's person, and a
// caller not yet known (the method answers what keeps them out). A method
// that only reads brings nobody in who never came, as finding their role
// would: they have none yet, and the method answers them as it does
// (users.theme.get, which a page asks before it draws).
func (w *web) roleCalling(ctx context.Context, call *slackapi.Call) (caller, string, error) {
	var me caller
	switch as := call.As.(type) {
	case caller:
		if as.bot != "" || as.remote != "" || as.itself && call.Token == nil || as.user.PK == 0 {
			return caller{}, "", nil
		}
		me = as
	case nil:
		if !call.Authed || call.Person.UserID == "" {
			return caller{}, "", nil
		}
		if reads, _ := w.api.Effect(call.Method); reads {
			if came, err := w.people.came(ctx, call.Person.UserID); err != nil || !came {
				return caller{}, "", nil
			}
		}
		found, err := w.people.caller(ctx, call)
		if err != nil {
			return caller{}, "", nil
		}
		me = found
	default:
		return caller{}, "", nil
	}
	if team := arg(call, "team_id"); team != "" {
		if there, ok := me.in(team); ok {
			me.workspace = there
		}
	}
	role, err := me.data.RoleIn(ctx, me.workspace.ID, me.user.PK)
	return me, role, err
}

// privateForMany lets a guest of many channels add people to a private
// channel they are in, and leave one; nothing else.
func privateForMany(w *web, ctx context.Context, me caller, single bool, call *slackapi.Call) error {
	if !single {
		channel, err := w.conversation(ctx, me, call)
		if err != nil || channel.Kind == "private" {
			// One not found is the method's to answer.
			return nil
		}
	}
	return slackapi.Refuse("user_is_restricted")
}

// privateMadeByMany lets a guest of many channels make a private channel
// where the workspace's owners let them — the account types do as they begin —;
// no other channel.
func privateMadeByMany(w *web, ctx context.Context, me caller, single bool, call *slackapi.Call) error {
	if !single && flag(call, "is_private") {
		set, err := settingsOf(ctx, me.data, me.workspace.ID)
		if err != nil || set.GuestPrivate {
			return err
		}
	}
	return slackapi.Refuse("restricted_action")
}

// guestOpens lets a guest open direct messages only with people they share
// a channel with, and with an app's bot; a group's only as a guest of many
// channels. One they have already they open again.
func (w *web) guestOpens(ctx context.Context, me caller, single bool, call *slackapi.Call) error {
	if arg(call, "channel") != "" {
		return nil
	}
	named, others := 0, []int64{}
	for _, id := range listed(call, "users") {
		if id == me.user.ID {
			continue
		}
		named++
		pk, kind, err := me.data.UserPK(ctx, id)
		if errors.Is(err, store.ErrNotFound) {
			// Whom there is none of is the method's to answer.
			return nil
		} else if err != nil {
			return err
		}
		if kind != "bot" {
			others = append(others, pk)
		}
	}
	if single && named > 1 {
		return slackapi.Refuse("restricted_action")
	}
	// One they have already — a member may start one with any guest — they
	// open again.
	var had error
	if len(others) == 1 {
		_, had = me.data.DirectMessage(ctx, me.workspace.Org, me.user.PK, others[0])
	} else {
		_, had = me.data.GroupMessage(ctx, me.workspace.Org, append([]int64{me.user.PK}, others...))
	}
	if had == nil && len(others) > 0 {
		return nil
	} else if !errors.Is(had, store.ErrNotFound) {
		return had
	}
	mates, err := me.data.ChannelMates(ctx, me.user.PK, others)
	if err != nil {
		return err
	}
	for _, pk := range others {
		if !mates[pk] {
			return slackapi.Refuse("user_not_visible")
		}
	}
	return nil
}

// guestAdded refuses adding a guest to a channel where the permissions by role
// keep it from the caller: a guest into a public channel, and a guest of one
// channel into a private one, are an administrator's to add (cant_invite); a
// guest of one channel already in one goes in no other (ura_max_channels) — an
// administrator makes them a guest of many first. Anyone else anyone in the
// channel adds, as a guest of many into a private one.
func guestAdded(ctx context.Context, me caller, admin bool, channel store.Channel, person store.Person) (string, error) {
	if !isGuest(person.Role) {
		return "", nil
	}
	single := person.Role == "single_channel_guest"
	if single {
		if elsewhere, err := me.data.InOtherChannel(ctx, person.PK, channel.PK); err != nil || elsewhere {
			return "ura_max_channels", err
		}
	}
	if !admin && (channel.Kind == "public" || single) {
		return "cant_invite", nil
	}
	return "", nil
}
