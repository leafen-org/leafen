package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A list of databases answers whoever reads something of the workspace, each
// with the databases they may open: its own people, and a guest with those
// shared with them — by the page they are in or on their own —, which their
// sidebar draws and their search finds. It answered members alone, so what
// asks as a guest, an app they use or their agent, was told the workspace
// isn't there and could offer nothing of what was shared with them.
type databaseContainerPickerReader struct {
	id string
	// Each decision on a page is asked once.
	judge core.App
	// The databases shared with them on their own, whose page may be closed to them.
	alone map[string]bool
}

func newDatabaseContainerPickerReader(app core.App, readerID string) (databaseContainerPickerReader, error) {
	reader := databaseContainerPickerReader{id: readerID, judge: withAccessMemo(app), alone: map[string]bool{}}
	shared := []string{}
	err := app.DB().NewQuery(`
		SELECT DISTINCT [[share]].[[container_id]] FROM {{leafen_database_shares}} [[share]]
		WHERE [[share]].[[id]] IN (` + databaseSharesWithPersonSQL("reader") + `) AND ` + databaseSharedHereSQL("[[share]]")).
		Bind(dbx.Params{"reader": readerID}).Column(&shared)
	for _, id := range shared {
		reader.alone[id] = true
	}
	return reader, err
}

// opens authorizes a found source for the reader: by its page, or, where
// that is closed to them, by its database's own shares (DatabaseOnly).
func (reader databaseContainerPickerReader) opens(candidate databaseContainerPickerCandidate) (pageAuthorization, error) {
	page, err := authorizePage(reader.judge, reader.id, candidate.PageID, permissionWorkspaceRead)
	if !isPermissionDenied(err) || pageAccessHeld(err) != "" || isGuestMFARequired(err) || !reader.alone[candidate.ID] {
		return page, err
	}
	return authorizeInlineDatabase(reader.judge, reader.id, candidate.PageID, candidate.ID, pageAccessRoleView)
}
