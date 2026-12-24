package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

// revokeWorkspaceMembershipsInTransaction takes several people's
// memberships of a workspace away together, as
// revokeWorkspaceMembershipInTransaction takes one's: each membership goes,
// each gets the job that settles the workspace's rooms (found again by the
// same request id), the workspace's sharing cursor moves, and their places
// in it go with them (clearWorkspacePlacesAfterLeaving) — in a few
// statements for them all. One at a time it was a dozen statements a
// person: an app put in the trash took its three hundred people out of its
// workspace in some four thousand, more than a second and a half on a small
// server. The owner the workspace names, should they be among them, goes
// the one way that hands the workspace on first. Those no longer members
// are passed over.
func revokeWorkspaceMembershipsInTransaction(txApp core.App, actorID, workspaceID string, userIDs []string) error {
	if len(userIDs) == 0 {
		return nil
	}
	named, err := loadWorkspacePermissionOwner(txApp, workspaceID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	together := make([]string, 0, len(userIDs))
	for _, userID := range userIDs {
		if userID != "" && userID == named {
			if _, err := takeOutOfWorkspaceInTransaction(txApp, actorID, workspaceID, userID); err != nil {
				return err
			}
			continue
		}
		together = append(together, userID)
	}
	if len(together) == 0 {
		return nil
	}
	leaving, err := json.Marshal(together)
	if err != nil {
		return err
	}
	removed := []string{}
	if err := txApp.DB().NewQuery(`
		DELETE FROM {{leafen_workspace_memberships}}
		WHERE [[workspace_id]] = {:workspaceId} AND [[role]] = {:role}
			AND [[user_id]] IN (SELECT [[value]] FROM json_each({:users}))
		RETURNING [[user_id]]
	`).Bind(dbx.Params{"workspaceId": workspaceID, "role": workspaceRoleMember, "users": string(leaving)}).Column(&removed); err != nil {
		return err
	}
	noteWorkspaceSetChanges(together...)
	appsChangedWithWorkspacePeople(txApp, workspaceID)
	if len(removed) == 0 {
		return nil
	}
	now := time.Now().UTC()
	cursor, err := advanceWorkspacePermissionCursor(txApp, workspaceID, now.UnixMilli())
	if err != nil {
		return err
	}
	type revocationJob struct {
		ID          string `json:"id"`
		RequestID   string `json:"requestId"`
		RequestHash string `json:"requestHash"`
		UserID      string `json:"userId"`
		Payload     string `json:"payload"`
	}
	jobs := make([]revocationJob, 0, len(removed))
	for _, userID := range removed {
		payload, requestHash, err := encodeWorkspaceMembershipRevocationPayload(workspaceID, userID, cursor)
		if err != nil {
			return err
		}
		jobs = append(jobs, revocationJob{ID: security.RandomString(15), RequestID: workspaceMembershipRevocationRequestID(workspaceID, userID),
			RequestHash: requestHash, UserID: userID, Payload: payload})
	}
	encodedJobs, err := json.Marshal(jobs)
	if err != nil {
		return err
	}
	// A job an earlier leaving left under the same request id is queued
	// again for this one, as the one-person way updates it.
	if _, err := txApp.DB().NewQuery(`
		INSERT INTO {{leafen_jobs}}
			([[id]],[[owner]],[[workspace_id]],[[request_id]],[[request_hash]],[[kind]],[[page_id]],
			 [[status]],[[error_code]],[[diagnostic_reference]],[[not_before]],[[created]],[[updated]],
			 [[payload_json]],[[cursor]],[[processed_items]],[[total_items]],[[attempt]],[[max_attempts]],[[chunk_count]])
		SELECT json_extract([[value]], '$.id'),{:owner},{:workspaceId},json_extract([[value]], '$.requestId'),
			json_extract([[value]], '$.requestHash'),{:kind},json_extract([[value]], '$.userId'),
			'queued','','',{:notBefore},{:created},{:updated},
			json_extract([[value]], '$.payload'),{:cursor},0,1,0,0,0
		FROM json_each({:jobs}) WHERE true
		ON CONFLICT ([[owner]],[[request_id]]) DO UPDATE SET
			[[workspace_id]]=excluded.[[workspace_id]],[[request_hash]]=excluded.[[request_hash]],[[kind]]=excluded.[[kind]],
			[[page_id]]=excluded.[[page_id]],[[status]]='queued',[[error_code]]='',[[diagnostic_reference]]='',
			[[not_before]]=excluded.[[not_before]],[[updated]]=excluded.[[updated]],[[payload_json]]=excluded.[[payload_json]],
			[[cursor]]=excluded.[[cursor]],[[processed_items]]=0,[[total_items]]=1,[[attempt]]=0,
			[[max_attempts]]=0,[[chunk_count]]=0
	`).Bind(dbx.Params{
		"owner": actorID, "workspaceId": workspaceID, "kind": workspaceMembershipRevocationJobKind,
		"notBefore": now.Add(durableJobReadyDelay).UnixMilli(), "created": now.UnixMilli(), "updated": now.UnixMilli(),
		"cursor": strconv.Itoa(cursor), "jobs": string(encodedJobs),
	}).Execute(); err != nil {
		return err
	}
	return clearWorkspacePlacesAfterLeaving(txApp, workspaceID, workspaceLeftRemoved, removed...)
}
