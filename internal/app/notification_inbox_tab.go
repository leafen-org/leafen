package app

import (
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A read of a person's inbox keeps a tab of it: their own notices only or
// every update of the workspace (scope), in a state — in the inbox, unread
// there, archived —, and of one kind or of every kind (?kind=). Its total is
// how many the tab holds, so an app that tells a person how many mentions
// they haven't read asks for that tab and reads its total, never the list to
// its end to count it; GET /notifications reads a tab across the person's
// workspaces in one answer (notification_inbox_across.go).

// notificationInboxKinds are the kinds a notification is of, as its table
// holds them to.
var notificationInboxKinds = []string{"mention", "comment", "link", "page_edit", "system", "reminder", "invite", "access_request"}

type notificationInboxTab struct {
	personalOnly bool
	state        string
	// kind is the one kind it keeps, "" for every one.
	kind string
}

// condition is the SQL the tab keeps a person's notifications by, of the
// table unaliased, with what params binds.
func (tab notificationInboxTab) condition() string {
	return notificationInboxStateCondition(tab.state) + " AND ({:kind} = '' OR [[kind]] = {:kind})"
}

// params binds a read of the tab's notifications of a person in a workspace,
// without those that tell only of values they don't see (closedInboxNotices).
func (tab notificationInboxTab) params(app core.App, workspaceID, userID string) (dbx.Params, error) {
	closed, err := closedInboxNotices(app, userID, workspaceID)
	return dbx.Params{"workspaceId": workspaceID, "userId": userID, "personalOnly": tab.personalOnly, "kind": tab.kind,
		"closedNotices": closed}, err
}

// readNotificationInboxKind reads a tab's kind as asked: one of the kinds,
// or none for every one.
func readNotificationInboxKind(raw string) (string, error) {
	kind := strings.TrimSpace(raw)
	if kind != "" && !slices.Contains(notificationInboxKinds, kind) {
		return "", refuse(errNotificationInboxInvalid, "kind is one of %s, or left out for every kind, not %q",
			strings.Join(notificationInboxKinds, ", "), kind)
	}
	return kind, nil
}

// readNotificationInboxTab reads a tab as asked (?scope=, ?state=, ?kind=;
// every update of the workspace, in the inbox, of every kind when left out)
// and how many of it a window lists (?limit=).
func readNotificationInboxTab(rawLimit, scope, state, rawKind string) (int, notificationInboxTab, error) {
	limit, err := notificationInboxLimit(rawLimit)
	if err != nil {
		return 0, notificationInboxTab{}, err
	}
	kind, err := readNotificationInboxKind(rawKind)
	if err != nil {
		return 0, notificationInboxTab{}, err
	}
	if scope == "" {
		scope = notificationInboxScopeAll
	}
	if state == "" {
		state = notificationInboxStateInbox
	}
	switch {
	case scope != notificationInboxScopeAll && scope != notificationInboxScopePersonal:
		return 0, notificationInboxTab{}, refuse(errNotificationInboxInvalid, "scope is %s or %s, not %q",
			notificationInboxScopeAll, notificationInboxScopePersonal, scope)
	case state != notificationInboxStateInbox && state != notificationInboxStateUnread && state != notificationInboxStateArchived:
		return 0, notificationInboxTab{}, refuse(errNotificationInboxInvalid, "state is %s, %s or %s, not %q",
			notificationInboxStateInbox, notificationInboxStateUnread, notificationInboxStateArchived, state)
	}
	return limit, notificationInboxTab{personalOnly: scope == notificationInboxScopePersonal, state: state, kind: kind}, nil
}
