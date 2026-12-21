package app

import (
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 1008 keeps the pages still drafts (page_drafts.go):
// leafen_page_drafts has a row a page made on the screen as a draft, by whom
// and when, until something is put in it or it is left untouched. A page
// with no row is no draft. A page's row goes with the page. Migration 1013
// adds the sign-in it has been open on (opened_in): its maker's, or "*" once
// another sign-in opened it too.

const pageDraftsTable = "leafen_page_drafts"

func ensureNativePageDraftsSchema(app core.App) error {
	for _, statement := range []string{
		`CREATE TABLE {{leafen_page_drafts}} (
			[[page_id]] TEXT PRIMARY KEY NOT NULL REFERENCES {{leafen_pages}} ([[id]]) ON DELETE CASCADE,
			[[made_by]] TEXT NOT NULL,
			[[made_at]] INTEGER NOT NULL CHECK ([[made_at]] >= 0)
		) WITHOUT ROWID`,
		`CREATE INDEX [[idx_leafen_page_drafts_made_at]] ON {{leafen_page_drafts}} ([[made_at]])`,
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativePageDraftsSchema(app)
}

func validateNativePageDraftsSchema(app core.App) error {
	held := []string{}
	if err := app.DB().NewQuery(`SELECT [[name]] FROM pragma_table_info({:table})`).
		Bind(dbx.Params{"table": pageDraftsTable}).Column(&held); err != nil {
		return err
	}
	// Migration 1013 adds opened_in after them (ensureNativePageDraftOpenedInSchema).
	if columns := strings.Join(held, ","); columns != "page_id,made_by,made_at" && columns != "page_id,made_by,made_at,opened_in" {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": " + pageDraftsTable + " doesn't have the columns of the pages still drafts")
	}
	var index int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM [[sqlite_master]] WHERE [[type]] = 'index' AND [[name]] = 'idx_leafen_page_drafts_made_at'`).
		Row(&index); err != nil {
		return err
	}
	if index != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": the pages still drafts aren't indexed by when they were made")
	}
	return nil
}

// ensureNativePageDraftOpenedInSchema keeps on each draft the sign-in it has
// been open on, empty while none is known, "*" once a second one opened it
// (notePageDraftOpened). Drafts made before keep it empty until one opens them.
func ensureNativePageDraftOpenedInSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`ALTER TABLE {{leafen_page_drafts}}
		ADD COLUMN [[opened_in]] TEXT NOT NULL DEFAULT ''`).Execute(); err != nil {
		return err
	}
	return validateNativePageDraftOpenedInSchema(app)
}

func validateNativePageDraftOpenedInSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info({:table})
		WHERE [[name]] = 'opened_in' AND [[notnull]] = 1`).Bind(dbx.Params{"table": pageDraftsTable}).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": the pages still drafts don't keep the login they have been open on")
	}
	return nil
}
