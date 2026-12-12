package organization

import (
	"encoding/json"
	"errors"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A block window and a comment window read the workspace's next blocks
// (comments) after the cursor in ID order, along the workspace's index of
// them, and then leave out those not on one of its pages or, unless the trash
// is asked for, on a page in the trash. The trash is read once for each page
// the window's items are on, not for each item nor for the items after the
// window, so a window's work follows what it reads however much the workspace
// holds, and the write it is taken in stays short. A window's count is the
// items it read, kept or not, as the page window's is, so a window of items
// all left out still moves the cursor on.

// readOrganizationDiscoveryBlocks reads the workspace's next blocks after the
// cursor and keeps those on its pages out of the trash, or on any of its
// pages when the trash is asked for.
func readOrganizationDiscoveryBlocks(
	app core.App, payload organizationDiscoveryExportJobPayload, workspace organizationDiscoveryWorkspace,
) ([]discoveryItem, int, string, error) {
	read := []organizationDiscoveryBlockCandidate{}
	err := app.DB().NewQuery(`
		SELECT [[id]],[[page_id]],[[type]],[[content]],[[created_by]],[[created]],[[updated]]
		FROM {{leafen_blocks}}
		WHERE [[workspace_id]]={:workspaceId} AND [[id]]>{:after}
		ORDER BY [[id]] LIMIT {:limit}
	`).Bind(discoveryCandidateParams(payload, workspace)).All(&read)
	if err != nil {
		return nil, 0, "", err
	}
	onPages := make([]string, 0, len(read))
	for _, row := range read {
		onPages = append(onPages, row.PageID)
	}
	pages, err := organizationDiscoveryPagesOf(app, onPages, payload.Filter.IncludeTrashed)
	if err != nil {
		return nil, 0, "", err
	}
	rows := make([]organizationDiscoveryBlockCandidate, 0, len(read))
	for _, row := range read {
		if pages.holds(row.PageID, workspace.ID) {
			rows = append(rows, row)
		}
	}
	pageIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.Type == "paragraph" {
			pageIDs = append(pageIDs, row.PageID)
		}
	}
	storedDocuments, err := leafen.LoadMaterializedYgoDocumentsBounded(
		app, pageIDs, leafen.OrganizationDiscoveryItemsPerTurn, leafen.OrganizationDiscoveryMaximumBytes,
	)
	if errors.Is(err, leafen.ErrYgoMaterializedBatchLimit) {
		return nil, 0, "", errOrganizationDiscoveryTooLarge
	}
	if err != nil {
		return nil, 0, "", err
	}
	documents := make(map[string]*crdt.Doc, len(storedDocuments))
	for pageID, stored := range storedDocuments {
		document := crdt.New()
		if err := crdt.ApplyUpdateV1(document, stored.State, nil); err != nil {
			return nil, 0, "", err
		}
		documents[pageID] = document
	}
	items := make([]discoveryItem, 0, len(rows))
	for _, row := range rows {
		content := map[string]any{"plainText": "", "block": discoveryJSONValue(row.Content)}
		if document := documents[row.PageID]; row.Type == "paragraph" && document != nil {
			content["plainText"] = document.GetText(leafen.YgoBlockTextRootPrefix + row.ID).ToString()
		}
		item := discoveryItem{
			Type: "block", ID: row.ID, OrganizationID: payload.OrganizationID,
			WorkspaceID: workspace.ID, WorkspaceName: workspace.Name, PageID: row.PageID,
			CustodianUserIDs: discoveryCustodians(row.CreatedBy),
			CreatedAt:        discoveryMillis(row.Created), UpdatedAt: discoveryMillis(row.Updated),
			Content: content,
		}
		if organizationDiscoveryMatches(item, payload.Filter) {
			items = append(items, item)
		}
	}
	return items, len(read), discoveryLastBlockID(read), nil
}

