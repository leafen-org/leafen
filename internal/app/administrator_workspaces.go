package app

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An organization's owner and admins see its workspaces by name, with each
// one's owner, members, pages out of trash and stored files, and find one by
// its name or its owner's name or email: the organization's own, whether or
// not they are in each, and none of another organization's or of the
// workspaces outside any. The counts are read for the window shown; `id`
// reads one workspace's again.

const administratorWorkspaceCursorPrefix = "hws1."

type storedAdministratorServerWorkspace struct {
	ID             string `db:"id"`
	Name           string `db:"name"`
	SortName       string `db:"sort_name"`
	Domain         string `db:"domain"`
	OwnerID        string `db:"owner_id"`
	OwnerName      string `db:"owner_name"`
	OwnerEmail     string `db:"owner_email"`
	OrganizationID string `db:"organization_id"`
	MemberCount    int64  `db:"member_count"`
	PageCount      int64  `db:"page_count"`
	FileCount      int64  `db:"file_count"`
	StorageBytes   int64  `db:"storage_bytes"`
	Created        string `db:"created"`
}

func registerOrganizationWorkspaceDirectoryRoute(event *core.ServeEvent) {
	event.Router.GET(apiRoot+organizationWorkspaceDirectoryPath, listOrganizationWorkspaceDirectory)
}

// administratorWorkspaceCountedPageSQL is a page of the workspace aliased
// the server's workspace list counts: its owner's, not one an import is
// still bringing in, out of the trash itself, no database item and none the
// server makes. Its columns take the prefix, "+" where another index finds
// the page.
func administratorWorkspaceCountedPageSQL(prefix string) string {
	return prefix + `[[page]].[[owner]] = [[workspace]].[[owner]] AND ` + prefix + `[[page]].[[notion_import_staging]] = FALSE
		AND ` + prefix + `[[page]].[[in_trash]] = FALSE AND ` + prefix + `[[page]].[[data_source_id]] = ''
		AND ` + workspaceArchiveTargetPageSQL("[[page]]")
}

