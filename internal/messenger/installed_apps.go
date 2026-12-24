package messenger

import (
	"net/http"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/meant"
)

// What an app installed on the server may do in the messenger as a person
// who let it: what is their own and they can take back is open — writing
// included, where guests or a joined Slack read it too, as apps write once
// installed (the person is told so when they let it in); what can't be taken
// back, changes where others are or what they may, invites people from outside
// or goes on by itself in their name asks them each time, in words of the
// messenger's (AppQuestion); keys, administration, the live line and whatever
// has the server go out to an address are never an app's — nor what looks after
// apps and their triggers, reads the drive's spreadsheets for a workflow's
// step, or hands someone's contact to whoever reads a conversation, nor the
// messenger's own methods the Web API gives apps no counterpart of: following a
// list item, its history, a channel's bookmarked workflows, adding people to
// a direct message with its history, bringing files to another server's canvas,
// comments said later and sections shared with others. A method in neither
// list is closed, so one forgotten opens nothing.

var appsMay = map[string]bool{}

const openToApps = `
activity.feed activity.mark api.test apps.list apps.threads.list assistant.search.context assistant.search.info auth.teams.list auth.test blocks.validate
bookmarks.add bookmarks.edit bookmarks.list bookmarks.remove bots.info calls.info migration.exchange
canvases.copy canvases.create canvases.edit canvases.getContent canvases.info canvases.sections.lookup canvases.setTemplate
canvases.versions.get canvases.versions.list canvases.versions.restore
chat.deleteAttachment chat.deleteScheduledMessage chat.getPermalink chat.infos chat.notifyAnyway chat.scheduledMessages.list chat.sentMessages.list client.counts client.dms
conversations.canvases.create conversations.close conversations.create conversations.history conversations.info conversations.join conversations.leave
conversations.links conversations.list conversations.mark conversations.markAll conversations.members conversations.open conversations.replies conversations.retention.info conversations.rules
conversations.tabs.add conversations.tabs.list conversations.tabs.remove conversations.tabs.rename conversations.tabs.reorder conversations.tabs.setHidden
conversations.tabs.setPostUpdates
dnd.endDnd dnd.endSnooze dnd.info dnd.setSnooze dnd.teamInfo drafts.create drafts.delete drafts.list drafts.update emoji.list
files.addresses files.comments.add files.comments.edit files.edit files.comments.list files.comments.resolve files.getUploadURLExternal files.info files.infos
files.list files.listDeleted files.reactions.add
files.reactions.list files.reactions.remove files.restore files.revokePublicURL
huddles.list links.cards links.reach pins.add pins.list pins.remove reactions.add reactions.get reactions.list reactions.remove
reminders.add reminders.complete reminders.delete reminders.info reminders.list search.all search.files search.messages
slackLists.columns.edit slackLists.create slackLists.download.get slackLists.download.start slackLists.import slackLists.info slackLists.items.archive slackLists.items.assigned
slackLists.items.create slackLists.items.info slackLists.items.list slackLists.items.move slackLists.items.update slackLists.update
slackLists.versions.get slackLists.versions.list slackLists.versions.restore slackLists.views.edit stars.add stars.list stars.remove
subscriptions.thread.add subscriptions.thread.get subscriptions.thread.getView subscriptions.thread.mark subscriptions.thread.remove
team.billing.info team.info team.preferences.list team.prefs.get team.profile.get todos.create todos.list todos.remove todos.update usergroups.list usergroups.users.list
users.channelSections.channels.bulkUpdate users.channelSections.create users.channelSections.delete users.channelSections.list users.channelSections.update
users.conversations users.endFocus users.getPresence users.identity users.info users.infos users.list users.lookupByEmail users.prefs.get users.prefs.set users.prefs.setNotifications
users.profile.get users.profile.set users.scheduledStatus.delete users.scheduledStatus.list users.scheduledStatus.set users.setActive users.setFocus users.setPhoto users.setPresence users.theme.get
workflows.create workflows.duplicate workflows.featured.add workflows.featured.list workflows.featured.remove workflows.featured.set workflows.info workflows.list workflows.responses
workflows.runs.cancel workflows.runs.list workflows.runs.waiting workflows.setPhoto workflows.steps.press workflows.steps.submit workflows.triggers.trip workflows.update`

const askedOfApps = `
canvases.access.delete canvases.access.set canvases.delete chat.delete conversations.archive conversations.invite conversations.kick conversations.mpimToPrivate conversations.rename
conversations.retention.set
conversations.unarchive emoji.add emoji.remove files.comments.delete files.delete files.sharedPublicURL files.sharing.limit links.share slackLists.access.delete slackLists.access.set slackLists.delete slackLists.items.delete slackLists.items.deleteMultiple
usergroups.create usergroups.disable usergroups.enable usergroups.update usergroups.users.update users.deletePhoto
users.invites.extend users.invites.link users.invites.resend users.invites.revoke users.invites.revokeAll users.invites.send workflows.delete workflows.publish workflows.unpublish`

// writtenOutside say something where guests or a joined Slack may read it:
// open to an installed app and an agent's key alike, as apps write once let in
// — their person said yes to it once, as they let them in, and asking at every
// message would leave them no use.
const writtenOutside = `
chat.meMessage chat.postEphemeral chat.postMessage chat.scheduleMessage chat.shareMessage chat.update
conversations.setPurpose conversations.setTopic files.completeUploadExternal files.share`

func init() {
	for _, name := range strings.Fields(openToApps + writtenOutside) {
		appsMay[name] = true
	}
	for _, name := range strings.Fields(askedOfApps) {
		appsMay[name] = false
	}
}

// AppsSay is what letting an installed app change things in the messenger
// as a person means beyond the words of the question, as the person reads
// it before they let the app and after: it posts in their name without
// asking each time, in channels where guests or a linked Slack read too.
// Reading says nothing more.
func AppsSay(may account.AppMay) meant.Line {
	if may != account.AppChanges {
		return meant.Line{}
	}
	return meant.MessengerWritesInYourName
}

// AppRule says what an installed app may do with a request on the
// messenger's routes as a person who let it use the messenger.
func AppRule(request *http.Request) account.AppRule {
	path := request.URL.Path
	if method, ok := strings.CutPrefix(path, Prefix+"api/"); ok {
		if open, listed := appsMay[method]; !listed {
			return account.AppClosed
		} else if open {
			return account.AppOpen
		}
		return account.AppAsks
	}
	// A file's, a picture's and an upload's address is signed for whoever was
	// given it.
	for _, signed := range []string{"files/", "photos/", "name-recordings/", "emoji/", "upload/", "exports/"} {
		if strings.HasPrefix(path, Prefix+signed) {
			return account.AppOpen
		}
	}
	return account.AppClosed
}
