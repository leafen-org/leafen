package app

import "strings"

// A person's inbox is one rule wherever their notices are listed, counted,
// read or sent on: the app's inbox and its unread count, the workspace list's
// and the desktop app's badges, the desktop app's notices, an agent's inbox
// (leafen_inbox), and the push, mail and Slack messages a new notice becomes.
// Its notices are those meant for the person — a mention, a reply in a
// discussion they wrote in or were mentioned in, a comment on a page they
// follow, a task given them, a share, a request, a reminder, Leafen's own
// notices — that are shown (notificationShownSQL) and are lines of the inbox
// rather than of their workspace's updates (notificationInInboxSQL). Everyone
// who sees a page also has a notification of each comment on it, as workspace
// activity: it is in no inbox, and tells no one (an agent's inbox once listed
// others' comments on a page the person had never opened as unread while
// the app's inbox showed none of them).

// personInboxSQL keeps, of a person's notifications, their inbox's;
// notification prefixes the table's columns. Its read state is the inbox's
// own (read_at), whoever reads it.
func personInboxSQL(notification string) string {
	return inboxNoticeSQL(notification, notification+"[[personal]] = 1")
}

// notificationTabNoticeSQL keeps an inbox list's notifications whatever their
// state: their inbox's with {:personalOnly} set, as the app asks, and without
// it workspace activity too. {:closedNotices} are those the person sees none
// of (closedInboxNotices).
func notificationTabNoticeSQL(notification string) string {
	return inboxNoticeSQL(notification, "({:personalOnly} = 0 OR "+notification+"[[personal]] = 1) AND "+
		notification+"[[id]] NOT IN (SELECT [[value]] FROM json_each({:closedNotices}))")
}

func inboxNoticeSQL(notification, personal string) string {
	return "(" + personal + " AND " + notificationShownSQL(notification) + " AND " + notificationInInboxSQL(notification) + ")"
}

// personInboxTells says whether a new notification goes on from the person's
// inbox as a push, a mail or a Slack message: one meant for them (a notice of
// Leafen's own that brings its own mail is in the inbox but not meant this
// way) that is a line of their inbox, not of their workspace's updates.
func personInboxTells(projection productNotificationProjection) bool {
	return projection.Personal && !strings.HasPrefix(projection.PageID, pagePermissionNoticePrefix)
}
