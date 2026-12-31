package organization

import (
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"sort"
	"time"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	organizationDiscoveryEntityPages    = "pages"
	organizationDiscoveryEntityBlocks   = "blocks"
	organizationDiscoveryEntityComments = "comments"
	organizationDiscoveryEntityFiles    = "files"
)

var organizationDiscoveryEntities = []string{
	organizationDiscoveryEntityPages,
	organizationDiscoveryEntityBlocks,
	organizationDiscoveryEntityComments,
	organizationDiscoveryEntityHeldComments,
	organizationDiscoveryEntityFiles,
	organizationDiscoveryEntityVersions,
}

type discoveryItem struct {
	Type string `json:"type"`
	ID   string `json:"id"`
	// Matched is true of what holds the words searched for, on a page taken whole.
	Matched          bool     `json:"matched,omitempty"`
	OrganizationID   string   `json:"organizationId"`
	WorkspaceID      string   `json:"workspaceId"`
	WorkspaceName    string   `json:"workspaceName"`
	PageID           string   `json:"pageId,omitempty"`
	CustodianUserIDs []string `json:"custodianUserIds"`
	CreatedAt        string   `json:"createdAt,omitempty"`
	UpdatedAt        string   `json:"updatedAt,omitempty"`
	discoveryAuthors
	discoveryCommentEnd
	Content map[string]any `json:"content"`
	// holds are the legal holds a comment's kept line names
	// (organization_discovery_legal_hold.go); the file doesn't have them.
	holds []string
	// said is what a person wrote in a comment, which a search for words looks
	// in (organization_discovery_words.go); the file has the comment whole.
	said []string
}

type organizationDiscoveryPageCandidate struct {
	ID           string `db:"id"`
	Title        string `db:"title"`
	Content      string `db:"content"`
	InTrash      bool   `db:"in_trash"`
	DatabaseRow  bool   `db:"database_row"`
	CreatedBy    string `db:"created_by"`
	LastEditedBy string `db:"last_edited_by"`
	Created      string `db:"created"`
	Updated      string `db:"updated"`
}

type organizationDiscoveryBlockCandidate struct {
	ID        string `db:"id"`
	PageID    string `db:"page_id"`
	Type      string `db:"type"`
	Content   string `db:"content"`
	ParentID  string `db:"parent_id"`
	Position  string `db:"position"`
	CreatedBy string `db:"created_by"`
	Created   int64  `db:"created"`
	Updated   int64  `db:"updated"`
}

type organizationDiscoveryFileCandidate struct {
	ID          string `db:"id"`
	PageID      string `db:"named_page_id"`
	Name        string `db:"original_name"`
	ContentType string `db:"content_type"`
	Size        int64  `db:"size"`
	CreatedBy   string `db:"created_by"`
	Created     string `db:"created"`
	Updated     string `db:"updated"`
}

func nextOrganizationDiscoveryWindow(
	app core.App, payload organizationDiscoveryExportJobPayload, doing organizationDiscoveryNow,
) ([]discoveryItem, organizationDiscoveryExportJobPayload, bool, error) {
	workspace, found, err := organizationDiscoveryCurrentWorkspace(app, payload)
	if err != nil || !found {
		return nil, payload, !found, err
	}
	payload.WorkspaceID, payload.WorkspaceName = workspace.ID, workspace.Name
	items, rawCount, after, unread, err := readOrganizationDiscoveryCandidates(app, payload, workspace, doing)
	if err == nil {
		items, unread, err = organizationDiscoveryKeptByHold(app, payload.Filter.LegalHoldID, workspace.ID, items, unread)
	}
	if err != nil {
		return nil, payload, false, err
	}
	if err := nameDiscoveryAuthors(app, items); err != nil {
		return nil, payload, false, err
	}
	payload.Unread = payload.Unread.with(unread)
	if rawCount == leafen.OrganizationDiscoveryItemsPerTurn {
		payload.EntityCursor = after
		return items, payload, false, nil
	}
	entityIndex := organizationDiscoveryEntityIndex(payload.Entity)
	if entityIndex < 0 {
		return nil, payload, false, errOrganizationDiscoveryUnavailable
	}
	if entityIndex+1 < len(organizationDiscoveryEntities) {
		payload.Entity = organizationDiscoveryEntities[entityIndex+1]
		payload.EntityCursor = ""
		return items, payload, false, nil
	}
	payload.WorkspaceIndex++
	if len(payload.Filter.WorkspaceIDs) == 0 {
		payload.WorkspaceAfter = workspace.ID
	}
	payload.WorkspaceID, payload.WorkspaceName = "", ""
	payload.Entity, payload.EntityCursor = organizationDiscoveryEntityPages, ""
	return items, payload, false, nil
}

