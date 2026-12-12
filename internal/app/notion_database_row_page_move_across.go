package app

import (
	"errors"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// serveNotionDatabaseRowPageMoveAcross moves a row page to a data source on
// another page. Like Notion's, it brings the properties the target lacks and
// drops only the values that still can't come; addsNone (missing_properties
// omit) brings none, dropping each value the target has no property for.
func serveNotionDatabaseRowPageMoveAcross(
	event *core.RequestEvent,
	ygo *pocketBaseYgoPersistence,
	admission notionDatabaseRowPageAuthorization,
	target notionDatabaseRowPageAuthorization,
	addsNone bool,
) error {
	identity := admission.Identity
	rowID := admission.Authority.RowID
	reference := newDiagnosticReference()
	_, err := ygo.applyDatabaseRowPageMoveAcross(event.Request.Context(), databaseRowPageMoveAcrossRequest{
		PrincipalID: identity.PrincipalID, RowID: rowID, Lock: pageLockIgnored,
		MutationID: "notion-public-row-move:" + reference,
		RequestHash: databaseRowPageActionRequestHash("notion-move", rowID, databaseRowPageActionInput{
			RequestID: reference, TargetDataSourceID: target.Container.DataSource, OmitMissingProperties: addsNone,
		}),
		SourcePageID: admission.Authority.ContainerPageID, TargetPageID: target.Container.PageID,
		TargetDataSourceID: target.Container.DataSource, AddsNone: addsNone,
		Accept: func(string) bool { return true },
	}, databaseRowPageMoveAccess{
		row: func(txApp core.App) (databaseRowPageAuthority, error) {
			current, err := authorizeNotionDatabaseRowPageCurrent(txApp, identity, rowID, permissionWorkspaceWrite)
			return current.Authority, err
		},
		source: func(txApp core.App, pageID string) error {
			current, err := authorizeNotionDatabaseRowPageCurrent(txApp, identity, rowID, permissionWorkspaceWrite)
			if err == nil && current.Page.Page != nil && current.Page.Page.Id != pageID && current.Authority.ContainerPageID != pageID {
				return errDatabaseRowPageConflict
			}
			return err
		},
		target: func(txApp core.App) (pageAuthorization, error) {
			current, err := authorizeNotionDataSourceParentCurrent(txApp, identity, target.Container.DataSource, permissionWorkspaceWrite)
			return current.Page, err
		},
	})
	if err != nil {
		if errors.Is(err, errDatabaseRowPageConflict) {
			return notionCompatibilityError(
				event, http.StatusConflict, "conflict_error", "The row page could not be moved to that data source.",
			)
		}
		return notionDatabaseRowPageMutationError(event, err)
	}
	if err := recordConnectionStoredMark(event.App, identity, connectionAuthoredRow, rowID, false, notionBlockEditMark(admission.Authority.UpdatedAt)); err != nil {
		return notionDatabaseRowPageMutationError(event, err)
	}
	response, err := loadNotionDatabaseRowPageResponse(event, identity, rowID, permissionWorkspaceRead)
	if err != nil {
		return notionDatabaseRowPageMutationError(event, err)
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, response)
}
