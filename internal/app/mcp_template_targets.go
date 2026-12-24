package app

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database's template named where a tool takes pages: notion-fetch reads
// one by its ID, and a data source lists it among its page_templates, but the
// writing tools looked only among pages and rows and said there was no such
// page, or that the account couldn't change it (an agent asked to trash a
// template it had just read). A template is kept in its database's template
// list, which the screen's template menu changes through the database's
// settings: the tools go the same way — notion-delete-pages moves a template
// to the trash as the menu's Delete does, notion-duplicate-page copies it into
// the list as the menu's Duplicate does — and notion-move-pages says a
// template stays with its database.

// mcpTemplateTarget is a database's template a tool was given; Name is its
// title, or the name it was made with, "" for neither.
type mcpTemplateTarget struct {
	ID           string `db:"id"`
	PageID       string `db:"page_id"`
	DataSourceID string `db:"data_source_id"`
	Name         string `db:"name"`
	Revision     int    `db:"revision"`
	Deleted      bool   `db:"deleted"`
}

// mcpTemplateNamed is the template an ID names, if one does, in a database
// the account opens: any other's is none to it, and the tool finds no such
// page.
func mcpTemplateNamed(app core.App, authority mcpAuthority, id string) (mcpTemplateTarget, bool, error) {
	target := mcpTemplateTarget{}
	err := app.DB().NewQuery(`
		SELECT [[template]].[[id]], [[template]].[[page_id]], [[template]].[[data_source_id]],
			` + databaseTemplateNameSQL("[[template]]") + ` AS [[name]],
			COALESCE([[state]].[[authority_revision]], 1) AS [[revision]],
			COALESCE([[state]].[[deleted_at]], '') != '' AS [[deleted]]
		FROM {{leafen_database_templates}} [[template]]
		LEFT JOIN {{leafen_database_toolbar_template_state}} [[state]] ON [[state]].[[template_id]] = [[template]].[[id]]
		WHERE [[template]].[[id]] = {:id} LIMIT 1`).Bind(dbx.Params{"id": strings.TrimSpace(id)}).One(&target)
	if errors.Is(err, sql.ErrNoRows) {
		return target, false, nil
	}
	if err == nil {
		_, err = authorizeDatabaseTemplateBody(app, authority.PrincipalID, target.ID, pageAccessRoleView)
	}
	if isPermissionDenied(err) {
		return mcpTemplateTarget{}, false, nil
	}
	return target, err == nil, err
}

// mcpTemplateCalled is a template by its name where a tool speaks of it to a
// person: an untitled one as fetch and its database's menu call it.
func mcpTemplateCalled(app core.App, authority mcpAuthority, target mcpTemplateTarget) string {
	return mcpNamedOrCalled(target.Name, func() string { return mcpUntitledTemplateName(app, authority.PrincipalID, target.ID) })
}

// mcpTemplateChangeable refuses a change to a template whose database the
// account may not edit, before its person is asked about it.
func mcpTemplateChangeable(app core.App, authority mcpAuthority, target mcpTemplateTarget) error {
	if _, err := authorizePageBody(app, authority.PrincipalID, target.PageID, permissionWorkspaceWrite); err != nil {
		return mcpCantChange(app, authority, target.PageID, err)
	}
	return nil
}

// mcpTemplateChange changes a template as the database's template menu does
// (deleteTemplate, duplicateTemplate), as the person, through the database's
// settings.
func mcpTemplateChange(ctx context.Context, target mcpTemplateTarget, operation databaseToolbarConfigMutationOperation) error {
	operation.TemplateID, operation.ExpectedRevision = &target.ID, &target.Revision
	path := strings.NewReplacer("{pageId}", target.PageID, "{dataSourceId}", target.DataSourceID).Replace(databaseToolbarConfigMutatePath)
	result, err := mcpNativeCall(ctx, "POST", path, "", databaseToolbarConfigMutationInput{
		RequestID: "mcp-template:" + newDiagnosticReference(), Operations: []databaseToolbarConfigMutationOperation{operation},
	})
	if err != nil {
		return err
	}
	return mcpNativeRefusal(result)
}

// mcpTemplateMoveRefusal refuses moving a template, which stays in its
// database's template list.
func mcpTemplateMoveRefusal(app core.App, authority mcpAuthority, ids, written []string) error {
	for index, id := range ids {
		if template, found, err := mcpTemplateNamed(app, authority, id); err != nil {
			return failedBecause(errMCPToolFailed, err)
		} else if found {
			return mcpInvalid("%s is the template %q of a database, which stays in its database's template list: it moves only with its database", written[index], mcpTemplateCalled(app, authority, template))
		}
	}
	return nil
}