func organizationDiscoveryCurrentWorkspace(
	app core.App, payload organizationDiscoveryExportJobPayload,
) (organizationDiscoveryWorkspace, bool, error) {
	row := organizationDiscoveryWorkspace{}
	if payload.WorkspaceID != "" {
		err := app.DB().NewQuery(`
			SELECT [[id]],[[name]] FROM {{leafen_workspaces}}
			WHERE [[id]]={:workspaceId} AND [[organization]]={:organizationId}
		`).Bind(dbx.Params{
			"workspaceId": payload.WorkspaceID, "organizationId": payload.OrganizationID,
		}).One(&row)
		if errors.Is(err, sql.ErrNoRows) {
			return row, false, errOrganizationDiscoverySourceChanged
		}
		return row, err == nil, err
	}
	if len(payload.Filter.WorkspaceIDs) > 0 {
		if payload.WorkspaceIndex >= len(payload.Filter.WorkspaceIDs) {
			return row, false, nil
		}
		// One being deleted has its row to the last, with less in it all the
		// while: it is in the organization no more.
		err := app.DB().NewQuery(`
			SELECT [[id]],[[name]] FROM {{leafen_workspaces}}
			WHERE [[id]]={:workspaceId} AND [[organization]]={:organizationId}
				AND NOT EXISTS (SELECT 1 FROM {{leafen_workspace_deletion_jobs}} WHERE [[workspace_id]]={:workspaceId})
		`).Bind(dbx.Params{
			"workspaceId":    payload.Filter.WorkspaceIDs[payload.WorkspaceIndex],
			"organizationId": payload.OrganizationID,
		}).One(&row)
		if errors.Is(err, sql.ErrNoRows) {
			return row, false, errOrganizationDiscoverySourceChanged
		}
		return row, err == nil, err
	}
	err := app.DB().NewQuery(`
		SELECT [[id]],[[name]] FROM {{leafen_workspaces}}
		WHERE [[organization]]={:organizationId} AND [[id]]>{:after}
			AND ({:legalHoldId}='' OR ` + organizationDiscoveryHoldReachesWorkspaceSQL + `)
		ORDER BY [[id]] LIMIT 1
	`).Bind(dbx.Params{
		"organizationId": payload.OrganizationID, "after": payload.WorkspaceAfter, "legalHoldId": payload.Filter.LegalHoldID,
	}).One(&row)
	if errors.Is(err, sql.ErrNoRows) {
		return row, false, nil
	}
	return row, err == nil, err
}

func readOrganizationDiscoveryCandidates(
	app core.App,
	payload organizationDiscoveryExportJobPayload,
	workspace organizationDiscoveryWorkspace,
	doing organizationDiscoveryNow,
) (items []discoveryItem, read int, after string, unread []discoveryItem, err error) {
	switch payload.Entity {
	case organizationDiscoveryEntityPages:
		items, read, after, err = readOrganizationDiscoveryPages(app, payload, workspace, doing)
	case organizationDiscoveryEntityBlocks:
		items, read, after, unread, err = readOrganizationDiscoveryBlocks(app, payload, workspace, doing)
	case organizationDiscoveryEntityComments:
		items, read, after, err = readOrganizationDiscoveryComments(app, payload, workspace, doing)
	case organizationDiscoveryEntityHeldComments:
		items, read, after, err = readOrganizationDiscoveryHeldComments(app, payload, workspace, doing)
	case organizationDiscoveryEntityFiles:
		items, read, after, err = readOrganizationDiscoveryFiles(app, payload, workspace, doing)
	case organizationDiscoveryEntityVersions:
		items, read, after, err = readOrganizationDiscoveryVersions(app, payload, workspace, doing)
	default:
		err = errOrganizationDiscoveryUnavailable
	}
	return items, read, after, unread, err
}

