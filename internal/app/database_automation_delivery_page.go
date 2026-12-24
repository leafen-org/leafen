package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An automation's messages still to be sent — its emails, webhooks and
// notices, those waiting to be tried again after a failure among them — go
// with their database when it moves to another page, as its automations do.
// What a message says was settled as its run made it, and it is sent under its
// own ID, so the move changes nothing of it: it isn't waited for, is sent when
// it is due whether the move is under way or over, and once. A message in a
// move's way held the move, and with it both pages, until it was sent or given
// up — a webhook that kept failing, for as long as it was tried again.
//
// A message's automation is therefore known by its ID and its database, not by
// the page (claimDatabaseAutomationDeliveries, pauseDatabaseAutomationDefinition):
// the move takes the database's records over in turns, and one sent between
// them would find the automation on the other page. Messages sent or given up
// stay with the page they were sent from, as the automation's other records do.

// blockMoveCarriesDeliveries takes the messages still to be sent of the
// databases a move takes from one page to the other, or back, along.
func blockMoveCarriesDeliveries(app core.App, fromPageID, toPageID string, sources []storedBlockMoveDatabaseItem) error {
	databases := make([]string, len(sources))
	for index := range sources {
		databases[index] = sources[index].EntityID
	}
	encoded, err := json.Marshal(databases)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_database_automation_deliveries}} INDEXED BY [[idx_leafen_database_automation_deliveries_ready]]
		SET [[page_id]]={:toPageId}
		WHERE [[state]] IN ('pending','retrying','claimed') AND [[page_id]]={:fromPageId}
			AND [[database_id]] IN (SELECT [[value]] FROM json_each({:databases}))
	`).Bind(dbx.Params{
		"toPageId": toPageID, "fromPageId": fromPageID, "databases": string(encoded),
	}).Execute()
	return err
}
