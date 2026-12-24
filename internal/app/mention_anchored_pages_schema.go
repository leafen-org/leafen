package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A sub-page made from a line's "@" or "+" menu hangs on that line
// (mention_anchored_pages.go): the page names the line's block
// it is anchored to, and whether it went to the trash because its line or
// its mention there went.

const (
	pageAnchorBlockField = "anchor_block_id"
	pageAnchorLostField  = "anchor_lost"
)

// Migration 1024 lets the name of that block be as long as a block's ID is:
// PocketBase kept the field at 64 characters, so a page made on a line of a
// duplicated item, whose blocks were named by the item's ID and their own
// (73 characters, and more in a copy of a copy), hung on no line and took a
// block of its own at the page's end. No page's value changes.

const (
	pageAnchorBlockMaxBefore = `"max":64,"min":0,"name":"anchor_block_id"`
	pageAnchorBlockMaxNow    = `"max":4096,"min":0,"name":"anchor_block_id"`
)

func ensureNativePageAnchorBlockLengthSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`UPDATE {{_collections}} SET [[fields]] = replace([[fields]], {:before}, {:now})
		WHERE [[name]] = {:collection}`).Bind(dbx.Params{
		"before": pageAnchorBlockMaxBefore, "now": pageAnchorBlockMaxNow, "collection": pagesCollection,
	}).Execute(); err != nil {
		return err
	}
	return validateNativePageAnchorBlockLengthSchema(app)
}

func validateNativePageAnchorBlockLengthSchema(app core.App) error {
	var held int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{_collections}}
		WHERE [[name]] = {:collection} AND instr([[fields]], {:now}) > 0`).Bind(dbx.Params{
		"now": pageAnchorBlockMaxNow, "collection": pagesCollection,
	}).Row(&held); err != nil {
		return err
	}
	if held != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": the line a page hangs on isn't kept by a block's whole ID")
	}
	return nil
}
