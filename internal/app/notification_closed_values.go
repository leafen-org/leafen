package app

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Some notices tell of a value a database page holds: that it changed, that
// it names the person, that its date is near, that someone spoke of it. Such a
// notice is told to who sees the value under its property's access rule
// (database_value_sight.go), as it stands when the notice is read, not when it
// was made: closed to them since, the notice is in no list and no count of
// theirs, and goes out in no mail; opened again, it is there again, as they
// left it. A notice of several values' changes tells of those they see, and
// names no other's property.
//
// A stored notice is asked about by its ID (shownNotificationSubjects,
// authorizeStoredNotice), so whatever lists or sends notices asks this with it.

var errNoticeUnnamed = errors.New("a stored notice is asked about by its ID")

// valueNotice is a stored notice as what it tells of is read.
type valueNotice struct {
	ID          string `db:"id"`
	ActivityKey string `db:"activity_key"`
	CommentID   string `db:"comment_id"`
	Target      string `db:"target"`
	// Changes are a row change notice's (databaseRowNoticeChanges).
	Changes string `db:"changes"`
}

// valueNoticeColumns reads a valueNotice, and valueNoticeSQL keeps the notices
// that may tell of a value.
const valueNoticeColumns = `[[id]], [[activity_key]], [[comment_id]], [[target]],
	CASE WHEN [[activity_key]] LIKE '` + databaseRowUpdateActivityPrefix + `%' THEN [[preview_spans]] ELSE '' END AS [[changes]]`

const valueNoticeSQL = `([[comment_id]] != '' OR [[activity_key]] LIKE '` + databaseRowUpdateActivityPrefix + `%'
	OR [[activity_key]] LIKE '` + databasePersonActivityPrefix + `%' OR [[activity_key]] LIKE '` + deadlineActivityPrefix + `%'
	OR [[activity_key]] LIKE '` + reminderActivityPrefix + `%')`

// closedNotices are those of some stored notices that tell only of values the
// reader doesn't see.
func closedNotices(app core.App, readerID string, ids []string) (map[string]bool, error) {
	if slices.Contains(ids, "") {
		return nil, errNoticeUnnamed
	}
	if ruled, err := anyPropertyAccessRule(app); err != nil || !ruled || len(ids) == 0 {
		return nil, err
	}
	notices := []valueNotice{}
	if err := app.DB().NewQuery(`
		SELECT ` + valueNoticeColumns + ` FROM {{leafen_notifications}}
		WHERE ` + notificationIDListSQL("ids") + ` AND ` + valueNoticeSQL,
	).Bind(dbx.Params{"ids": notificationIDList(ids)}).All(&notices); err != nil {
		return nil, err
	}
	return closedOf(app, readerID, notices)
}

