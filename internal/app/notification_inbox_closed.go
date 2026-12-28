package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// An inbox left open while the person loses their way into a page — its
// share taken away, a database shared on its own taken back — keeps that
// page's notices where they stood, now naming no page ("사용 권한 없음")
// and opening nothing, until the inbox is read anew: what was told stays
// where it was, and the person sees why it went quiet. A read of a tab says
// which of the person's notices in the stretch it lists they can't open now
// (WithoutAccess); an open inbox reading itself again keeps those it already
// shows (useUpdatesPanelController.ts), and an inbox opened anew shows none
// of them, as the list never holds them.

// splitNotificationInboxRows parts a window's notifications into those the
// person still sees (shownNotificationSubjects) and those whose page or item
// they can't open now.
func splitNotificationInboxRows(
	app core.App, principalID, workspaceID string, rows []storedNotificationInboxRecord,
) (kept, closed []storedNotificationInboxRecord, err error) {
	notices := make([]notificationSubjectRef, 0, len(rows))
	for _, row := range rows {
		notices = append(notices, notificationSubjectRef{ID: row.ID, PageID: row.PageID, Target: row.Target})
	}
	shown, err := shownNotificationSubjects(app, principalID, workspaceID, notices)
	if err != nil {
		return nil, nil, err
	}
	kept = make([]storedNotificationInboxRecord, 0, len(rows))
	for index, row := range rows {
		if shown[index] {
			kept = append(kept, row)
		} else {
			closed = append(closed, row)
		}
	}
	return kept, closed, nil
}

// closedNotificationIDs names, newest first and at most limit of them, the
// closed notices (read newest first) in the stretch a page of a tab lists:
// up to its last one when more follow, all of them when none do.
func closedNotificationIDs(closed []storedNotificationInboxRecord, listed []storedNotificationInboxRecord, hasMore bool, limit int) []string {
	ids := []string{}
	for _, row := range closed {
		if len(ids) == limit {
			break
		}
		if hasMore && len(listed) > 0 {
			last := listed[len(listed)-1]
			if row.OccurredAt < last.OccurredAt || (row.OccurredAt == last.OccurredAt && row.ID < last.ID) {
				break
			}
		}
		ids = append(ids, row.ID)
	}
	return ids
}
