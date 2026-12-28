package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// refuseHeldDatabaseTargetGone refuses the deletion just admitted of an item,
// or of a whole data source with its items, that an active legal hold keeps:
// anyone who may write in the database, an agent among them, asks for one by
// its own ID, without the trash (POST /pages/{pageId}/database-mutations),
// and it went through under any hold, one on the whole organization among
// them (2026-12-28). The trash's and the 30 days' own ends ask before they
// come to that deletion; a property is a change to its database, which a
// hold doesn't stop.
func refuseHeldDatabaseTargetGone(app core.App, job storedDatabaseMutationDeletion) error {
	if organizationPolicy.PermanentDeleteHold != nil {
		if active, err := workspaceLegalHoldActive(app, job.WorkspaceID); err != nil || !active {
			return err
		}
	}
	params := dbx.Params{"id": job.TargetID}
	switch job.TargetKind {
	case databaseMutationTargetRow:
		var blank bool
		if err := app.DB().NewQuery(`SELECT ` + databaseRowLeftBlankSQL("{:id}")).Bind(params).Row(&blank); err != nil || blank {
			return err
		}
		organizationID, err := loadLegalHoldWorkspaceOrganization(app, job.WorkspaceID)
		if err != nil {
			return err
		}
		if err := assertNoActiveLegalHoldForPermanentDelete(app, organizationID, legalHoldDeletionTarget{
			WorkspaceID: job.WorkspaceID, PageIDs: []string{job.TargetID},
		}); err != nil {
			return err
		}
		return assertNoLegalHoldOnDatabasePages(app, job.WorkspaceID, organizationID, job.TargetID)
	case databaseMutationTargetSource:
		encoded, err := json.Marshal([]string{job.TargetID})
		if err != nil {
			return err
		}
		params["sources"] = string(encoded)
		// One holding nothing has nothing to keep.
		var items bool
		if err := app.DB().NewQuery(`SELECT EXISTS (` + heldDatabasePagesSQL + `)`).Bind(params).Row(&items); err != nil || !items {
			return err
		}
		if held, err := legalHoldKeepsTrashedDatabase(app, job.WorkspaceID, job.PageID, string(encoded)); err != nil {
			return err
		} else if held {
			return errLegalHoldPreventsPermanentDelete
		}
	}
	return nil
}

// databaseRowLeftBlankSQL is true, in SQL, of an item made and left as it was
// made: no name or value, no change since, nothing on its page. The screen
// takes such a one back as its maker leaves it, or undoes making it, and
// there is nothing in it for a hold to keep.
func databaseRowLeftBlankSQL(rowID string) string {
	return `EXISTS (SELECT 1 FROM {{leafen_database_rows}} AS [[blank]]
		JOIN {{leafen_pages}} AS [[blank_page]] ON [[blank_page]].[[id]] = [[blank]].[[id]]
		WHERE [[blank]].[[id]] = ` + rowID + ` AND [[blank]].[[updated]] = [[blank]].[[created]] AND trim([[blank_page]].[[title]]) = ''
			AND [[blank_page]].[[icon]] = '' AND [[blank_page]].[[cover]] = ''
			AND NOT EXISTS (SELECT 1 FROM {{leafen_database_row_values}}
				WHERE [[row_id]] = [[blank]].[[id]] AND [[value]] NOT IN ('', '""', 'null', '[]', '{}', 'false'))
			AND NOT EXISTS (SELECT 1 FROM {{leafen_blocks}} WHERE [[page_id]] = [[blank]].[[id]])
			AND NOT EXISTS (SELECT 1 FROM {{leafen_pages}} WHERE [[parent_id]] = [[blank]].[[id]])
			AND NOT EXISTS (SELECT 1 FROM {{leafen_comments}} WHERE [[page_id]] = [[blank]].[[id]]))`
}

const legalHoldKeepsItemsMessage = "An active legal hold keeps this. It can be deleted once the hold is released."
