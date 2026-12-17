package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 960: a block copy by the block it made. Whether a sub-page's copy is
// numbered as a duplicate asks whether a block copy of that one line onto its
// own page made its placeholder (pageCopyNumbered), and the copies a block
// copy carries ask it as it ends, one sub-page after another, inside the
// write that ends it. Block moves and copies stay recorded, so without an
// index on the block a copy made each ask read every move and copy the
// server had made. The index keeps the copies alone, by that block.

// blockCopyTargetRootIndex is the index of block copies by the block each
// made first.
const blockCopyTargetRootIndex = "idx_leafen_block_move_copy_target_root"

func ensureNativeBlockCopyTargetRootSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`CREATE INDEX IF NOT EXISTS [[` + blockCopyTargetRootIndex + `]]
		ON {{leafen_block_move_jobs}} ([[target_root_block_id]]) WHERE [[operation]] = 'copy'`).Execute(); err != nil {
		return err
	}
	return validateNativeBlockCopyTargetRootSchema(app)
}

func validateNativeBlockCopyTargetRootSchema(app core.App) error {
	var indexes int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'index' AND [[name]] = {:name}`).
		Bind(dbx.Params{"name": blockCopyTargetRootIndex}).Row(&indexes); err != nil {
		return err
	}
	if indexes != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
