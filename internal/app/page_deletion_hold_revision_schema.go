package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 997 has the holds of the 30 days after a deletion for good
// (page_deletion_hold.go) move the workspace's content revision, as the
// trash's own records do (workspace_content_revision_trash_schema.go). A hold
// takes a page, a database item's trash event, a template or a database out
// of the trash (deletionHeldSQL, pageNotHeldForDeletionSQL), and its end puts
// it back or lets it go. A database item's hold writes no other record that
// moves the revision — its trash event's record stays as it was, and the
// fence on its page moves nothing for a database's page — so an item deleted
// for good a second time, after it was brought back, stayed in the trash's
// lines kept under the revision (page_trash_list_kept.go) for their minute,
// as though it hadn't gone, and a workspace's export named by the revision
// went on over it (2026-12-17).

// pageDeletionHoldRevisionEvents are the writes of a hold that change what
// the trash holds: one made, and one ended. A retry's time changes nothing
// of it.
var pageDeletionHoldRevisionEvents = []string{"INSERT", "DELETE"}

func pageDeletionHoldRevisionTrigger(event string) string {
	return "leafen_workspace_revision_leafen_page_deletion_holds_" + event
}

func ensureNativePageDeletionHoldRevisionSchema(app core.App) error {
	for _, event := range pageDeletionHoldRevisionEvents {
		row := "NEW"
		if event == "DELETE" {
			row = "OLD"
		}
		statement := "CREATE TRIGGER IF NOT EXISTS `" + pageDeletionHoldRevisionTrigger(event) + "` " +
			"AFTER " + event + " ON `leafen_page_deletion_holds` BEGIN " +
			"UPDATE `leafen_workspace_content_revisions` SET `revision` = `revision` + 1 " +
			"WHERE `workspace_id` = " + row + ".`workspace_id`; END"
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativePageDeletionHoldRevisionSchema(app)
}

func validateNativePageDeletionHoldRevisionSchema(app core.App) error {
	for _, event := range pageDeletionHoldRevisionEvents {
		var triggers int
		if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master
			WHERE [[type]] = 'trigger' AND [[tbl_name]] = 'leafen_page_deletion_holds' AND [[name]] = {:name}`).
			Bind(dbx.Params{"name": pageDeletionHoldRevisionTrigger(event)}).Row(&triggers); err != nil {
			return err
		}
		if triggers != 1 {
			return errors.New(errorCodeSchemaMigrationHistoryInvalid)
		}
	}
	return nil
}
