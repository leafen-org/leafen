package app

import (
	"encoding/json"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Who left a workspace, when and how: taken out of it, gone by themselves, or
// made a guest of its organization. The first two leave behind what the
// workspace's page rules gave them (page_rule_closings.go); one made a guest
// keeps it, as whoever made them one may mean them to go on with what they
// are named on. Someone who is a member again hasn't left.
//
// Before this was kept, leaving left the rules' shares standing. An update
// closes those of whoever was taken out or left and tells the workspace's
// owner, who may open them again; where it can't know, or they were made a
// guest, it closes nothing and the owner chooses (left_people_update.go,
// left_people_pages.go). Asks is what the owner is shown, ChosenAt when they
// chose.

const workspaceLeftMembersTable = "leafen_workspace_left_members"

const (
	// How someone left; "" where nothing says.
	workspaceLeftRemoved = "removed"
	workspaceLeftBySelf  = "left"
	workspaceLeftDemoted = "demoted"
	// They didn't leave: rows a rule names them on weren't open to them where
	// the workspace moved from (workspace_move_rules_in.go).
	workspaceMovedClosed = "moved"

	// What the owner is shown of them: rows an update closed, or rows open to
	// them still.
	workspaceLeftAsksClosed = "closed"
	workspaceLeftAsksOpen   = "open"
)

func ensureNativeWorkspaceLeftMembersSchema(app core.App) error {
	for _, statement := range []string{
		`CREATE TABLE {{leafen_workspace_left_members}} (
			[[workspace_id]] TEXT NOT NULL REFERENCES {{leafen_workspaces}} ([[id]]) ON DELETE CASCADE,
			[[user_id]] TEXT NOT NULL REFERENCES {{users}} ([[id]]) ON DELETE CASCADE,
			[[left_at]] INTEGER NOT NULL DEFAULT 0 CHECK ([[left_at]] >= 0),
			[[way]] TEXT NOT NULL DEFAULT '' CHECK ([[way]] IN ('', 'removed', 'left', 'demoted', 'moved')),
			[[asks]] TEXT NOT NULL DEFAULT '' CHECK ([[asks]] IN ('', 'closed', 'open')),
			[[chosen_by]] TEXT NOT NULL DEFAULT '',
			[[chosen_at]] INTEGER NOT NULL DEFAULT 0 CHECK ([[chosen_at]] >= 0),
			PRIMARY KEY ([[workspace_id]], [[user_id]])
		)`,
		`CREATE INDEX {{idx_leafen_workspace_left_members_user}} ON {{leafen_workspace_left_members}} ([[user_id]])`,
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	if err := trackInstanceProductExportSourceRevisions(app, workspaceLeftMembersTable); err != nil {
		return err
	}
	if err := ensurePageRuleClosingsTable(app); err != nil {
		return err
	}
	return validateNativeWorkspaceLeftMembersSchema(app)
}

func validateNativeWorkspaceLeftMembersSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT
		(SELECT COUNT(*) FROM pragma_table_info('leafen_workspace_left_members')
			WHERE [[name]] IN ('workspace_id', 'user_id', 'left_at', 'way', 'asks', 'chosen_by', 'chosen_at') AND [[notnull]] = 1)
		+ (SELECT COUNT(*) FROM pragma_table_info('leafen_page_rule_closings')
			WHERE [[name]] IN ('page_id', 'person_id', 'workspace_id', 'role', 'named_by', 'closed_at') AND [[notnull]] = 1)`).Row(&columns); err != nil {
		return err
	}
	if columns != 13 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}

// takeOutOfWorkspaceInTransaction is revokeWorkspaceMembershipInTransaction
// for someone another takes out.
func takeOutOfWorkspaceInTransaction(txApp core.App, actorID, workspaceID, userID string) (workspaceMembershipRevocationAdmission, error) {
	return revokeWorkspaceMembershipInTransaction(txApp, actorID, workspaceID, userID, workspaceLeftRemoved)
}

// noteWorkspaceLeaving keeps who leaves the workspace and how, in the write
// that takes their membership, and closes to them what its page rules gave
// but where they are made a guest. One taken out as a guest who came back and
// then left by themselves stays kept as taken out, when they were: a link made
// before that lets them in no more for it (workspace_taken_out.go).
func noteWorkspaceLeaving(app core.App, workspaceID, way string, userIDs []string) error {
	leaving, err := json.Marshal(userIDs)
	if err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	if _, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_workspace_left_members}} ([[workspace_id]], [[user_id]], [[left_at]], [[way]])
		SELECT {:workspaceId}, [[id]], {:now}, {:way} FROM {{users}} WHERE [[id]] IN (SELECT [[value]] FROM json_each({:users}))
		ON CONFLICT ([[workspace_id]], [[user_id]]) DO UPDATE SET
			[[left_at]] = CASE WHEN [[way]] = '` + workspaceLeftRemoved + `' AND excluded.[[way]] = '` + workspaceLeftBySelf + `' THEN [[left_at]] ELSE excluded.[[left_at]] END,
			[[way]] = CASE WHEN [[way]] = '` + workspaceLeftRemoved + `' AND excluded.[[way]] = '` + workspaceLeftBySelf + `' THEN [[way]] ELSE excluded.[[way]] END,
			[[asks]] = '', [[chosen_by]] = '', [[chosen_at]] = 0
	`).Bind(dbx.Params{"workspaceId": workspaceID, "now": now, "way": way, "users": string(leaving)}).Execute(); err != nil {
		return err
	}
	if way == workspaceLeftDemoted {
		return nil
	}
	left := make(map[string]int64, len(userIDs))
	for _, id := range userIDs {
		left[id] = now
	}
	if err := closePageRuleRows(app, workspaceID, left, now); err != nil {
		return err
	}
	notePageSharingChangedAfterCommit(app, workspaceID)
	return nil
}

// noteWorkspaceMemberIn has the workspace forget that someone left it, as they
// are a member, and gives them what its page rules give whom they name: at
// once, not at each row's next change.
func noteWorkspaceMemberIn(app core.App, workspaceID, userID string) error {
	params := dbx.Params{"workspaceId": workspaceID, "userId": userID}
	for _, statement := range []string{
		`DELETE FROM {{leafen_workspace_left_members}} WHERE [[workspace_id]] = {:workspaceId} AND [[user_id]] = {:userId}`,
		`DELETE FROM {{leafen_page_rule_closings}} WHERE [[person_id]] = {:userId} AND [[workspace_id]] = {:workspaceId}`,
	} {
		if _, err := app.DB().NewQuery(statement).Bind(params).Execute(); err != nil {
			return err
		}
	}
	databases, err := ruledDatabases(app, workspaceID)
	if err != nil || len(databases) == 0 {
		return err
	}
	for _, database := range databases {
		if err := reconcileDatabasePageRuleGrantsWithin(app, database.id, databasePageRuleScope{people: []string{userID}}); err != nil {
			return err
		}
	}
	notePageSharingChangedAfterCommit(app, workspaceID)
	return nil
}
