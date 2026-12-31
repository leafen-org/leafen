package app

import (
	"context"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// notionAdminAnalyticsUserColumns are the user activity report's columns.
var notionAdminAnalyticsUserColumns = []string{
	"workspace_id", "start_date", "end_date", "user_id", "name", "email", "current_role", "current_teamspaces",
	"page_views", "page_edits", "active_days", "last_recorded_activity_at",
}

// notionAdminAnalyticsUserRole names someone's place in the workspace as the
// report does.
func notionAdminAnalyticsUserRole(role string, restricted bool) string {
	switch {
	case role == workspaceRoleOwner:
		return "owner"
	case role == workspaceRoleGuest:
		return "page_guest"
	case restricted:
		return "restricted_member"
	}
	return "member"
}

// writeNotionAdminUserActivity gives a row for everyone in the workspace now
// and each guest of its pages, whether they did anything or not, the most
// active first as the analytics screen lists them. Views, edits and the last
// activity are the ones the screen's member list counts.
func writeNotionAdminUserActivity(
	ctx context.Context, app core.App, workspaceID string, report notionAdminAnalyticsReport, window notionAdminAnalyticsWindow,
	write func(row []any) error,
) error {
	publicWorkspaceID, err := notionCompatibleWorkspaceID(workspaceID)
	if err != nil {
		return err
	}
	editDay, params := workspaceAnalyticsDaySQL("[[created_at]]", window.workspaceAnalyticsWindow)
	for name, value := range window.params(workspaceID) {
		params[name] = value
	}
	people := []struct {
		UserID     string `db:"user_id"`
		Name       string `db:"name"`
		Email      string `db:"email"`
		Role       string `db:"role"`
		Restricted bool   `db:"restricted"`
		Views      int    `db:"views"`
		Edits      int    `db:"edits"`
		ActiveDays int    `db:"active_days"`
		LastSeen   string `db:"last_seen"`
		LastEdit   int64  `db:"last_edit"`
	}{}
	if err := app.DB().NewQuery(`
		WITH [[person]] AS (
			SELECT [[user_id]], MIN([[guest]]) AS [[guest]], MAX([[role]] = '` + workspaceRoleOwner + `') AS [[owner]]
			FROM (` + workspaceAnalyticsPeopleSQL + `) GROUP BY [[user_id]]
		), [[viewed]] AS (
			SELECT [[user_id]], SUM([[views]]) AS [[views]], MAX([[last_viewed_at]]) AS [[last_seen]]
			FROM {{leafen_workspace_analytics_member_daily}}
			WHERE [[workspace_id]] = {:workspaceId} AND ` + notionAdminAnalyticsDaysSQL + ` GROUP BY [[user_id]]
		), [[edited]] AS (
			SELECT [[actor_id]] AS [[user_id]], COUNT(*) AS [[edits]], MAX([[created_at]]) AS [[last_edit]]
			FROM {{leafen_page_history_versions}} WHERE ` + notionAdminAnalyticsEditsSQL() + ` GROUP BY [[actor_id]]
		), [[active]] AS (
			SELECT [[user_id]], COUNT(DISTINCT [[day]]) AS [[days]] FROM (
				SELECT [[user_id]], MIN([[day]], {:toDay}) AS [[day]] FROM {{leafen_workspace_analytics_member_daily}}
				WHERE [[workspace_id]] = {:workspaceId} AND ` + notionAdminAnalyticsDaysSQL + `
				UNION
				SELECT [[actor_id]], ` + editDay + ` FROM {{leafen_page_history_versions}} WHERE ` + notionAdminAnalyticsEditsSQL() + `
			) GROUP BY [[user_id]]
		)
		SELECT [[person]].[[user_id]], COALESCE([[user]].[[name]], '') AS [[name]], COALESCE([[user]].[[email]], '') AS [[email]],
			CASE WHEN [[person]].[[owner]] THEN '` + workspaceRoleOwner + `' WHEN [[person]].[[guest]] THEN '` + workspaceRoleGuest + `'
				ELSE '` + workspaceRoleMember + `' END AS [[role]],
			` + workspaceRestrictedMemberSQL("{:workspaceId}", "[[person]].[[user_id]]") + ` AS [[restricted]],
			COALESCE([[viewed]].[[views]], 0) AS [[views]], COALESCE([[edited]].[[edits]], 0) AS [[edits]],
			COALESCE([[active]].[[days]], 0) AS [[active_days]],
			COALESCE([[viewed]].[[last_seen]], '') AS [[last_seen]], COALESCE([[edited]].[[last_edit]], 0) AS [[last_edit]]
		FROM [[person]]
		JOIN {{users}} [[user]] ON [[user]].[[id]] = [[person]].[[user_id]]
		LEFT JOIN [[viewed]] ON [[viewed]].[[user_id]] = [[person]].[[user_id]]
		LEFT JOIN [[edited]] ON [[edited]].[[user_id]] = [[person]].[[user_id]]
		LEFT JOIN [[active]] ON [[active]].[[user_id]] = [[person]].[[user_id]]
		ORDER BY COALESCE([[viewed]].[[views]], 0) + COALESCE([[edited]].[[edits]], 0) DESC,
			LOWER(COALESCE([[user]].[[name]], '') || COALESCE([[user]].[[email]], '')), [[person]].[[user_id]]
	`).WithContext(ctx).Bind(params).Bind(map[string]any{"toDay": window.ToDay}).All(&people); err != nil {
		return err
	}
	teamspaces, err := notionAdminAnalyticsTeamspacesOf(ctx, app, workspaceID, report.ReaderID)
	if err != nil {
		return err
	}
	for _, person := range people {
		userID, err := notionCompatibleUserID(person.UserID)
		if err != nil {
			return err
		}
		last := workspaceAnalyticsInstant(person.LastSeen)
		if person.LastEdit > 0 {
			last = workspaceAnalyticsLater(last, time.UnixMilli(person.LastEdit).UTC().Format(time.RFC3339Nano))
		}
		names := teamspaces[person.UserID]
		if names == nil {
			names = []string{}
		}
		if err := write([]any{
			publicWorkspaceID, report.StartDate, report.EndDate, userID, person.Name, person.Email,
			notionAdminAnalyticsUserRole(person.Role, person.Restricted), names,
			person.Views, person.Edits, person.ActiveDays, last,
		}); err != nil {
			return err
		}
	}
	return nil
}

// notionAdminAnalyticsTeamspacesOf are the names of the live teamspaces each
// person of the workspace is in, themselves or by a group: those the report's
// account is told of, as the people's list names them to it.
func notionAdminAnalyticsTeamspacesOf(ctx context.Context, app core.App, workspaceID, readerID string) (map[string][]string, error) {
	told, err := notionAdminAnalyticsTeamspaceNames(ctx, app, workspaceID, readerID)
	if err != nil {
		return nil, err
	}
	rows := []struct {
		UserID string `db:"user_id"`
		ID     string `db:"id"`
	}{}
	err = app.DB().NewQuery(`
		SELECT DISTINCT [[joined]].[[user_id]], [[teamspace]].[[name]], [[teamspace]].[[id]] FROM (
			SELECT [[person]].[[user_id]], [[member]].[[teamspace_id]] FROM (` + workspaceAnalyticsPeopleSQL + `) [[person]]
			JOIN {{leafen_teamspace_members}} [[member]] ON [[member]].[[workspace_id]] = {:workspaceId} AND [[member]].[[deleted_at]] = 0
				AND ([[member]].[[principal_type]] = 'user' AND [[member]].[[principal_id]] = [[person]].[[user_id]]
					OR [[member]].[[principal_type]] = 'group' AND [[member]].[[principal_id]] IN (` +
		workspaceGroupsOfSQL("{:workspaceId}", "[[person]].[[user_id]]") + `))
			WHERE [[person]].[[guest]] = 0
		) [[joined]]
		JOIN {{leafen_teamspaces}} [[teamspace]] ON [[teamspace]].[[id]] = [[joined]].[[teamspace_id]]
			AND [[teamspace]].[[deleted_at]] = 0 AND [[teamspace]].[[archived_at]] = 0
		ORDER BY [[joined]].[[user_id]], [[teamspace]].[[name]], [[teamspace]].[[id]]
	`).WithContext(ctx).Bind(map[string]any{"workspaceId": workspaceID}).All(&rows)
	if err != nil {
		return nil, err
	}
	named := map[string][]string{}
	for _, row := range rows {
		if name, ok := told[row.ID]; ok {
			named[row.UserID] = append(named[row.UserID], name)
		}
	}
	return named, nil
}
