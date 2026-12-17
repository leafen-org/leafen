package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Those following a database row page for its updates hear of a change by a
// fan-out: the change admits one record for each row it changed, in its own
// commit, and the notification runner tells the row's followers a slice at a
// time from where the last slice ended, after people's edits (write_lane.go).
// Every follower hears, however many there are, and the change doesn't wait
// on them. A slice is a hundred followers: a commit costs more to open and
// close than to tell twenty (2026-10-15).

const (
	databaseRowFanoutTurnLimit     = 4
	databaseRowFanoutFollowerLimit = 100
	databaseRowFanoutMaxRetryDelay = 15 * time.Minute
)

// databaseRowFollowerFanout is one changed row's news for its followers:
// the properties that changed, named to each follower who can see them.
type databaseRowFollowerFanout struct {
	ID              string `db:"id"`
	WorkspaceID     string `db:"workspace_id"`
	ContainerPageID string `db:"container_page_id"`
	RowID           string `db:"row_id"`
	DataSourceID    string `db:"data_source_id"`
	ActorID         string `db:"actor_id"`
	MutationID      string `db:"mutation_id"`
	ActivityKey     string `db:"activity_key"`
	PropertyIDsJSON string `db:"property_ids_json"`
	Cursor          string `db:"cursor"`
	Attempts        int    `db:"attempts"`
	CreatedAt       int64  `db:"created_at"`
	// ActorConnection names the integration the change was written through
	// (noticeConnection), which its followers' notices name.
	ActorConnection string `db:"actor_connection"`
}

// admitDatabaseRowFollowerFanouts records a change's fan-outs in its commit,
// in one statement: a change of a thousand rows wrote them a statement each,
// holding the write (2026-12-14).
func admitDatabaseRowFollowerFanouts(app core.App, plan databaseRowNotificationPlan, now int64) error {
	if len(plan.Fanouts) == 0 {
		return nil
	}
	type admitted struct {
		ID          string `json:"id"`
		RowID       string `json:"rowId"`
		SourceID    string `json:"sourceId"`
		ActivityKey string `json:"activityKey"`
		Properties  string `json:"properties"`
	}
	fanouts := make([]admitted, 0, len(plan.Fanouts))
	for _, fanout := range plan.Fanouts {
		digest := sha256.Sum256([]byte(strings.Join([]string{
			"database-row-fanout", plan.WorkspaceID, fanout.RowID, plan.MutationID,
		}, "\x00")))
		fanouts = append(fanouts, admitted{ID: hex.EncodeToString(digest[:16]), RowID: fanout.RowID, SourceID: fanout.DataSourceID,
			ActivityKey: fanout.ActivityKey, Properties: fanout.PropertyIDsJSON})
	}
	encoded, err := json.Marshal(fanouts)
	if err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_database_row_notification_fanouts}}
			([[id]], [[workspace_id]], [[container_page_id]], [[row_id]], [[data_source_id]], [[actor_id]],
			 [[mutation_id]], [[activity_key]], [[property_ids_json]], [[created_at]], [[updated_at]], [[actor_connection]])
		SELECT json_extract([[fanout]].[[value]], '$.id'), {:workspaceId}, {:pageId}, json_extract([[fanout]].[[value]], '$.rowId'),
			json_extract([[fanout]].[[value]], '$.sourceId'), {:actorId}, {:mutationId}, json_extract([[fanout]].[[value]], '$.activityKey'),
			json_extract([[fanout]].[[value]], '$.properties'), {:now}, {:now}, {:connection}
		FROM json_each({:fanouts}) AS [[fanout]] WHERE true
		ON CONFLICT ([[id]]) DO NOTHING
	`).Bind(dbx.Params{
		"fanouts": string(encoded), "workspaceId": plan.WorkspaceID, "pageId": plan.ContainerPageID,
		"actorId": plan.ActorID, "mutationId": plan.MutationID, "now": now, "connection": plan.Connection,
	}).Execute(); err != nil {
		return err
	}
	notifyCommentNotificationMaterializationAfterCommit(app)
	return nil
}

// runDatabaseRowFollowerFanouts tells one slice of followers for each of the
// fan-outs due, and reports whether more are due now and when the next is.
func runDatabaseRowFollowerFanouts(ctx context.Context, app core.App, now time.Time) (more bool, nextDue int64, err error) {
	nowMillis := now.UTC().UnixMilli()
	due := []databaseRowFollowerFanout{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[workspace_id]], [[container_page_id]], [[row_id]], [[data_source_id]], [[actor_id]],
			[[mutation_id]], [[activity_key]], [[property_ids_json]], [[cursor]], [[attempts]], [[actor_connection]], [[created_at]]
		FROM {{leafen_database_row_notification_fanouts}}
		INDEXED BY [[idx_leafen_database_row_notification_fanouts_due]]
		WHERE [[next_attempt_at]] <= {:now}
		ORDER BY [[next_attempt_at]], [[created_at]], [[id]] LIMIT {:limit}
	`).WithContext(ctx).Bind(dbx.Params{"now": nowMillis, "limit": databaseRowFanoutTurnLimit + 1}).All(&due); err != nil {
		return false, -1, err
	}
	more = len(due) > databaseRowFanoutTurnLimit
	if more {
		due = due[:databaseRowFanoutTurnLimit]
	}
	failures := []error{}
	for _, fanout := range due {
		if err := ctx.Err(); err != nil {
			return more, -1, err
		}
		left := false
		yieldToPeople(ctx)
		err := app.RunInTransaction(func(txApp core.App) error {
			var tellErr error
			left, tellErr = tellDatabaseRowFollowers(ctx, txApp, fanout, nowMillis)
			return tellErr
		})
		more = more || left
		if err == nil {
			continue
		}
		failures = append(failures, err)
		// A store busy or unavailable is no attempt: this fanout and the rest
		// stay as they were for the runner's turn after its wait (jobs_settle.go).
		if storePassing(err) {
			break
		}
		delay := min(time.Second<<min(fanout.Attempts, 10), databaseRowFanoutMaxRetryDelay)
		if _, retryErr := app.DB().NewQuery(`
			UPDATE {{leafen_database_row_notification_fanouts}}
			SET [[attempts]] = [[attempts]] + 1, [[next_attempt_at]] = {:next},
				[[error_code]] = {:code}, [[updated_at]] = {:now}
			WHERE [[id]] = {:id}
		`).WithContext(ctx).Bind(dbx.Params{
			"id": fanout.ID, "next": nowMillis + delay.Milliseconds(), "now": nowMillis,
			"code": errorCodeCommentNotificationMaterializationFailed,
		}).Execute(); retryErr != nil {
			failures = append(failures, retryErr)
		}
	}
	var next sql.NullInt64
	if err := app.DB().NewQuery(`
		SELECT MIN([[next_attempt_at]]) FROM {{leafen_database_row_notification_fanouts}}
	`).WithContext(ctx).Row(&next); err != nil {
		failures = append(failures, err)
	}
	nextDue = -1
	if next.Valid {
		nextDue = next.Int64
	}
	return more, nextDue, errors.Join(failures...)
}