// readOrganizationDiscoveryComments reads the workspace's next comments after
// the cursor and keeps those on its pages out of the trash, a database item's
// with its item out of it too, or those on any of its pages when the trash is
// asked for.
func readOrganizationDiscoveryComments(
	app core.App, payload organizationDiscoveryExportJobPayload, workspace organizationDiscoveryWorkspace,
) ([]discoveryItem, int, string, error) {
	read := []organizationDiscoveryCommentCandidate{}
	err := app.DB().NewQuery(`
		SELECT [[id]],[[page_id]],[[target_kind]],[[target_id]],[[block_id]],[[author_id]],
			[[body_json]],[[created_at]],[[updated_at]]
		FROM {{leafen_comments}}
		WHERE [[workspace_id]]={:workspaceId} AND [[id]]>{:after}
		ORDER BY [[id]] LIMIT {:limit}
	`).Bind(discoveryCandidateParams(payload, workspace)).All(&read)
	if err != nil {
		return nil, 0, "", err
	}
	onPages := make([]string, 0, 2*len(read))
	for _, row := range read {
		onPages = append(onPages, row.PageID)
		if row.TargetKind == leafen.CommentTargetDatabaseRow {
			onPages = append(onPages, row.TargetID)
		}
	}
	pages, err := organizationDiscoveryPagesOf(app, onPages, payload.Filter.IncludeTrashed)
	if err != nil {
		return nil, 0, "", err
	}
	rows := make([]organizationDiscoveryCommentCandidate, 0, len(read))
	for _, row := range read {
		if pages.holdsComment(row, workspace.ID) {
			rows = append(rows, row)
		}
	}
	items := make([]discoveryItem, 0, len(rows))
	for _, row := range rows {
		logicalPageID := row.PageID
		if row.TargetKind == leafen.CommentTargetDatabaseRow {
			logicalPageID = row.TargetID
		}
		item := discoveryItem{
			Type: "comment", ID: row.ID, OrganizationID: payload.OrganizationID,
			WorkspaceID: workspace.ID, WorkspaceName: workspace.Name, PageID: logicalPageID,
			CustodianUserIDs: discoveryCustodians(row.AuthorID),
			CreatedAt:        discoveryDateTime(row.CreatedAt), UpdatedAt: discoveryDateTime(row.UpdatedAt),
			Content: map[string]any{
				"body": discoveryJSONValue(row.BodyJSON), "targetKind": row.TargetKind,
				"blockId": row.BlockID,
			},
		}
		if organizationDiscoveryMatches(item, payload.Filter) {
			items = append(items, item)
		}
	}
	return items, len(read), discoveryLastCommentID(read), nil
}

// organizationDiscoveryWindowPage is a page a window's items are on: its
// workspace, and whether the trash holds it.
type organizationDiscoveryWindowPage struct {
	ID        string `db:"id"`
	Workspace string `db:"workspace"`
	InTrash   bool   `db:"in_trash"`
}

type organizationDiscoveryWindowPages map[string]organizationDiscoveryWindowPage

// organizationDiscoveryPagesOf reads the pages named, each once: its
// workspace and, unless the trash is asked for, whether it is in the trash by
// the trash's one rule (leafen.PageInTrashPathSQL) — sent there itself, or
// under a page or database item that went there. A page that is gone is
// absent.
func organizationDiscoveryPagesOf(
	app core.App, pageIDs []string, includeTrashed bool,
) (organizationDiscoveryWindowPages, error) {
	pages := organizationDiscoveryWindowPages{}
	if len(pageIDs) == 0 {
		return pages, nil
	}
	encoded, err := json.Marshal(pageIDs)
	if err != nil {
		return nil, err
	}
	rows := []organizationDiscoveryWindowPage{}
	if err := app.DB().NewQuery(`
		SELECT [[page]].[[id]],[[page]].[[workspace]],
			CASE WHEN {:includeTrashed}=1 THEN 0
				ELSE ` + leafen.PageInTrashPathSQL("[[page]].[[id]]") + ` END AS [[in_trash]]
		FROM {{leafen_pages}} [[page]]
		WHERE [[page]].[[id]] IN (SELECT [[value]] FROM json_each({:ids}))
	`).Bind(dbx.Params{"ids": string(encoded), "includeTrashed": includeTrashed}).All(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		pages[row.ID] = row
	}
	return pages, nil
}

// holds says whether a block or comment on the page belongs in the window:
// the page is the workspace's and, unless the trash is asked for, out of it.
func (pages organizationDiscoveryWindowPages) holds(pageID, workspaceID string) bool {
	page, found := pages[pageID]
	return found && page.Workspace == workspaceID && !page.InTrash
}

// holdsComment says whether a comment belongs in the window: a database
// item's comment is kept on the page holding its database, and is in the
// trash with that page or with the item.
func (pages organizationDiscoveryWindowPages) holdsComment(
	row organizationDiscoveryCommentCandidate, workspaceID string,
) bool {
	if !pages.holds(row.PageID, workspaceID) {
		return false
	}
	if row.TargetKind != leafen.CommentTargetDatabaseRow {
		return true
	}
	item, found := pages[row.TargetID]
	return !found || !item.InTrash
}
