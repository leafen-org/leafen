//go:build !leafen_noapps

package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// appRunNamedRows finds the rows a run's database pages name. A row's own
// page is left out where its database's page — the page whose history keeps
// a row's changes — names the row among those the run changed: both are the
// one change, offered once, under the database. Whichever of the run's
// windows the database's page falls in, every window leaves the row's page
// out, so none repeats it. A run that wrote the page's body too keeps it, as
// that is taken back on the page.
type appRunNamedRows struct {
	app    core.App
	userID string
	scope  appRunVersionScope
	// Each page's changed rows as looked up, in order and as a set; nil for
	// a database page the person can't read, which no window lists.
	ids  map[string][]string
	sets map[string]map[string]bool
}

// of is the rows the run changed in a page's databases, in the order it
// first changed them.
func (named appRunNamedRows) of(pageID string) []string {
	if ids, known := named.ids[pageID]; known {
		return ids
	}
	ids := appRunChangedRowIDs(named.app, pageID, named.scope)
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	named.ids[pageID], named.sets[pageID] = ids, set
	return ids
}

// under is whether a page is a row the run changed that a database page
// names: its own database's, wherever that page is listed, or one this
// window has looked at.
func (named appRunNamedRows) under(pageID string) bool {
	for _, rows := range named.sets {
		if rows[pageID] {
			return true
		}
	}
	database := ""
	// dropped read: unread, the row isn't taken as one the run changed — the history shows it less, never more
	if err := named.app.DB().NewQuery(`SELECT ` + databaseReadPageSQL("[[data_source_id]]", "[[page_id]]") + `
		FROM {{leafen_database_rows}} WHERE [[id]] = {:row}`).
		Bind(dbx.Params{"row": pageID}).Row(&database); err != nil || database == "" || database == pageID {
		return false
	}
	if _, known := named.ids[database]; known {
		return false
	}
	// dropped read: unread, the row isn't taken as one the run changed — the history shows it less, never more
	if _, err := authorizePageBody(named.app, named.userID, database, permissionWorkspaceRead); err != nil {
		named.ids[database], named.sets[database] = nil, nil
		return false
	}
	named.of(database)
	return named.sets[database][pageID]
}

// bodyChanged is whether the run wrote a page's body, not only its values.
func (named appRunNamedRows) bodyChanged(pageID string) (bool, error) {
	body, params := 0, dbx.Params{"page": pageID}
	_, err := queryRow(named.app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_page_history_events}} [[event]]
		JOIN {{leafen_page_history_versions}} [[version]] ON [[version]].[[page_id]] = [[event]].[[page_id]] AND [[version]].[[version_cursor]] = [[event]].[[version_cursor]]
		WHERE [[event]].[[page_id]] = {:page} AND [[event]].[[kind]] != 'metadata' AND `+named.scope.where(params)).Bind(params), &body)
	return body > 0, err
}
