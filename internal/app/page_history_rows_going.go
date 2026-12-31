package app

import (
	"context"
	"encoding/json"
	"fmt"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A version restored with its databases sends the rows made after it, and
// those taken out of the trash since, to the trash
// (planPageHistoryRowRestore). Whoever restores it is told how many before
// they do, as they are of the sub-pages that go; an agent is told in the
// question it puts to its person.

// rowsGoing counts them for the page's databases, or one alone, told to
// whoever may restore the version: those they may change, the others staying.
func (version pageHistoryVersionHeld) rowsGoing(app core.App, readerID, databaseID string) (int, error) {
	if _, err := authorizePageBody(app, readerID, version.PageID, permissionWorkspaceWrite); isPermissionDenied(err) {
		return 0, nil
	} else if err != nil {
		return 0, err
	}
	scopes, err := pageHistoryDatabaseScopes(app, version.PageID, version.State, databaseID)
	if err != nil {
		return 0, err
	}
	then, going := version.rowsThen(), 0
	for sourceID, scope := range scopes {
		// A wiki's database the restore takes back comes with its pages (finishPageHistoryRestore).
		turned := version.WikiThen.Wiki && len(version.Wiki.Sources) == 0 && sourceID == version.WikiThen.SourceID
		if turned || scope.LinkedBy != "" || scope.ViewsOnly || version.State.Databases[sourceID].Source == nil {
			continue
		}
		held, err := then.rowsOf(app, sourceID)
		if err != nil {
			return 0, err
		}
		access, err := loadDatabaseRowAccess(app, readerID, []string{sourceID})
		if err != nil {
			return 0, err
		}
		staying, err := json.Marshal(access.unchangeable())
		if err != nil {
			return 0, err
		}
		count := 0
		if err := app.DB().NewQuery(`
			SELECT COUNT(*) FROM {{leafen_database_rows}} AS [[row]]
			WHERE ` + databaseSourceRowsSQL("[[row]]", "{:sourceId}") + ` AND [[row]].[[page_id]] = {:pageId}
				AND ` + databaseRowNotTrashedSQL("[[row]].[[id]]") + `
				AND (NOT ` + pageHistoryRowMadeThenSQL("[[row]]") + ` OR ` + databaseRowAwayAtSQL("[[row]].[[id]]") + `)
				AND [[row]].[[id]] NOT IN (SELECT [[value]] FROM json_each({:staying}))
		`).Bind(held.params(dbx.Params{"sourceId": sourceID, "pageId": version.PageID, "staying": string(staying)})).Row(&count); err != nil {
			return 0, err
		}
		going += count
	}
	return going, nil
}

// mcpRowsGoingWords says so in an agent's question.
func mcpRowsGoingWords(
	ctx context.Context, app core.App, principalID, pageID, databaseID string, version pageHistoryVersionWire,
) (string, error) {
	going := 0
	if err := runReadSnapshot(ctx, app, func(txApp core.App) error {
		held, err := readPageHistoryVersionHeld(txApp, pageID, version.VersionCursor, version.CreatedAt)
		if err != nil {
			return err
		}
		going, err = held.rowsGoing(txApp, principalID, databaseID)
		return err
	}); err != nil {
		return "", err
	}
	switch going {
	case 0:
		return "", nil
	case 1:
		return " One row added after that time goes to the trash; it can be taken out of it.", nil
	}
	return fmt.Sprintf(" %d rows added after that time go to the trash; each can be taken out of it.", going), nil
}