// tellDatabaseRowFollowers tells the next slice of a row's followers of its
// change, naming to each only the changed properties they can see in the row
// as it is now — a task's important updates only its status, assignee and due
// date (database_row_task_follow.go) — and none who began following with the
// change or after it, as the assignee it named; the fan-out ends with its
// last follower. It reports whether followers remain.
func tellDatabaseRowFollowers(ctx context.Context, app core.App, fanout databaseRowFollowerFanout, now int64) (bool, error) {
	roles, err := loadDatabaseTaskRoles(app, fanout.DataSourceID)
	if err != nil {
		return false, err
	}
	// All updates hear of every change; on a task's row important updates,
	// and the all comments they read as, hear of its roles' changes.
	importantLevel, commentsLevel := databaseRowNotificationAllUpdates, databaseRowNotificationAllUpdates
	if roles.Enabled {
		importantLevel, commentsLevel = databaseRowNotificationImportantUpdates, pageNotificationAllComments
	}
	followed := []struct {
		UserID string `db:"user_id"`
		Level  string `db:"level"`
		Since  int64  `db:"updated_at"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[user_id]], [[level]], [[updated_at]] FROM {{leafen_page_notification_preferences}}
		INDEXED BY [[idx_leafen_page_notification_preferences_level]]
		WHERE [[page_id]] = {:rowId} AND [[level]] IN ({:all}, {:important}, {:comments}) AND [[user_id]] > {:cursor}
		ORDER BY [[user_id]] LIMIT {:limit}
	`).WithContext(ctx).Bind(dbx.Params{
		"rowId": fanout.RowID, "all": databaseRowNotificationAllUpdates, "important": importantLevel, "comments": commentsLevel,
		"cursor": fanout.Cursor, "limit": databaseRowFanoutFollowerLimit + 1,
	}).All(&followed); err != nil {
		return false, err
	}
	more := len(followed) > databaseRowFanoutFollowerLimit
	if more {
		followed = followed[:databaseRowFanoutFollowerLimit]
	}
	followers := make([]string, 0, len(followed))
	important := map[string]bool{}
	for _, follower := range followed {
		if fanout.CreatedAt > 0 && follower.Since >= fanout.CreatedAt {
			continue
		}
		followers = append(followers, follower.UserID)
		important[follower.UserID] = follower.Level != databaseRowNotificationAllUpdates
	}
	if len(followers) > 0 {
		changed, keptBefore, err := decodeDatabaseRowChangedProperties(fanout.PropertyIDsJSON)
		if err != nil {
			return false, err
		}
		properties, err := loadDatabaseRowNotificationProperties(app, map[string]struct{}{fanout.DataSourceID: {}})
		if err != nil {
			return false, err
		}
		stored, storedSpans, _, err := loadDatabaseRowNotificationValuesWithSpans(app, []string{fanout.RowID})
		if err != nil {
			return false, err
		}
		// What each follower's notice in this window says already, which this change joins.
		noticeIDs := make([]string, 0, len(followers))
		for _, userID := range followers {
			noticeIDs = append(noticeIDs, databaseRowNoticeID(fanout.WorkspaceID, userID, fanout.ActivityKey))
		}
		kept, err := loadDatabaseRowNoticeChanges(app, noticeIDs)
		if err != nil {
			return false, err
		}
		visibility := newDatabaseRowNotificationVisibility(app, []string{fanout.DataSourceID})
		row := &graphDatabaseRow{ID: fanout.RowID}
		plan := databaseRowNotificationPlan{
			ActorID: fanout.ActorID, WorkspaceID: fanout.WorkspaceID,
			ContainerPageID: fanout.ContainerPageID, MutationID: fanout.MutationID,
			Connection: fanout.ActorConnection,
		}
		for _, userID := range followers {
			if userID == fanout.ActorID {
				continue
			}
			seen := []databaseRowNoticeChange{}
			for _, change := range changed {
				property, known := properties[change.ID]
				if !known || important[userID] && !databaseTaskImportantProperty(roles, change.ID) {
					continue
				}
				if shown, err := visibility.sees(userID, property, row, stored[fanout.RowID]); err != nil {
					return false, err
				} else if shown {
					seen = append(seen, databaseRowNoticeChange{PropertyID: change.ID, Before: change.Before,
						After: databaseRowStoredValue(property.Type, stored[fanout.RowID][change.ID], storedSpans[fanout.RowID][change.ID])})
				}
			}
			if len(seen) == 0 {
				continue
			}
			item := plannedDatabaseRowNotification{RowID: fanout.RowID, UserID: userID, Kind: "page_edit", ActivityKey: fanout.ActivityKey}
			// Its changes joined to the ones its notice in this window keeps (none from a fan-out kept before
			// changes had their values); its line names their properties, for what says the notice in words.
			notice := databaseRowNoticeChanges{Changes: seen}
			if keptBefore {
				notice = joinDatabaseRowNoticeChanges(kept[databaseRowNoticeID(fanout.WorkspaceID, userID, fanout.ActivityKey)], seen)
				if encoded, err := json.Marshal(notice); err == nil {
					item.PreviewSpans = string(encoded)
				}
			}
			names := []string{}
			for _, change := range append(notice.Changes, seen...) {
				if name := properties[change.PropertyID].Name; !slices.Contains(names, name) {
					names = append(names, name)
				}
			}
			item.Preview = strings.Join(names, ", ")
			plan.Items = append(plan.Items, item)
		}
		if err := deliverDatabaseRowNotifications(ctx, app, plan, now); err != nil {
			return false, err
		}
	}
	if !more {
		_, err := app.DB().NewQuery(`DELETE FROM {{leafen_database_row_notification_fanouts}} WHERE [[id]] = {:id}`).
			WithContext(ctx).Bind(dbx.Params{"id": fanout.ID}).Execute()
		return false, err
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_database_row_notification_fanouts}}
		SET [[cursor]] = {:cursor}, [[attempts]] = 0, [[error_code]] = '', [[updated_at]] = {:now}
		WHERE [[id]] = {:id}
	`).WithContext(ctx).Bind(dbx.Params{"id": fanout.ID, "cursor": followed[len(followed)-1].UserID, "now": now}).Execute()
	return true, err
}
