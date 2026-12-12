package organization

import (
	"database/sql"
	"encoding/json"
	"errors"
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
	organizationDiscoveryEntityFiles,
	organizationDiscoveryEntityVersions,
}

type discoveryItem struct {
	Type             string         `json:"type"`
	ID               string         `json:"id"`
	OrganizationID   string         `json:"organizationId"`
	WorkspaceID      string         `json:"workspaceId"`
	WorkspaceName    string         `json:"workspaceName"`
	PageID           string         `json:"pageId,omitempty"`
	CustodianUserIDs []string       `json:"custodianUserIds"`
	CreatedAt        string         `json:"createdAt,omitempty"`
	UpdatedAt        string         `json:"updatedAt,omitempty"`
	Content          map[string]any `json:"content"`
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
	CreatedBy string `db:"created_by"`
	Created   int64  `db:"created"`
	Updated   int64  `db:"updated"`
}

type organizationDiscoveryCommentCandidate struct {
	ID         string `db:"id"`
	PageID     string `db:"page_id"`
	TargetKind string `db:"target_kind"`
	TargetID   string `db:"target_id"`
	BlockID    string `db:"block_id"`
	AuthorID   string `db:"author_id"`
	BodyJSON   string `db:"body_json"`
	CreatedAt  string `db:"created_at"`
	UpdatedAt  string `db:"updated_at"`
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
	app core.App, payload organizationDiscoveryExportJobPayload,
) ([]discoveryItem, organizationDiscoveryExportJobPayload, bool, error) {
	workspace, found, err := organizationDiscoveryCurrentWorkspace(app, payload)
	if err != nil || !found {
		return nil, payload, !found, err
	}
	payload.WorkspaceID, payload.WorkspaceName = workspace.ID, workspace.Name
	items, rawCount, after, err := readOrganizationDiscoveryCandidates(app, payload, workspace)
	if err != nil {
		return nil, payload, false, err
	}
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
		err := app.DB().NewQuery(`
			SELECT [[id]],[[name]] FROM {{leafen_workspaces}}
			WHERE [[id]]={:workspaceId} AND [[organization]]={:organizationId}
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
		ORDER BY [[id]] LIMIT 1
	`).Bind(dbx.Params{
		"organizationId": payload.OrganizationID, "after": payload.WorkspaceAfter,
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
) ([]discoveryItem, int, string, error) {
	switch payload.Entity {
	case organizationDiscoveryEntityPages:
		return readOrganizationDiscoveryPages(app, payload, workspace)
	case organizationDiscoveryEntityBlocks:
		return readOrganizationDiscoveryBlocks(app, payload, workspace)
	case organizationDiscoveryEntityComments:
		return readOrganizationDiscoveryComments(app, payload, workspace)
	case organizationDiscoveryEntityFiles:
		return readOrganizationDiscoveryFiles(app, payload, workspace)
	case organizationDiscoveryEntityVersions:
		return readOrganizationDiscoveryVersions(app, payload, workspace)
	default:
		return nil, 0, "", errOrganizationDiscoveryUnavailable
	}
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
	app core.App, payload organizationDiscoveryExportJobPayload, workspace organizationDiscoveryWorkspace,
) ([]discoveryItem, int, string, error) {
	rows := []organizationDiscoveryPageCandidate{}
	err := app.DB().NewQuery(`
		SELECT [[page]].[[id]],[[page]].[[title]],[[page]].[[content]],
			` + leafen.PageInTrashPathSQL("[[page]].[[id]]") + ` AS [[in_trash]],
			[[page]].[[data_source_id]]!='' AS [[database_row]],
			[[page]].[[created_by]],[[page]].[[last_edited_by]],[[page]].[[created]],[[page]].[[updated]]
		FROM {{leafen_pages}} [[page]]
		WHERE [[page]].[[workspace]]={:workspaceId} AND [[page]].[[id]]>{:after}
			AND NOT [[page]].[[database_template]]
		ORDER BY [[page]].[[id]] LIMIT {:limit}
	`).Bind(discoveryCandidateParams(payload, workspace)).All(&rows)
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
	items := make([]discoveryItem, 0, len(rows))
	for _, row := range rows {
		if !payload.Filter.IncludeTrashed && row.InTrash {
			continue
		}
		content := map[string]any{"title": row.Title, "kind": "page", "inTrash": row.InTrash, "body": row.Content}
		if properties, kept := values[row.ID]; kept {
			content["properties"] = properties
		}
		item := discoveryItem{
			Type: "page", ID: row.ID, OrganizationID: payload.OrganizationID,
			WorkspaceID: workspace.ID, WorkspaceName: workspace.Name, PageID: row.ID,
			CustodianUserIDs: discoveryCustodians(row.CreatedBy, row.LastEditedBy),
			CreatedAt:        discoveryDateTime(row.Created), UpdatedAt: discoveryDateTime(row.Updated),
			Content: content,
		}
		if organizationDiscoveryMatches(item, payload.Filter) {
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
// file no page uses is in no trash.
func readOrganizationDiscoveryFiles(
	app core.App, payload organizationDiscoveryExportJobPayload, workspace organizationDiscoveryWorkspace,
) ([]discoveryItem, int, string, error) {
	rows := []organizationDiscoveryFileCandidate{}
	err := app.DB().NewQuery(`
		SELECT [[file]].[[id]],COALESCE(MIN(CASE WHEN {:includeTrashed}=1
				OR NOT ` + leafen.FileReferenceInTrashPathSQL("[[reference]]") + `
				THEN ` + leafen.FileReferenceShownPageSQL("[[reference]]") + ` END), '') AS [[named_page_id]],
			[[file]].[[original_name]],[[file]].[[content_type]],[[file]].[[size]],
			[[file]].[[created_by]],[[file]].[[created]],[[file]].[[updated]]
		FROM {{leafen_files}} [[file]]
		LEFT JOIN {{leafen_file_references}} [[reference]] ON [[reference]].[[file_id]]=[[file]].[[id]]
		WHERE [[file]].[[workspace]]={:workspaceId}
			AND [[file]].[[authority_state]]='workspace' AND [[file]].[[id]]>{:after}
		GROUP BY [[file]].[[id]]
		HAVING {:includeTrashed}=1 OR COUNT([[reference]].[[file_id]])=0 OR [[named_page_id]]!=''
		ORDER BY [[file]].[[id]] LIMIT {:limit}
	`).Bind(discoveryCandidateParams(payload, workspace)).All(&rows)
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
		if organizationDiscoveryMatches(item, payload.Filter) {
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

func discoveryLastBlockID(rows []organizationDiscoveryBlockCandidate) string {
	if len(rows) == 0 {
		return ""
	}
	return rows[len(rows)-1].ID
}

func discoveryLastCommentID(rows []organizationDiscoveryCommentCandidate) string {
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