// readOrganizationDiscoveryPages reads the workspace's pages after the
// cursor: its pages and its databases' rows, each row with the values it
// keeps, in the Public API's page properties form, as a legal hold's export
// carries them (leafen.LegalHoldRowPageProperties: read for no one, a
// formula's or a rollup's result left out, as it is worked out when read).
// A template's page is its database's, not one of its items. A page is in
// the trash by the trash's one rule (leafen.PageInTrashPathSQL): sent there
// itself, or under a page or database item that went there — a row on its
// own or with its database, a sub-page with the page holding it.
func readOrganizationDiscoveryPages(
	app core.App, payload organizationDiscoveryExportJobPayload, workspace organizationDiscoveryWorkspace, doing organizationDiscoveryNow,
) ([]discoveryItem, int, string, error) {
	rows, params := []organizationDiscoveryPageCandidate{}, discoveryCandidateParams(payload, workspace)
	err := app.DB().NewQuery(`
		SELECT [[page]].[[id]],[[page]].[[title]],[[page]].[[content]],
			` + leafen.PageInTrashPathSQL("[[page]].[[id]]") + ` AS [[in_trash]],
			[[page]].[[data_source_id]]!='' AS [[database_row]],
			[[page]].[[created_by]],[[page]].[[last_edited_by]],[[page]].[[created]],[[page]].[[updated]]
		FROM {{leafen_pages}} [[page]]
		WHERE [[page]].[[workspace]]={:workspaceId} AND [[page]].[[id]]>{:after}
			AND NOT [[page]].[[database_template]]` + doing.onFound("[[page]].[[id]]", params) + `
		ORDER BY [[page]].[[id]] LIMIT {:limit}
	`).Bind(params).All(&rows)
	if err != nil {
		return nil, 0, "", err
	}
	rowIDs := []string{}
	for _, row := range rows {
		if row.DatabaseRow && (payload.Filter.IncludeTrashed || !row.InTrash) {
			rowIDs = append(rowIDs, row.ID)
		}
	}
	values, err := leafen.LegalHoldRowPageProperties(app, rowIDs)
	if err != nil {
		return nil, 0, "", err
	}
	deleted, err := organizationDiscoveryPagesDeletedForGood(app, workspace.ID, rows)
	if err != nil {
		return nil, 0, "", err
	}
	items := make([]discoveryItem, 0, len(rows))
	for _, row := range rows {
		if !payload.Filter.IncludeTrashed && row.InTrash {
			continue
		}
		content := map[string]any{"title": row.Title, "kind": "page", "inTrash": row.InTrash, "body": row.Content}
		maps.Copy(content, deleted[row.ID])
		if properties, kept := values[row.ID]; kept {
			content["properties"] = properties
		}
		authors, err := leafen.PageAuthors(app, row.ID, row.CreatedBy, row.LastEditedBy, row.Updated)
		if err != nil {
			return nil, 0, "", err
		}
		item := discoveryItem{
			Type: "page", ID: row.ID, OrganizationID: payload.OrganizationID,
			WorkspaceID: workspace.ID, WorkspaceName: workspace.Name, PageID: row.ID,
			CustodianUserIDs: discoveryCustodians(row.CreatedBy, row.LastEditedBy),
			CreatedAt:        discoveryDateTime(row.Created), UpdatedAt: discoveryDateTime(row.Updated),
			discoveryAuthors: discoveryAuthorsOf(authors, discoveryDateTime(row.Updated)),
			Content:          content,
		}
		if doing.takes(&item, payload.Filter) {
			items = append(items, item)
		}
	}
	return items, len(rows), discoveryLastPageID(rows), nil
}

