package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What waits unread on the start screen: the pages' count is the personal
// notices unread in the inboxes of the person's workspaces, as each inbox
// counts them. The workspaces whose inbox holds no unread personal notice
// are found in one read of the unread notices alone, and only the others
// are counted, so a person in many workspaces whose notices are mostly read
// doesn't have every inbox counted whole at each reading (each inbox's count
// reads all of its notices, the read ones too).
//
// A screen that reads its places again only because the server's apps
// changed — every open screen hears of that at once — asks with
// ?unread=false and keeps the counts it has: the change brought no notice,
// and counting at once for every person with the screen open made one
// install a burst of reads on the whole server.

// startScreenUnreadAsked reads ?unread: counted unless "false", with what is
// wrong with any other value.
func startScreenUnreadAsked(raw string) (bool, string) {
	switch raw {
	case "", "true":
		return true, ""
	case "false":
		return false, ""
	}
	return true, "unread is true, to count what waits unread at each place, or false for the places alone, not " + raw
}

// withoutStartScreenUnread leaves out every count of what waits unread, an
// installed app's that came with it too: asked for the places alone, the
// answer says of each that nothing is counted.
func withoutStartScreenUnread(here []accountStartScreenPlace) {
	for index := range here {
		here[index].Unread = 0
	}
}

// pagesUnread is how many personal notices wait unread in the inboxes of the
// person's workspaces, as each inbox counts them (notificationUnreadCount),
// counted only where one may wait (workspacesWithUnreadNotices).
// A person's own inbox counts among them, for someone in no workspace.
func pagesUnread(app core.App, userID string) (int, error) {
	settledOwnNotices(app, userID)
	members, guests, err := loadSwitcherWorkspaces(app, userID)
	if err != nil {
		return 0, err
	}
	ids := make([]string, 0, len(members)+len(guests))
	for _, row := range append(members, guests...) {
		// An app's own workspace isn't one the pages list.
		if row.AppInstallID == "" {
			ids = append(ids, row.ID)
		}
	}
	waiting, err := workspacesWithUnreadNotices(app, userID, append(ids, ownNoticeInbox))
	if err != nil {
		return 0, err
	}
	count := 0
	for _, workspaceID := range waiting {
		unread, err := notificationUnreadCount(app, userID, workspaceID, true)
		if isPermissionDenied(err) {
			continue
		}
		if err != nil {
			return 0, err
		}
		count += unread
	}
	return count, nil
}

// workspacesWithUnreadNotices are those of the workspaces where the person
// has a personal notice neither read nor archived, in the order named: the
// only ones whose inbox can count one unread, each found by the person's
// unread notices there alone (pageNoticesUnreadIndex), the first enough.
func workspacesWithUnreadNotices(app core.App, userID string, workspaceIDs []string) ([]string, error) {
	if len(workspaceIDs) == 0 {
		return nil, nil
	}
	encoded, err := json.Marshal(workspaceIDs)
	if err != nil {
		return nil, err
	}
	waiting := []string{}
	err = app.DB().NewQuery(`
		SELECT [[named]].[[value]] FROM json_each({:workspaces}) [[named]]
		WHERE EXISTS (SELECT 1 FROM {{leafen_notifications}} INDEXED BY [[` + pageNoticesUnreadIndex + `]]
			WHERE [[workspace_id]] = [[named]].[[value]] AND [[user_id]] = {:userId}
				AND [[read_at]] = 0 AND [[archived_at]] = 0 AND [[personal]] = 1)
		ORDER BY [[named]].[[key]]
	`).Bind(dbx.Params{"workspaces": string(encoded), "userId": userID}).Column(&waiting)
	return waiting, err
}
