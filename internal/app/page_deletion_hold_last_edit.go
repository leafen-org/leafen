package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// A page's 30 days after a deletion for good begin and end with no edit of
// it: the hold only puts up its fence (holdPageForPermanentDeletion) and the
// owner's recovery only puts it back in the trash (recoverDeletedPage), so
// the page keeps who edited it last and when, whoever deletes or brings it
// back — a person, or Leafen's own upkeep at the end of its 30 days in the
// trash. Before, each save wrote its own moment as the page's last edit: a
// page brought back and left in the trash read as edited then by the one who
// had edited it last, in the API's last_edited_time and the page menu's foot.

// savePageKeepingLastEdit saves a change to a page's record that is no edit
// of the page, keeping its last edit as it was.
func savePageKeepingLastEdit(app core.App, page *core.Record) error {
	editedAt, editedBy := page.GetString("updated"), page.GetString("last_edited_by")
	if err := app.Save(page); err != nil {
		return err
	}
	return restorePageLastEdit(app, page, editedAt, editedBy)
}