// readOrganizationDiscoveryFiles reads the workspace's files after the
// cursor, each named by the first page showing it
// (leafen.FileReferenceShownPageSQL): a database item's value or comment by
// the item, as a comment item names it. A file on pages only in the trash is
// in the trash with them (leafen.FileReferenceInTrashPathSQL): left out
// unless the trash is asked for, and otherwise named by a page out of it. A
// file no page uses is in no trash. Of pages taken whole, a file is named by
// one of them.
func readOrganizationDiscoveryFiles(
	app core.App, payload organizationDiscoveryExportJobPayload, workspace organizationDiscoveryWorkspace, doing organizationDiscoveryNow,
) ([]discoveryItem, int, string, error) {
	rows, params := []organizationDiscoveryFileCandidate{}, discoveryCandidateParams(payload, workspace)
	shown := leafen.FileReferenceShownPageSQL("[[reference]]")
	err := app.DB().NewQuery(`
		SELECT [[file]].[[id]],COALESCE(MIN(CASE WHEN ({:includeTrashed}=1
				OR NOT ` + leafen.FileReferenceInTrashPathSQL("[[reference]]") + `)` + doing.onFound(shown, params) + `
				THEN ` + shown + ` END), '') AS [[named_page_id]],
			[[file]].[[original_name]],[[file]].[[content_type]],[[file]].[[size]],
			[[file]].[[created_by]],[[file]].[[created]],[[file]].[[updated]]
		FROM {{leafen_files}} [[file]]
		LEFT JOIN {{leafen_file_references}} [[reference]] ON [[reference]].[[file_id]]=[[file]].[[id]]
		WHERE [[file]].[[workspace]]={:workspaceId}
			AND [[file]].[[authority_state]]='workspace' AND [[file]].[[id]]>{:after}
		GROUP BY [[file]].[[id]]
		HAVING {:includeTrashed}=1 OR COUNT([[reference]].[[file_id]])=0 OR [[named_page_id]]!=''
		ORDER BY [[file]].[[id]] LIMIT {:limit}
	`).Bind(params).All(&rows)
	if err != nil {
		return nil, 0, "", err
	}
	items := make([]discoveryItem, 0, len(rows))
	for _, row := range rows {
		item := discoveryItem{
			Type: "file", ID: row.ID, OrganizationID: payload.OrganizationID,
			WorkspaceID: workspace.ID, WorkspaceName: workspace.Name, PageID: row.PageID,
			CustodianUserIDs: discoveryCustodians(row.CreatedBy),
			CreatedAt:        discoveryDateTime(row.Created), UpdatedAt: discoveryDateTime(row.Updated),
			Content: map[string]any{
				"name": row.Name, "contentType": row.ContentType, "size": row.Size, "status": "ready",
			},
		}
		if doing.takes(&item, payload.Filter) {
			items = append(items, item)
		}
	}
	return items, len(rows), discoveryLastFileID(rows), nil
}

func discoveryCandidateParams(
	payload organizationDiscoveryExportJobPayload, workspace organizationDiscoveryWorkspace,
) dbx.Params {
	return dbx.Params{
		"workspaceId": workspace.ID, "after": payload.EntityCursor,
		"limit": leafen.OrganizationDiscoveryItemsPerTurn, "includeTrashed": payload.Filter.IncludeTrashed,
	}
}

func organizationDiscoveryEntityIndex(entity string) int {
	for index, candidate := range organizationDiscoveryEntities {
		if candidate == entity {
			return index
		}
	}
	return -1
}

func discoveryCustodians(values ...string) []string {
	unique := map[string]struct{}{}
	for _, value := range values {
		if value != "" {
			unique[value] = struct{}{}
		}
	}
	result := make([]string, 0, len(unique))
	for value := range unique {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func discoveryDateTime(value string) string {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05.000Z", "2006-01-02 15:04:05Z"} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed.UTC().Format(time.RFC3339Nano)
		}
	}
	return ""
}

func discoveryMillis(value int64) string {
	if value < 0 {
		return ""
	}
	return time.UnixMilli(value).UTC().Format(time.RFC3339Nano)
}

func discoveryJSONValue(value string) any {
	var decoded any
	if json.Unmarshal([]byte(value), &decoded) == nil {
		return decoded
	}
	return value
}

func discoveryLastPageID(rows []organizationDiscoveryPageCandidate) string {
	if len(rows) == 0 {
		return ""
	}
	return rows[len(rows)-1].ID
}

func discoveryLastFileID(rows []organizationDiscoveryFileCandidate) string {
	if len(rows) == 0 {
		return ""
	}
	return rows[len(rows)-1].ID
}