// closedInboxNotices are the notices of a person's in a workspace that tell
// only of values they don't see, as a JSON list: none is a line of their
// inbox, stands with one or is counted there (notificationTabNoticeSQL).
func closedInboxNotices(app core.App, readerID, workspaceID string) (string, error) {
	ruled := false
	if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_database_property_access}} WHERE [[workspace_id]] = {:id})`).
		Bind(dbx.Params{"id": workspaceID}).Row(&ruled); err != nil || !ruled {
		return "[]", err
	}
	notices := []valueNotice{}
	if err := app.DB().NewQuery(`
		SELECT ` + valueNoticeColumns + ` FROM {{leafen_notifications}} INDEXED BY [[idx_leafen_notifications_user_activity]]
		WHERE [[workspace_id]] = {:workspace} AND [[user_id]] = {:reader} AND ` + valueNoticeSQL,
	).Bind(dbx.Params{"workspace": workspaceID, "reader": readerID}).All(&notices); err != nil {
		return "[]", err
	}
	closed, err := closedOf(app, readerID, notices)
	if err != nil {
		return "[]", err
	}
	ids := make([]string, 0, len(closed))
	for _, notice := range notices {
		if closed[notice.ID] {
			ids = append(ids, notice.ID)
		}
	}
	return notificationIDList(ids), nil
}

func closedOf(app core.App, readerID string, notices []valueNotice) (map[string]bool, error) {
	told, gone, err := noticeValues(app, notices)
	if err != nil {
		return nil, err
	}
	closed, sight := map[string]bool{}, newDatabaseValueSight(app, readerID)
	for id, rowID := range gone {
		every, err := sight.showsEvery(rowID)
		if err != nil {
			return nil, err
		}
		closed[id] = !every
	}
	for id, values := range told {
		seen := false
		for _, value := range values {
			shown, err := sight.shows(value.RowID, value.PropertyID)
			if err != nil {
				return nil, err
			}
			if seen = seen || shown; seen {
				break
			}
		}
		if !seen {
			closed[id] = true
		}
	}
	return closed, nil
}

// noticeValues are the values each notice tells of, by its ID, none for a
// notice of anything else; and the database pages of the notices of a deadline
// or a reminder gone since, its date changed: which property held it is no
// longer known, so they are told to who sees all the page's values.
func noticeValues(app core.App, notices []valueNotice) (told map[string][]databaseValuePlace, gone map[string]string, err error) {
	told = map[string][]databaseValuePlace{}
	comments, dated := []string{}, map[string][]string{}
	for _, notice := range notices {
		kind, rest, _ := strings.Cut(notice.ActivityKey, ":")
		row, more, _ := strings.Cut(rest, ":")
		switch {
		case notice.CommentID != "":
			comments = append(comments, notice.CommentID)
		case kind+":" == databaseRowUpdateActivityPrefix:
			changes, _ := decodeDatabaseRowNoticeChanges(notice.Changes)
			for _, change := range changes.Changes {
				told[notice.ID] = append(told[notice.ID], databaseValuePlace{RowID: row, PropertyID: change.PropertyID})
			}
		case kind+":" == databasePersonActivityPrefix:
			property, _, _ := strings.Cut(more, ":")
			told[notice.ID] = []databaseValuePlace{{RowID: row, PropertyID: property}}
		case kind+":" == deadlineActivityPrefix, kind+":" == reminderActivityPrefix:
			dated[row] = append(dated[row], notice.ID)
		}
	}
	on, err := commentValues(app, comments)
	if err != nil {
		return nil, nil, err
	}
	for _, notice := range notices {
		if value, found := on[notice.CommentID]; found {
			told[notice.ID] = []databaseValuePlace{value}
		}
	}
	gone, err = datedNoticeValues(app, notices, dated, told)
	return told, gone, err
}

// datedNoticeValues adds the dates the deadlines' and the reminders' notices
// tell of, and answers the notices of those gone, by their database page:
// dated names the notices by their deadline or reminder.
func datedNoticeValues(
	app core.App, notices []valueNotice, dated map[string][]string, told map[string][]databaseValuePlace,
) (map[string]string, error) {
	if len(dated) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(dated))
	for id := range dated {
		ids = append(ids, id)
	}
	kept := []struct {
		ID       string `db:"id"`
		RowID    string `db:"row_id"`
		Property string `db:"property"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[row_id]], [[property_id]] AS [[property]] FROM {{leafen_deadline_notices}} WHERE ` + notificationIDListSQL("ids") + `
		UNION ALL
		SELECT [[id]], [[block_id]] AS [[row_id]],
			CASE WHEN [[reminder_key]] LIKE '` + databaseDateReminderKeyPrefix + `%'
				THEN substr([[reminder_key]], length('` + databaseDateReminderKeyPrefix + `') + length([[block_id]]) + 2) ELSE '' END AS [[property]]
		FROM {{leafen_reminders}} WHERE ` + notificationIDListSQL("ids"),
	).Bind(dbx.Params{"ids": notificationIDList(ids)}).All(&kept); err != nil {
		return nil, err
	}
	for _, one := range kept {
		// A reminder in a page's text is of no value.
		if property, _, _ := strings.Cut(one.Property, "|"); property != "" {
			for _, id := range dated[one.ID] {
				told[id] = []databaseValuePlace{{RowID: one.RowID, PropertyID: property}}
			}
		}
		delete(dated, one.ID)
	}
	left, gone := map[string]bool{}, map[string]string{}
	for _, noticeIDs := range dated {
		for _, id := range noticeIDs {
			left[id] = true
		}
	}
	for _, notice := range notices {
		if row := notificationItemOf(notice.Target); left[notice.ID] && row != "" {
			gone[notice.ID] = row
		}
	}
	return gone, nil
}

// authorizeStoredNotice is whether the person may be told now of what a
// notice kept for them is about (authorizeNotificationSubject), and of the
// value it tells of.
func authorizeStoredNotice(app core.App, userID string, notice notificationSubjectRef) error {
	if err := authorizeNotificationSubject(app, userID, notice.PageID, notice.Target); err != nil {
		return err
	}
	closed, err := closedNotices(app, userID, []string{notice.ID})
	if err != nil {
		return err
	}
	if closed[notice.ID] {
		return permissionDenied()
	}
	return nil
}

// authorizeValueNotice is whether the person may be told now of a value of a
// database page: a notice still to be made.
func authorizeValueNotice(app core.App, userID, pageID, rowID, propertyID string) error {
	if err := authorizeNotificationSubject(app, userID, pageID, databaseRowPageTarget(rowID)); err != nil {
		return err
	}
	shown, err := databaseValueShown(app, userID, rowID, propertyID)
	if err == nil && !shown {
		return permissionDenied()
	}
	return err
}

// rowChangeNotice is a row change notice as it is read: the properties'
// names its line holds and the changes kept with it.
type rowChangeNotice struct {
	ActivityKey    string
	Preview, Spans *string
}

// rowChangeNoticesShown takes out of row change notices the changes of values
// their reader doesn't see, and out of their lines those properties' names. A
// notice that keeps no changes, made before notices did, names none where the
// reader doesn't see every property of its page.
func rowChangeNoticesShown(app core.App, readerID string, notices []rowChangeNotice) {
	ruled, err := anyPropertyAccessRule(app)
	// dropped read: unread, every row change notice goes without its names and changes, which may be closed ones
	if err == nil && !ruled {
		return
	}
	sight, names := newDatabaseValueSight(app, readerID), map[string]string{}
	for _, notice := range notices {
		rest, isChange := strings.CutPrefix(notice.ActivityKey, databaseRowUpdateActivityPrefix)
		if !isChange {
			continue
		}
		row, _, _ := strings.Cut(rest, ":")
		kept, keeps := decodeDatabaseRowNoticeChanges(*notice.Spans)
		shown, closed, failed := databaseRowNoticeChanges{Changes: []databaseRowNoticeChange{}}, false, err != nil
		if !keeps && !failed {
			every, sightErr := sight.showsEvery(row)
			failed, closed = sightErr != nil, !every
		}
		for _, change := range kept.Changes {
			seen, sightErr := sight.shows(row, change.PropertyID)
			failed = failed || sightErr != nil
			if seen {
				shown.Changes = append(shown.Changes, change)
			} else {
				closed = true
			}
		}
		if !failed && !closed {
			continue
		}
		*notice.Preview, *notice.Spans = "", ""
		if encoded, encodeErr := json.Marshal(shown); !failed && keeps && encodeErr == nil {
			*notice.Spans = string(encoded)
			*notice.Preview = strings.Join(changedPropertyNames(app, shown.Changes, names), ", ")
		}
	}
}

// changedPropertyNames are the names the changes' properties have now, as
// read into names before.
func changedPropertyNames(app core.App, changes []databaseRowNoticeChange, names map[string]string) []string {
	said := []string{}
	for _, change := range changes {
		name, read := names[change.PropertyID]
		if !read {
			// dropped read: a line's words only; unread, the property goes unnamed
			_, _ = queryRow(app.DB().NewQuery(`SELECT [[name]] FROM {{leafen_database_properties}} WHERE [[id]] = {:id}`).
				Bind(dbx.Params{"id": change.PropertyID}), &name)
			names[change.PropertyID] = name
		}
		if name != "" && !slices.Contains(said, name) {
			said = append(said, name)
		}
	}
	return said
}
