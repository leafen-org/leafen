package app

import (
	"database/sql"
	"errors"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A task database's row is followed, as Notion's (seen 2026-12-05 in Chrome
// at 1440 in its Business trial, two accounts, the task tracker's rows and a
// plain database's beside it), for all updates, important updates — every
// comment and a change to its status, assignee or due date — or replies and
// @mentions: important updates take the place a plain database's rows give
// all comments. The person who makes a task follows it for important
// updates, and so does each person put in its assignee: a comment on the
// task with no mention reached the assignee's inbox and the task's "알림 받기"
// read "중요" for them, where a plain database's person property, or a
// mention in the row's text, left the bell at "멘션" and no comment came.
// A level stored for the other kind of database — all comments on a task,
// important updates on a database that is no longer one — reads as its
// kind's counterpart, so nobody stops hearing a comment they followed.

const databaseRowNotificationImportantUpdates = "important_updates"

// databaseRowSourceID is the data source a row or a database template's page belongs to.
func databaseRowSourceID(app core.App, rowID string) (string, error) {
	sourceID := ""
	err := app.DB().NewQuery(`SELECT [[data_source_id]] FROM {{leafen_database_rows}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": rowID}).Row(&sourceID)
	if errors.Is(err, sql.ErrNoRows) {
		err = app.DB().NewQuery(`SELECT [[data_source_id]] FROM {{leafen_database_templates}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": rowID}).Row(&sourceID)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return sourceID, err
}

// databaseRowIsTask reports whether a row or template belongs to a task database.
func databaseRowIsTask(app core.App, rowID string) (bool, error) {
	sourceID, err := databaseRowSourceID(app, rowID)
	if err != nil || sourceID == "" {
		return false, err
	}
	roles, err := loadDatabaseTaskRoles(app, sourceID)
	return roles.Enabled, err
}

// databaseRowOfferedLevels are the levels a row's "알림 받기" offers, in its menu's order.
func databaseRowOfferedLevels(task bool) []string {
	if task {
		return []string{databaseRowNotificationAllUpdates, databaseRowNotificationImportantUpdates, databaseRowNotificationRepliesAndMentions}
	}
	return []string{databaseRowNotificationAllUpdates, pageNotificationAllComments, databaseRowNotificationRepliesAndMentions}
}

// databaseRowEffectiveLevel is a stored level as its row's kind reads it.
func databaseRowEffectiveLevel(stored string, task bool) string {
	switch {
	case task && stored == pageNotificationAllComments:
		return databaseRowNotificationImportantUpdates
	case !task && stored == databaseRowNotificationImportantUpdates:
		return pageNotificationAllComments
	}
	return stored
}

// databaseRowNotificationState is a level stored for a row as its row's kind
// reads it, with the levels the row offers: the row's "알림 받기" and its
// page's discussions bell, read by the row's address or its page's, say the
// same.
func databaseRowNotificationState(app core.App, rowID, stored string) (string, []string, error) {
	task, err := databaseRowIsTask(app, rowID)
	if err != nil {
		return "", nil, err
	}
	return databaseRowEffectiveLevel(stored, task), databaseRowOfferedLevels(task), nil
}

// databaseRowCreatorLevel is the level the person who makes a row follows it at.
func databaseRowCreatorLevel(app core.App, rowID string) (string, error) {
	task, err := databaseRowIsTask(app, rowID)
	if err != nil || !task {
		return pageNotificationAllComments, err
	}
	return databaseRowNotificationImportantUpdates, nil
}

// followTaskAsAssignee has a person put in a task's assignee follow it for
// important updates, unless they already follow it as much or more.
func followTaskAsAssignee(app core.App, workspaceID, rowID, userID string, now time.Time) error {
	stored, err := loadDatabaseRowNotificationLevel(app, rowID, userID)
	if err != nil || slices.Contains([]string{databaseRowNotificationAllUpdates, databaseRowNotificationImportantUpdates}, stored) {
		return err
	}
	return saveDatabaseRowNotificationLevel(app, workspaceID, rowID, userID, databaseRowNotificationImportantUpdates, now)
}

// databaseTaskImportantProperty reports whether a property is one a task's important updates name: its status, assignee or due date.
func databaseTaskImportantProperty(roles databaseTaskRoles, propertyID string) bool {
	return roles.Enabled && propertyID != "" &&
		(propertyID == roles.StatusPropertyID || propertyID == roles.AssigneePropertyID || propertyID == roles.DueDatePropertyID)
}
