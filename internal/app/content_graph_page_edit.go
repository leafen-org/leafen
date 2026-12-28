package app

import (
	"context"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// noteGraphPageEdited notes a graph change on its page's last edited time
// and editor — the top bar's 편집, the ⋯ menu's 최종 편집 and the API's
// last_edited_by alike: a change to the page's blocks or text, and on a
// database's own page
// also a change to what the database is — a property added, renamed or given
// a new option (from a cell too), a view added or its settings saved for
// everyone, the database renamed — and a row added, by "+ 새 페이지" or
// "새로 만들기". A value written to a row already there edits that row's
// page alone, a row put in the trash leaves the database's page as it was,
// and so do an inline database's changes the page that holds it. What the
// server writes itself — People's rows, an ID numbered, a relation mirrored,
// an import — is no one's edit of the database.
func noteGraphPageEdited(
	ctx context.Context, app core.App, pageID, actorID string, receipt graphMutationReceipt,
	operations []graphOperation, rows *pageHistoryRowCapture, hooks contentGraphMutationHooks,
) error {
	edited := receipt.Counts.Blocks > 0 || receipt.TextUpdate != ""
	if !edited && graphChangeIsSomeones(actorID, hooks) && graphChangeShapesDatabase(receipt.Counts, operations, rows) {
		var err error
		if edited, err = pageIsDatabase(ctx, app, pageID); err != nil {
			return err
		}
	}
	if !edited {
		return nil
	}
	// A template's body is its database's (database_template_edits.go).
	if !hooks.KeepsEditTime && graphChangeIsSomeones(actorID, hooks) {
		if err := noteTemplateBodyEdited(ctx, app, pageID, actorID); err != nil {
			return err
		}
	}
	// A block the Notion-compatible API takes out of a page, or brings back
	// from the trash, is no edit of it (KeepsEditTime), as Notion's API: its
	// DELETE, its in_trash true or false alone, on a plain page or a database
	// page, left the page's last edited time where it was, and its table's
	// column with it — while the same block
	// deleted on its page's screen, a block written or added through the API,
	// and one changed and trashed in one request, moved it. A database page's
	// views still redraw its body (noteRowPageBodyKept).
	if hooks.KeepsEditTime {
		return noteRowPageBodyKept(ctx, app, pageID)
	}
	// The system's rewrite of a database page's values keeps its own time
	// (PreserveRowEditStamps), and so does a discussion's mark.
	if hooks.PreserveRowEditStamps || hooks.CommentMarks {
		return notePageRecordEdited(ctx, app, pageID, actorID)
	}
	if err := notePageContentEdited(ctx, app, pageID, actorID); err != nil {
		return err
	}
	// A public connection's change reads as its bot's (connection_page_edits.go).
	return recordConnectionPageEdit(ctx, app, pageID)
}

// graphChangeIsSomeones tells a person's or a connection's change from what
// the server writes itself: People's rows, an ID numbered, a relation
// mirrored, an import or its rollback, a Leafen file restored (2026-12-03: a
// restore's later pass writing a data source's properties moved its last
// change to the restore's time, over the time the file gave it).
func graphChangeIsSomeones(actorID string, hooks contentGraphMutationHooks) bool {
	return actorID != "" && actorID != leafenSystemAuthorID && !hooks.PreserveRowEditStamps &&
		hooks.WorkspaceImportReplaceJobID == "" && !hooks.WorkspaceImportReplaceRollback && !hooks.FileRestore
}

// graphChangeShapesDatabase tells whether a change reaches what a database
// is rather than only the rows it already had: its sources, views or
// properties, or a row it adds.
func graphChangeShapesDatabase(counts graphMutationCounts, operations []graphOperation, rows *pageHistoryRowCapture) bool {
	if counts.DataSources > 0 || counts.Views > 0 || counts.Properties > 0 {
		return true
	}
	for _, operation := range operations {
		if operation.Kind != graphOperationKindUpsertRow || operation.Row == nil || rows == nil {
			continue
		}
		if _, existed := rows.before[operation.Row.ID]; !existed {
			return true
		}
	}
	return false
}
