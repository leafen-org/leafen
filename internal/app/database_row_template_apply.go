package app

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database page's empty body lists its database's templates ("…또는
// 템플릿을 선택하세요"), and the one chosen applies to
// the page as the Public API and MCP apply one (notion_database_row_page_template.go):
// its values fill the properties the page leaves empty, its icon a page
// without one, and its body follows the page's own, each synced block
// original in it a copy of it.
// withoutBody asks for the rest alone: a row made on a device from a template
// is filled as the change that makes it is taken, its body copied on the
// device coming along (content_graph_row_templates.go).

const databaseRowTemplateApplyPath = "/database-rows/{rowId}/apply-template"

func registerDatabaseRowTemplateApplyRoute(event *core.ServeEvent, ygo *pocketBaseYgoPersistence) {
	event.Router.POST(apiRoot+databaseRowTemplateApplyPath, ygo.applyDatabaseRowTemplate).Bind(requestBodyLimit(1024))
}

func (ygo *pocketBaseYgoPersistence) applyDatabaseRowTemplate(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	input := struct {
		TemplateID  string `json:"templateId"`
		TimeZone    string `json:"timeZone"`
		WithoutBody bool   `json:"withoutBody"`
	}{}
	rowID := strings.TrimSpace(event.Request.PathValue("rowId"))
	if err := event.BindBody(&input); err != nil || rowID == "" || strings.TrimSpace(input.TemplateID) == "" ||
		len(input.TemplateID) > maxGraphIdentifierLength || len(input.TimeZone) > 64 {
		return apiError(event, http.StatusBadRequest, errorCodeDatabaseRowPageInvalid, "Choose one of the database's templates.")
	}
	if err := ygo.fillDatabaseRowFromTemplate(event.Request.Context(), event.App, user.Id, rowID, input.TemplateID, input.TimeZone, input.WithoutBody); err != nil {
		if errors.Is(err, errDatabaseRowTemplateNotFound) {
			return apiError(event, http.StatusNotFound, errorCodeTemplateNotFound, "Template not found.")
		}
		return databaseRowPageValuesError(event, err)
	}
	// Its body's own databases come after the rest (database_row_page_database_copies.go):
	// the page says so while they are copied in.
	if copying, err := rowPageDatabasesCopying(event.App, rowID); err != nil {
		return err
	} else if copying {
		return event.JSON(http.StatusOK, map[string]bool{"copyingDatabases": true})
	}
	return event.NoContent(http.StatusNoContent)
}

var errDatabaseRowTemplateNotFound = errors.New("database row template not found")

// fillDatabaseRowFromTemplate applies one of the row's database's templates,
// named by its Leafen ID, as the person: its body too, unless withoutBody.
func (ygo *pocketBaseYgoPersistence) fillDatabaseRowFromTemplate(
	ctx context.Context, app core.App, principalID, rowID, leafenTemplateID, timeZone string, withoutBody bool,
) error {
	authority, _, err := databaseRowPageMutationAuthorization(app, principalID, rowID, permissionWorkspaceWrite)
	if err != nil {
		return err
	}
	identity := notionOAuthBearerIdentity{PrincipalID: principalID, ClientID: "leafen:app", WorkspaceID: authority.WorkspaceID,
		Scopes: append([]string{}, notionOAuthDefaultScopes...)}
	current, err := authorizeNotionDatabaseRowPageCurrent(app, identity, rowID, permissionWorkspaceWrite)
	if err != nil {
		return err
	}
	templateID, err := databaseTemplateIn(app, current.Container, leafenTemplateID)
	if err != nil {
		return err
	}
	return applyNotionDatabaseRowPageTemplate(ctx, app, ygo, identity, rowID,
		notionDatabaseRowPageTemplateApplication{Template: notionPageTemplateRequest{
			Type: "template_id", TemplateID: templateID, Timezone: strings.TrimSpace(timeZone),
		}, Synced: rowPageBodySyncedAsCopies, WithoutBody: withoutBody})
}

// databaseTemplateIn is the ID the Public API gives a database's template the
// page names by its Leafen ID, among the templates it has now, which applying
// one goes by; errDatabaseRowTemplateNotFound where it has no such template.
func databaseTemplateIn(app core.App, container notionDataSourceParentAuthority, leafenTemplateID string) (string, error) {
	templates, err := loadNotionDataSourceTemplates(app, container)
	if err != nil {
		return "", err
	}
	for _, template := range templates {
		if template.ID == strings.TrimSpace(leafenTemplateID) {
			return notionDataSourceTemplateID(container.WorkspaceID, template.ID), nil
		}
	}
	return "", errDatabaseRowTemplateNotFound
}

// databaseTemplateApplies says a template a row of a data source would be
// filled from can be applied there, as fillDatabaseRowFromTemplate reads it:
// through the database the data source is, which a data source written on a
// page with no block showing it isn't, among its templates now. What makes a
// row and fills it after asks first, so nothing is written for a template
// that can't be.
func databaseTemplateApplies(app core.App, dataSourceID, leafenTemplateID string) (bool, error) {
	var workspaceID string
	found, err := queryRow(app.DB().NewQuery(`SELECT [[workspace_id]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": dataSourceID}), &workspaceID)
	if err != nil || !found {
		return false, err
	}
	container, err := loadNotionDataSourceParentAuthority(app, workspaceID, dataSourceID)
	if errors.Is(err, errDatabaseRowPageNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if _, err := databaseTemplateIn(app, container, leafenTemplateID); errors.Is(err, errDatabaseRowTemplateNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	return true, nil
}
