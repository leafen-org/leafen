package app

import (
	"errors"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An import's parentPageId may name a full-page database — by its own page,
// or by the ID in its address the MCP tools give, which the native API reads
// as that page (native_api_body_id_aliases.go). A database's pages are its
// rows, so nothing is imported under it as a page: it is refused for that,
// naming its data source, which dataSourceId imports into as rows — not as a
// page the importer may not add to (2026-12-09: "You don't have permission
// to import." to the workspace's owner). Later, a parent that became one is
// lost as one they may no longer add to is (workspaceImportParentLost).

// workspaceImportParentIsDatabase is the refusal of a full-page database as
// an import's parent.
type workspaceImportParentIsDatabase struct{ refusal error }

func (parent workspaceImportParentIsDatabase) Error() string { return parent.refusal.Error() }
func (parent workspaceImportParentIsDatabase) Unwrap() error { return parent.refusal }

func isWorkspaceImportParentDatabase(err error) bool {
	var parent workspaceImportParentIsDatabase
	return errors.As(err, &parent)
}

// workspaceImportParentDatabaseRefused refuses the full-page database page
// pageID as an import's parent, with the data source to import into.
func workspaceImportParentDatabaseRefused(app core.App, pageID string) error {
	into := "its data source as dataSourceId"
	if sourceID, ok := mcpLocalDataSourceID(app, pageID); ok && sourceID != pageID && nativeDataSourceExists(app, sourceID) {
		into = "dataSourceId " + sourceID
	}
	return workspaceImportParentIsDatabase{refusal: refusedFor(http.StatusBadRequest, errorCodeWorkspaceImportInvalid,
		"Check parentPageId: that page is a full-page database, whose pages are its rows; import into it as rows with "+into+
			", or name a page to import under.", apiErrorField{Name: "parentPageId", Problem: "a full-page database"})}
}
