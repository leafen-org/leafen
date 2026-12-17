package app

import (
	"encoding/json"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An app's workspace an administrator kept when they removed the app ("keep
// the data as ordinary workspaces") became one of its owner's workspaces,
// listed among them and reached by their agents' connections for all of
// their workspaces. The Office Editor and Hangul Documents kept nothing in
// theirs: once the office took their place (office_engines_taken_from_apps.go)
// such a workspace, named for an app that is no more, is only an empty name
// in the list. So, once, each one nobody made anything in goes back out of
// sight as an app's workspace is — marked with the install it was the app's
// (app_install_id) again, as it was before the app was removed — and nothing
// in it goes: its people, pages, owner and permissions stay as they are, and
// clearing the mark lists it again. A connection for all of a person's
// workspaces reaches those they choose from, which leaves apps' workspaces
// out (userKeyPersonWorkspacesSQL): the line it gained for this one goes with
// the mark, and comes back by the same rule (keepUserKeyReachingAll) if the
// mark is cleared. The app's history says the office hid it
// ("workspace_hidden").
//
// A workspace someone made anything in stays listed as it is: a page or a
// database beside its People database, a file, a comment, a teamspace, an
// invitation, a member who came after the app was removed or changed since,
// its name, icon, domain, start page or settings changed, or a connection a
// person chose it for.

// officeEditorWorkspacePersonMadeSQL says someone made something in
// [[workspace]], the app's workspace of the install [[account]] names, the
// app removed at [[removed]].
var officeEditorWorkspacePersonMadeSQL = `(
	EXISTS (SELECT 1 FROM {{leafen_pages}} AS [[page]] WHERE [[page]].[[workspace]] = [[workspace]].[[id]]
		AND ` + workspaceArchiveTargetPageSQL("[[page]]") + `)
	OR EXISTS (SELECT 1 FROM {{leafen_data_sources}} AS [[source]] WHERE [[source]].[[workspace_id]] = [[workspace]].[[id]]
		AND [[source]].[[id]] NOT IN (SELECT [[data_source_id]] FROM {{leafen_workspace_people_databases}}
			WHERE [[workspace_id]] = [[workspace]].[[id]]))
	OR EXISTS (SELECT 1 FROM {{leafen_files}} WHERE [[workspace]] = [[workspace]].[[id]])
	OR EXISTS (SELECT 1 FROM {{leafen_comments}} WHERE [[workspace_id]] = [[workspace]].[[id]])
	OR EXISTS (SELECT 1 FROM {{leafen_teamspaces}} WHERE [[workspace_id]] = [[workspace]].[[id]])
	OR EXISTS (SELECT 1 FROM {{leafen_workspace_invitations}} WHERE [[workspace_id]] = [[workspace]].[[id]])
	OR EXISTS (SELECT 1 FROM {{leafen_workspace_invite_links}} WHERE [[workspace_id]] = [[workspace]].[[id]])
	OR EXISTS (SELECT 1 FROM {{leafen_workspace_name_invitations}} WHERE [[workspace_id]] = [[workspace]].[[id]])
	OR EXISTS (SELECT 1 FROM {{leafen_workspace_memberships}} WHERE [[workspace_id]] = [[workspace]].[[id]]
		AND MAX([[created]], [[updated]]) > [[removed]].[[at]])
	OR [[workspace]].[[name]] != COALESCE((SELECT [[name]] FROM {{users}} WHERE [[id]] = [[account]].[[user_id]]), '')
	OR [[workspace]].[[icon]] != '' OR [[workspace]].[[domain]] != '' OR [[workspace]].[[landing_page_id]] != ''
	OR [[workspace]].[[page_analytics_disabled]] OR [[workspace]].[[page_analytics_anonymous_tracking_disabled]]
	OR [[workspace]].[[people_directory_disabled]] OR [[workspace]].[[people_activity_disabled]]
	OR [[workspace]].[[people_hover_cards_disabled]] OR [[workspace]].[[workspace_digest_disabled]]
	OR [[workspace]].[[page_updates_digest_disabled]]
	OR EXISTS (SELECT 1 FROM {{leafen_workspace_settings_state}} WHERE [[workspace_id]] = [[workspace]].[[id]] AND [[revision]] != 0)
	OR EXISTS (SELECT 1 FROM {{leafen_mcp_connection_workspaces}} AS [[scope]]
		JOIN {{leafen_mcp_connections}} AS [[connection]] ON [[connection]].[[id]] = [[scope]].[[connection_id]]
		WHERE [[scope]].[[workspace_id]] = [[workspace]].[[id]] AND [[connection]].[[all_workspaces]] = 0
			AND [[connection]].[[app_install_id]] = '' AND [[connection]].[[revoked_at]] = 0)
)`

// officeEditorWorkspacesSQL selects the two apps' workspaces kept as ordinary
// ones — each by the app account an install made it with, retired as it was
// kept — with the install and when it was removed (0 when that isn't known,
// which makes every member one who came after it); where is more of it.
func officeEditorWorkspacesSQL(where string) string {
	return `SELECT [[workspace]].[[id]] AS [[workspace_id]], [[workspace]].[[organization]] AS [[organization]],
			substr([[account]].[[app_id]], ` + fmt.Sprint(len(appConnectionClientID)+1) + `) AS [[install_id]]
		FROM {{leafen_integration_accounts}} AS [[account]]
		JOIN {{leafen_workspaces}} AS [[workspace]] ON [[workspace]].[[id]] = [[account]].[[workspace_id]]
		JOIN (SELECT [[install_id]], MAX(CASE WHEN [[action]] = 'remove' THEN [[created]] ELSE 0 END) AS [[at]]
			FROM {{leafen_app_audit_events}} WHERE [[app_id]] IN ({:office}, {:hangul}) GROUP BY [[install_id]]) AS [[removed]]
			ON {:prefix} || [[removed]].[[install_id]] = [[account]].[[app_id]]
		WHERE [[account]].[[removed_at]] > 0 AND [[workspace]].[[deletion_job_id]] = ''
			AND [[workspace]].[[id]] NOT IN (SELECT [[workspace_id]] FROM {{leafen_app_workspaces}})
			AND ` + where + `
		ORDER BY [[workspace]].[[id]]`
}

type officeEditorWorkspace struct {
	WorkspaceID  string `db:"workspace_id"`
	Organization string `db:"organization"`
	InstallID    string `db:"install_id"`
}

func officeEditorWorkspaceParams() dbx.Params {
	return dbx.Params{"office": officeEngineAppIDs[0], "hangul": officeEngineAppIDs[1], "prefix": appConnectionClientID}
}

func hideOfficeEditorWorkspaces(app core.App) error {
	hidden := []officeEditorWorkspace{}
	if err := app.DB().NewQuery(officeEditorWorkspacesSQL(`[[workspace]].[[app_install_id]] = '' AND NOT ` + officeEditorWorkspacePersonMadeSQL)).
		Bind(officeEditorWorkspaceParams()).All(&hidden); err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	for _, workspace := range hidden {
		params := dbx.Params{"workspace": workspace.WorkspaceID, "install": workspace.InstallID, "now": now}
		if _, err := app.DB().NewQuery(`UPDATE {{leafen_workspaces}} SET [[app_install_id]] = {:install}
			WHERE [[id]] = {:workspace} AND [[app_install_id]] = ''`).Bind(params).Execute(); err != nil {
			return err
		}
		// The line a connection for all of a person's workspaces gained for it, which the rule for those leaves out now.
		if _, err := app.DB().NewQuery(`DELETE FROM {{leafen_mcp_connection_workspaces}} WHERE [[workspace_id]] = {:workspace}
			AND [[connection_id]] IN (SELECT [[id]] FROM {{leafen_mcp_connections}} WHERE [[all_workspaces]] = 1 AND [[app_install_id]] = '')`).
			Bind(params).Execute(); err != nil {
			return err
		}
		detail, err := json.Marshal(map[string]string{"by": "office", "workspaceId": workspace.WorkspaceID})
		if err != nil {
			return err
		}
		params["detail"] = string(detail)
		if _, err := app.DB().NewQuery(`INSERT INTO {{leafen_app_audit_events}}
			([[install_id]], [[app_id]], [[action]], [[actor_id]], [[detail_json]], [[created]])
			SELECT {:install}, [[app_id]], 'workspace_hidden', '', {:detail}, {:now} FROM {{leafen_app_audit_events}}
			WHERE [[install_id]] = {:install} ORDER BY [[id]] LIMIT 1`).Bind(params).Execute(); err != nil {
			return err
		}
		// Its organization's lists of workspaces are read again.
		if workspace.Organization != "" {
			if err := bumpOrganizationWorkspaceSetRevision(app, workspace.Organization); err != nil {
				return err
			}
		}
	}
	return validateOfficeEditorWorkspacesHidden(app)
}

// validateOfficeEditorWorkspacesHidden is its check, counted again: each of
// the two apps' kept workspaces nobody made anything in is out of sight, none
// someone made something in is, and no connection for all of a person's
// workspaces reaches one that is.
func validateOfficeEditorWorkspacesHidden(app core.App) error {
	counts := []struct {
		what  string
		where string
	}{
		{"an empty workspace of the office's editors is still listed",
			`[[workspace]].[[app_install_id]] = '' AND NOT ` + officeEditorWorkspacePersonMadeSQL},
		{"a workspace of the office's editors someone made something in was hidden",
			`[[workspace]].[[app_install_id]] = substr([[account]].[[app_id]], ` + fmt.Sprint(len(appConnectionClientID)+1) + `)
				AND ` + officeEditorWorkspacePersonMadeSQL + `
				AND EXISTS (SELECT 1 FROM {{leafen_app_audit_events}} AS [[hid]] WHERE [[hid]].[[action]] = 'workspace_hidden'
					AND json_extract([[hid]].[[detail_json]], '$.workspaceId') = [[workspace]].[[id]])`},
		{"a connection for all of a person's workspaces still reaches a hidden workspace of the office's editors",
			`[[workspace]].[[app_install_id]] != '' AND EXISTS (SELECT 1 FROM {{leafen_mcp_connection_workspaces}} AS [[scope]]
				JOIN {{leafen_mcp_connections}} AS [[connection]] ON [[connection]].[[id]] = [[scope]].[[connection_id]]
				WHERE [[scope]].[[workspace_id]] = [[workspace]].[[id]] AND [[connection]].[[all_workspaces]] = 1
					AND [[connection]].[[app_install_id]] = '')`},
	}
	for _, count := range counts {
		found := []officeEditorWorkspace{}
		if err := app.DB().NewQuery(officeEditorWorkspacesSQL(count.where)).Bind(officeEditorWorkspaceParams()).All(&found); err != nil {
			return err
		}
		if len(found) > 0 {
			return fmt.Errorf("%s: %s (%s)", errorCodeSchemaMigrationHistoryInvalid, count.what, found[0].WorkspaceID)
		}
	}
	return nil
}
