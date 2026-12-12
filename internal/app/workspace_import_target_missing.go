package app

import (
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An import into a page or a database the person can't open at all — none
// with that ID, or one in no place of theirs — is answered as not found,
// naming it, as every other operation answers for a page it doesn't find;
// "You don't have permission to import." is for one they can open but may
// not import into, a guest's or a reader's (2026-12-09: an agent with the
// workspace owner's key, given a page or a data source that wasn't there,
// was told it had no permission and asked the person for it).

// answerWorkspaceImportDenied answers an import refused for permission into
// the page or data source it names (either may be "").
func answerWorkspaceImportDenied(event *core.RequestEvent, principalID, workspaceID, pageID, dataSourceID string) error {
	for _, target := range []struct{ kind, scope, id, code string }{
		{"page", workspaceExportScopePage, strings.TrimSpace(pageID), errorCodePageNotFound},
		{"data source", workspaceExportScopeDatabase, strings.TrimSpace(dataSourceID), errorCodeDatabaseDataSourceNotFound},
	} {
		if target.id == "" {
			continue
		}
		open, err := workspaceExportScopeTargetOpen(event.App, principalID, workspaceID, workspaceExportScope{Kind: target.scope, TargetID: target.id})
		if err != nil {
			return workspaceImportAPIError(event, err, "import-target")
		}
		if !open {
			apiErrorAbout(event, &apiErrorTarget{Kind: target.kind, ID: target.id})
			return apiError(event, http.StatusNotFound, target.code,
				strings.ToUpper(target.kind[:1])+target.kind[1:]+" "+target.id+" isn't one you can open in this workspace, or doesn't exist.")
		}
	}
	return apiError(event, http.StatusForbidden, errorCodePermissionDenied, "You don't have permission to import.")
}
