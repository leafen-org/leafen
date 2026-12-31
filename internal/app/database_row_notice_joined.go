package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A person's edits to one row go on one notice for each of its followers, not
// one for every saved keystroke, and what each change does to the last notice
// the follower has of them goes by one rule:
//
//   - unread, the notice takes in a change that comes within ten minutes of
//     the one before it, and the count stays as it was;
//   - read, it takes in one that comes within five, and comes again as a new
//     one: unread, at the top, with a push and a mail of its own. Joined to a
//     read line in silence, the change was in no count, dot or title, and went
//     unseen;
//   - later than that, or past one archived, which stays in the archive with
//     what it says, the change begins a line of its own;
//   - a change that only puts values back to what they were as the notice
//     began takes them out of it, with nothing new to tell; nothing left, the
//     notice goes.
//
// The time goes from the notice's last change. It went by the clock's tens of
// minutes before, so two changes seconds apart were two lines over one of them.
const (
	rowNoticeJoinsUnreadMillis = 10 * 60 * 1000
	rowNoticeJoinsReadMillis   = 5 * 60 * 1000
)

// databaseRowNoticesPrefix heads the keys of the notices of a person's
// changes of a row, each followed by what began it (keyFor).
func databaseRowNoticesPrefix(rowID, actorID string) string {
	return databaseRowUpdateActivityPrefix + rowID + ":" + actorID
}

// heldRowNotice is a follower's notice a row's change joins, as it stands
// before it; the zero value for none.
type heldRowNotice struct {
	ID          string `db:"id"`
	UserID      string `db:"user_id"`
	ActivityKey string `db:"activity_key"`
	Spans       string `db:"preview_spans"`
	ReadAt      int64  `db:"read_at"`
	OccurredAt  int64  `db:"occurred_at"`
}

// loadHeldRowNotices reads the notice each follower has that a change told
// now joins.
func loadHeldRowNotices(
	app core.App, fanout databaseRowFollowerFanout, followers []string, now int64,
) (map[string]heldRowNotice, error) {
	rows, prefix := []heldRowNotice{}, databaseRowNoticesPrefix(fanout.RowID, fanout.ActorID)
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[user_id]], [[activity_key]], [[preview_spans]], [[read_at]], [[occurred_at]] FROM {{leafen_notifications}}
		WHERE [[workspace_id]] = {:workspaceId} AND [[user_id]] IN (SELECT [[value]] FROM json_each({:users}))
			AND [[activity_key]] >= {:from} AND [[activity_key]] < {:to} AND [[archived_at]] = 0
		ORDER BY [[occurred_at]], [[id]]
	`).Bind(dbx.Params{
		"workspaceId": fanout.WorkspaceID, "users": notificationIDList(followers), "from": prefix + ":", "to": prefix + ";",
	}).All(&rows); err != nil {
		return nil, err
	}
	last := make(map[string]heldRowNotice, len(rows))
	for _, row := range rows {
		last[row.UserID] = row
	}
	for userID, held := range last {
		joins := int64(rowNoticeJoinsUnreadMillis)
		if held.ReadAt != 0 {
			joins = rowNoticeJoinsReadMillis
		}
		if now-held.OccurredAt > joins {
			delete(last, userID)
		}
	}
	return last, nil
}

// keyFor is the key of the notice the change goes on: the one it joins, or
// one of its own.
func (held heldRowNotice) keyFor(fanout databaseRowFollowerFanout) string {
	if held.ID != "" {
		return held.ActivityKey
	}
	return databaseRowNoticesPrefix(fanout.RowID, fanout.ActorID) + ":" + fanout.ID
}

// joined is what the notice says with one more change of the row.
func (held heldRowNotice) joined(seen []databaseRowNoticeChange) databaseRowNoticeChanges {
	kept, _ := decodeDatabaseRowNoticeChanges(held.Spans)
	return joinDatabaseRowNoticeChanges(kept, seen)
}

// settleHeldRowNotice says whether a change is told, and whether as the same
// notice or anew. One that only takes changes out of the notice is written
// here, with nothing to tell.
func settleHeldRowNotice(
	app core.App, workspaceID string, held heldRowNotice, item *plannedDatabaseRowNotification,
	notice databaseRowNoticeChanges, seen []databaseRowNoticeChange, now int64,
) (bool, error) {
	stands := make(map[string]bool, len(notice.Changes))
	for _, change := range notice.Changes {
		stands[change.PropertyID] = true
	}
	for _, change := range seen {
		if stands[change.PropertyID] {
			item.Anew = held.ID != "" && held.ReadAt != 0
			return true, nil
		}
	}
	if held.ID == "" {
		return false, nil
	}
	query := `UPDATE {{leafen_notifications}} SET [[preview]] = {:preview}, [[preview_spans]] = {:spans}, [[updated_at]] = {:now} WHERE [[id]] = {:id}`
	params := dbx.Params{"id": held.ID, "preview": item.Preview, "spans": item.PreviewSpans, "now": now}
	if len(notice.Changes) == 0 {
		query, params = `DELETE FROM {{leafen_notifications}} WHERE [[id]] = {:id}`, dbx.Params{"id": held.ID}
	}
	if _, err := app.DB().NewQuery(query).Bind(params).Execute(); err != nil {
		return false, err
	}
	noteInboxesOf(app, workspaceID, []string{item.UserID})
	return false, nil
}
