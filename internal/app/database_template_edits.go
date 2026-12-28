package app

import (
	"context"
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database's templates are part of what the database is: one made, its
// title, body, icon, values or repeat changed, one taken away or brought
// back edits the database's own page, by whoever did, as a property or a
// view changed does (noteGraphPageEdited). An inline database's leave the
// page that holds it as it was, as its other changes do; and a page made
// from a template, by a person or a repeat, is no change to the template.

// databaseTemplateEditOperations are the database settings operations that
// edit a template.
var databaseTemplateEditOperations = map[string]bool{
	"createTemplate": true, "updateTemplate": true, "duplicateTemplate": true,
	"deleteTemplate": true, "restoreTemplate": true, "setTemplateRepeat": true,
}

// noteDatabaseTemplatesEdited notes a settings change that edits a template
// on the database's own page, and answers when, for the page's top bar where
// it was made; "" for one that edits no page.
func noteDatabaseTemplatesEdited(
	ctx context.Context, app core.App, pageID, actorID string, input databaseToolbarConfigMutationInput,
) (string, error) {
	for _, operation := range input.Operations {
		if !databaseTemplateEditOperations[operation.Kind] {
			continue
		}
		if edited, err := noteOwnDatabasePageEdited(ctx, app, pageID, actorID); err != nil || !edited {
			return "", err
		}
		at := ""
		err := app.DB().NewQuery("SELECT [[updated]] FROM {{leafen_pages}} WHERE [[id]] = {:pageId}").
			WithContext(ctx).Bind(dbx.Params{"pageId": pageID}).Row(&at)
		return at, err
	}
	return "", nil
}

// noteTemplateBodyEdited notes an edit of a template's body on its
// database's own page; nothing for a body that is no template's.
func noteTemplateBodyEdited(ctx context.Context, app core.App, templateID, actorID string) error {
	holder := ""
	err := app.DB().NewQuery("SELECT [[page_id]] FROM {{leafen_database_templates}} WHERE [[id]] = {:id}").
		WithContext(ctx).Bind(dbx.Params{"id": templateID}).Row(&holder)
	if errors.Is(err, sql.ErrNoRows) || err == nil && holder == templateID {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = noteOwnDatabasePageEdited(ctx, app, holder, actorID)
	return err
}

// noteOwnDatabasePageEdited notes an edit of a database on its page, where
// the page is the database, and says whether it is.
func noteOwnDatabasePageEdited(ctx context.Context, app core.App, pageID, actorID string) (bool, error) {
	if own, err := pageIsDatabase(ctx, app, pageID); err != nil || !own {
		return false, err
	}
	if err := notePageContentEdited(ctx, app, pageID, actorID); err != nil {
		return false, err
	}
	return true, recordConnectionPageEdit(ctx, app, pageID)
}

// pageIsDatabase tells whether a page is a database's own.
func pageIsDatabase(ctx context.Context, app core.App, pageID string) (bool, error) {
	kind := ""
	err := app.DB().NewQuery("SELECT [[kind]] FROM {{leafen_pages}} WHERE [[id]] = {:pageId}").
		WithContext(ctx).Bind(dbx.Params{"pageId": pageID}).Row(&kind)
	return kind == pageKindDatabase, err
}
