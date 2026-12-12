package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// The screen of a page someone can't open says which workspace holds it and
// lets them ask for it, for a page, a database and a database's page
// alike — no other screen for one of them. What an
// address names is read here, whoever reads: the page link route reads it
// the same way for someone who may open it (readPageLink). A database's
// address names it by its own ID (databaseAddress.link), which no page has,
// so a person cut off from a database was told there was no such page while
// its sibling pages said whose they were (2026-11-29).

// pageNamedByAddress is the page an address's ID names, whoever reads it: a
// page by its own or its public ID (a database's page and a row's too), a
// database by its block's, its own or its public ID as the page holding it,
// or a block as the page it is on. "" for an ID that names none of them.
func pageNamedByAddress(app core.App, id string) (string, error) {
	if pageID, err := resolveNotionPageRecordID(app, id); err == nil {
		if _, found, err := pageRecordAtAddress(app, pageID); err != nil || found {
			return pageID, err
		}
	}
	database, err := databaseAddressRecord(app, id)
	if err != nil || database.PageID != "" {
		return database.PageID, err
	}
	if block, found := mcpBlockNamed(app, id); found {
		return block.PageID, nil
	}
	return "", nil
}
