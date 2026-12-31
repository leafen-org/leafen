package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// An archived page reads as any other: its content stays, and a fetch said
// nothing of it, so an agent asked why a page is on no list had no way to
// tell. A page's or a database's fetch says it is archived and what brings it
// back, as one in the trash says that instead (mcp_fetch_trash.go).

// mcpArchivedPage is the archived page that archives a page, itself or one
// above it, as the connection reads it, or "". An archived page it can't open
// says nothing of itself, its archive among it (pagesArchivedAsRead).
func mcpArchivedPage(app core.App, authority mcpAuthority, pageID string) (string, error) {
	effect, archived, err := loadPageArchiveEffect(app, pageID)
	if err != nil || !archived {
		return "", err
	}
	open, err := mcpAgentOpens(app, authority, []string{effect.RootID})
	if err != nil || !open[effect.RootID] {
		return "", err
	}
	return effect.RootID, nil
}

// mcpArchivedSaid is what a fetch says of a page, or of a database by the page
// holding it, that is archived, "" for one that isn't.
func mcpArchivedSaid(app core.App, authority mcpAuthority, what, pageID string) (string, error) {
	rootID, err := mcpArchivedPage(app, authority, pageID)
	if err != nil || rootID == "" {
		return "", err
	}
	root, err := app.FindRecordById(pagesCollection, rootID)
	if err != nil {
		return "", err
	}
	with := ""
	if rootID != pageID {
		with = " with a page above it, " + mcpPageURL(authority, rootID)
	}
	back := `PATCH /pages/` + rootID + `/metadata with "isArchived": false`
	if isDatabaseRowPageRecord(root) {
		back = `PUT /database-rows/` + rootID + `/page/archive with "archived": false`
	}
	return "This " + what + " is archived" + with + ": it reads as it stood, and lists, searches and views leave it out. " +
		"leafen_call " + back + " brings it back.", nil
}
