package app

import (
	"context"
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// refusePagesToComeOfKey refuses the pages a key's change would have the
// server make (pages_to_come.go). The job makes them as the person, wherever
// they may read: a key held to some of their workspaces, or an app its person
// is asked about, copied any other page of theirs into one it reads by naming
// it there. A key has the routes that copy and move one page, which hold it
// to what it reaches. A block already there is written back as it was read.
func refusePagesToComeOfKey(ctx context.Context, app core.App, pageID string, operations []graphOperation) error {
	if _, keyed := ctx.Value(userKeyContextKey{}).(userKeyAuthority); !keyed {
		return nil
	}
	asked := []string{}
	for _, operation := range operations {
		if operation.Block != nil && operation.Block.PageToCome != nil {
			asked = append(asked, operation.Block.ID)
		}
	}
	if len(asked) == 0 {
		return nil
	}
	encoded, err := json.Marshal(asked)
	if err != nil {
		return err
	}
	var fresh int
	if err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM json_each({:ids}) AS [[asked]] WHERE NOT EXISTS (
			SELECT 1 FROM {{leafen_blocks}} AS [[standing]] WHERE [[standing]].[[id]]=[[asked]].[[value]] AND [[standing]].[[page_id]]={:pageId})
	`).Bind(dbx.Params{"ids": string(encoded), "pageId": pageID}).Row(&fresh); err != nil || fresh == 0 {
		return err
	}
	return graphRefused(errorCodeGraphInvalid, "Check the content change details.",
		"pageToCome is what a person's own paste asks, which a key can't: copy a page with POST /pages/{pageId}/duplicate, "+
			"take one out of the trash with PATCH /pages/{id}/metadata, or a database's with POST /database-rows/{rowId}/page/move (fromTrash)")
}