// listOrganizationWorkspaceDirectory lists the organization's workspaces,
// each with its members, its files and its pages out of the trash: a page
// there itself, or
// under a page or database there, is not counted. A page out of the trash
// itself is in it exactly when the page above it is — its parent, as none
// counted is a database item — so the trash's one rule (pageTrashWalkSQL) is
// asked of the parents, each once however many pages it holds, and the pages
// under those in the trash are taken off: asked of every page, a workspace
// of 20,000 pages took seconds.
func listOrganizationWorkspaceDirectory(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	organizationID := strings.TrimSpace(event.Request.PathValue("organizationId"))
	if _, err := authorizeOrganization(event.App, user.Id, organizationID, permissionOrganizationAdmin); err != nil {
		return organizationSettingsError(event, err, "workspace-directory")
	}
	query := event.Request.URL.Query()
	search := strings.ToLower(strings.TrimSpace(query.Get("query")))
	if utf8.RuneCountInString(search) > administratorAccountSearchRunes {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the workspace list query.",
			fmt.Sprintf("query has at most %d characters", administratorAccountSearchRunes)))
	}
	afterName, afterID, ok := decodeAdministratorWorkspaceCursor(strings.TrimSpace(query.Get("cursor")))
	if !ok {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the workspace list query.", queryCursorProblem))
	}
	filter := `[[workspace]].[[organization]] = {:organizationId}`
	params := dbx.Params{"limit": administratorWorkspaceListLimit + 1, "organizationId": organizationID}
	if id := strings.TrimSpace(query.Get("id")); id != "" {
		filter += ` AND [[workspace]].[[id]] = {:id}`
		params["id"] = id
	}
	if search != "" {
		filter += ` AND (lower([[workspace]].[[name]]) LIKE {:search} ESCAPE '\'
			OR lower(COALESCE([[owner]].[[email]], '')) LIKE {:search} ESCAPE '\'
			OR lower(COALESCE([[owner]].[[name]], '')) LIKE {:search} ESCAPE '\')`
		params["search"] = "%" + escapeAdministratorAccountSearch(search) + "%"
	}
	if afterID != "" {
		filter += ` AND (lower([[workspace]].[[name]]) > {:afterName}
			OR (lower([[workspace]].[[name]]) = {:afterName} AND [[workspace]].[[id]] > {:afterId}))`
		params["afterName"], params["afterId"] = afterName, afterID
	}
	rows := []storedAdministratorServerWorkspace{}
	if err := event.App.DB().NewQuery(`
		SELECT [[workspace]].[[id]], [[workspace]].[[name]], lower([[workspace]].[[name]]) AS [[sort_name]], COALESCE([[workspace]].[[domain]], '') AS [[domain]],
			COALESCE([[workspace]].[[workspace_owner]], '') AS [[owner_id]],
			COALESCE([[owner]].[[name]], '') AS [[owner_name]], COALESCE(` + accountEmailSQL("owner") + `, '') AS [[owner_email]],
			COALESCE([[workspace]].[[organization]], '') AS [[organization_id]], [[workspace]].[[created]],
			` + workspaceMemberCountSQL("[[workspace]].[[id]]") + ` AS [[member_count]],
			(SELECT COUNT(*) FROM {{leafen_pages}} [[page]] WHERE [[page]].[[workspace]] = [[workspace]].[[id]]
				AND ` + administratorWorkspaceCountedPageSQL("") + `) - (` + pageTrashWalkSQL(`[[walk_page]].[[id]] IN (
					SELECT [[child]].[[parent_id]] FROM {{leafen_pages}} [[child]] WHERE [[child]].[[workspace]] = [[workspace]].[[id]]
						AND [[child]].[[data_source_id]] = '' AND [[child]].[[parent_id]] != '')`) + `
				SELECT COUNT(*) FROM [[trash_walk]] [[gone]] CROSS JOIN {{leafen_pages}} [[page]]
					ON [[page]].[[workspace]] = [[workspace]].[[id]] AND [[page]].[[parent_id]] = [[gone]].[[page_id]]
				WHERE [[gone]].[[in_trash]] AND ` + administratorWorkspaceCountedPageSQL("+") + `) AS [[page_count]],
			(SELECT COUNT(*) FROM {{leafen_files}} [[file]] WHERE [[file]].[[workspace]] = [[workspace]].[[id]]) AS [[file_count]],
			(SELECT COALESCE(SUM([[file]].[[size]]), 0) FROM {{leafen_files}} [[file]]
				WHERE [[file]].[[workspace]] = [[workspace]].[[id]]) AS [[storage_bytes]]
		FROM {{leafen_workspaces}} [[workspace]]
		LEFT JOIN {{users}} [[owner]] ON [[owner]].[[id]] = [[workspace]].[[workspace_owner]]
		WHERE ` + filter + `
		ORDER BY lower([[workspace]].[[name]]), [[workspace]].[[id]] LIMIT {:limit}
	`).Bind(params).All(&rows); err != nil {
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed,
			"Couldn't read the workspace list.", "organization-workspace-directory", "read", errorCodeAdministratorReadFailed, err)
	}
	list := administratorServerWorkspaceList{Items: []administratorServerWorkspace{}}
	if len(rows) > administratorWorkspaceListLimit {
		rows = rows[:administratorWorkspaceListLimit]
		last := rows[len(rows)-1]
		cursor := administratorWorkspaceCursorPrefix + base64.RawURLEncoding.EncodeToString(
			[]byte(last.SortName+"\x00"+last.ID))
		list.NextCursor = &cursor
	}
	for _, row := range rows {
		item := administratorServerWorkspace{
			ID: row.ID, Name: row.Name, Domain: row.Domain, OwnerID: row.OwnerID, OwnerName: row.OwnerName,
			OwnerEmail: row.OwnerEmail, OrganizationID: row.OrganizationID, MemberCount: row.MemberCount,
			PageCount: row.PageCount, FileCount: row.FileCount, StorageBytes: row.StorageBytes, CreatedAt: row.Created,
		}
		list.Items = append(list.Items, item)
	}
	return event.JSON(http.StatusOK, list)
}

func decodeAdministratorWorkspaceCursor(raw string) (string, string, bool) {
	if raw == "" {
		return "", "", true
	}
	encoded, found := strings.CutPrefix(raw, administratorWorkspaceCursorPrefix)
	if !found || len(encoded) > 2048 {
		return "", "", false
	}
	decoded, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return "", "", false
	}
	name, id, found := strings.Cut(string(decoded), "\x00")
	return name, id, found && id != ""
}
