package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

// A moved workspace's page or database page is made and last changed by the
// accounts its maker and last editor were paired with
// (workspace_import_archive_people.go). Where one of them was not paired,
// the page is the importing person's there, as a page from another tool is,
// and names that person by their stand-in, as a Notion move names a Notion
// person it kept (notion_imported_authors.go): its maker always, its last
// editor while it is as the move left it. Where Leafen names who made or
// last changed a page, it shows the person the move paired or kept
// (2026-12-02: such a page read as made by the person who moved the
// workspace, its maker named nowhere; every moved page read as last changed
// by that person, and a database page as made by them, paired or not).

// A moved private page at the top of its tree goes to the account its owner
// there was paired with: a move carries the private pages of the people it
// pairs (workspace_move_out_send.go), each to its person, where the owner who
// moved it doesn't open it. Where its owner wasn't paired — a page shared
// with whoever moved it — or a bundle names no owner, it is the importer's,
// as before. Its sub-pages and database pages follow it.

// workspaceImportArchiveAuthors is who made and last changed a page here.
type workspaceImportArchiveAuthors struct {
	// CreatedBy and EditedBy are the accounts here its maker and its last
	// editor were paired with; without one, the importer.
	CreatedBy string `json:"createdBy,omitempty"`
	EditedBy  string `json:"editedBy,omitempty"`
	// MadeBy and EditedStandIn are the stand-ins of a maker and a last editor
	// not paired, named beside the importer.
	MadeBy        string `json:"madeBy,omitempty"`
	EditedStandIn string `json:"editedStandIn,omitempty"`
	// PrivateOwner is the account its owner was paired with, for a private page.
	PrivateOwner string `json:"privateOwner,omitempty"`
}

// workspaceImportArchivePageAuthorsOf is workspaceImportArchiveAuthorsOf for
// a page, with whose private page it is here.
func workspaceImportArchivePageAuthorsOf(db workspaceImportArchiveQueryer, value archivePageValue) (workspaceImportArchiveAuthors, error) {
	authors, err := workspaceImportArchiveKeptAuthorsOf(db, value.CreatedBy, value.LastEditedBy, value.archiveKeptAuthors)
	if err == nil && value.TeamspaceID == "" {
		authors.PrivateOwner, err = workspaceImportArchiveAccount(db, value.PrivateOwnerID)
	}
	return authors, err
}

// workspaceImportArchiveKeptAuthorsOf is workspaceImportArchiveAuthorsOf for
// a line that may name its maker and last editor among the people its
// workspace kept by name (workspace_move_kept_people.go).
func workspaceImportArchiveKeptAuthorsOf(db workspaceImportArchiveQueryer, createdBy, editedBy string, kept archiveKeptAuthors) (workspaceImportArchiveAuthors, error) {
	createdBy, err := workspaceImportArchiveKeptOr(db, kept.KeptCreatedBy, createdBy)
	if err != nil {
		return workspaceImportArchiveAuthors{}, err
	}
	if editedBy, err = workspaceImportArchiveKeptOr(db, kept.KeptLastEditedBy, editedBy); err != nil {
		return workspaceImportArchiveAuthors{}, err
	}
	return workspaceImportArchiveAuthorsOf(db, createdBy, editedBy)
}

// workspaceImportArchiveAuthorsOf is who made and last changed a page here,
// by the people the archive names (workspaceImportArchiveWriter); none for
// the importer.
func workspaceImportArchiveAuthorsOf(db workspaceImportArchiveQueryer, createdBy, editedBy string) (workspaceImportArchiveAuthors, error) {
	authors := workspaceImportArchiveAuthors{}
	for _, part := range []struct {
		source           string
		account, standIn *string
	}{{createdBy, &authors.CreatedBy, &authors.MadeBy}, {editedBy, &authors.EditedBy, &authors.EditedStandIn}} {
		person, standIn, known, err := workspaceImportArchiveWriter(db, part.source)
		if err != nil {
			return workspaceImportArchiveAuthors{}, err
		}
		if !known {
			continue
		}
		if standIn != nil {
			*part.standIn = person
		} else {
			*part.account = person
		}
	}
	return authors, nil
}

// setWorkspaceImportPageMaker gives a moved page, before it is saved, who
// made and last changed it: the accounts paired, or beside the importer the
// stand-ins, its last editor's while it keeps the edit it came with.
func setWorkspaceImportPageMaker(app core.App, page *core.Record, workspaceID string, definition *workspaceImportStagedPage) error {
	if definition.ParentID == "" && page.GetString("teamspace_id") == "" {
		owner := definition.PrivateOwner
		if owner == "" {
			// The importer, whom the page is made by until its maker is set.
			owner = page.GetString("created_by")
		}
		page.Set(privatePageOwnerField, owner)
	}
	if definition.CreatedBy != "" {
		page.Set("created_by", definition.CreatedBy)
	}
	if definition.EditedBy != "" {
		page.Set("last_edited_by", definition.EditedBy)
	}
	editedAt := int64(0)
	if edited, err := types.ParseDateTime(definition.EditedAt); err == nil && !edited.IsZero() {
		editedAt = edited.Time().UnixMilli()
	}
	return keepWorkspaceImportStandIns(app, page.Id, workspaceID, definition.workspaceImportArchiveAuthors, editedAt)
}

// keepWorkspaceImportPageTimes gives a saved page the times its archive
// carried. Saving a page notes it as made and edited now; it keeps when it
// was made and its archived edit, which the import's writes to its body
// leave (notePageContentEdited) — where Leafen shows who made a page, it
// shows when, which read as the import's time (2026-12-02).
func keepWorkspaceImportPageTimes(app core.App, pageID string, definition *workspaceImportStagedPage) error {
	if definition.EditedAt == "" && definition.MadeAt == "" {
		return nil
	}
	_, err := app.DB().NewQuery(`UPDATE {{leafen_pages}} SET
		[[updated]] = CASE WHEN {:edited} != '' THEN {:edited} ELSE [[updated]] END,
		[[created]] = CASE WHEN {:made} != '' AND {:made} <= CASE WHEN {:edited} != '' THEN {:edited} ELSE [[updated]] END
			THEN {:made} ELSE [[created]] END
		WHERE [[id]] = {:pageId}`).
		Bind(dbx.Params{"edited": definition.EditedAt, "made": definition.MadeAt, "pageId": pageID}).Execute()
	return err
}

// keepWorkspaceImportStandIns names a page's maker and last editor not
// paired by their stand-ins, the last editor's while the page was last
// changed at editedAt (notionImportedAuthorsOf).
func keepWorkspaceImportStandIns(app core.App, pageID, workspaceID string, authors workspaceImportArchiveAuthors, editedAt int64) error {
	if authors.MadeBy == "" && (authors.EditedStandIn == "" || editedAt == 0) {
		return nil
	}
	if editedAt == 0 {
		authors.EditedStandIn = ""
	}
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_notion_imported_authors}} ([[page_id]], [[workspace_id]], [[created_source]], [[edited_source]], [[edited_at]])
		VALUES ({:pageId}, {:workspaceId}, {:madeBy}, {:edited}, {:editedAt})
		ON CONFLICT ([[page_id]]) DO UPDATE SET [[created_source]] = excluded.[[created_source]],
			[[edited_source]] = excluded.[[edited_source]], [[edited_at]] = excluded.[[edited_at]]
	`).Bind(dbx.Params{
		"pageId": pageID, "workspaceId": workspaceID, "madeBy": authors.MadeBy,
		"edited": authors.EditedStandIn, "editedAt": editedAt,
	}).Execute()
	return err
}
