package app

import (
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// pageHistoryRelationRows names the rows a version's relations point at for
// its reader, those they can open, and says how each one's icon draws: a
// version shows them by name, as a cell does, never by their ids, each with
// the icon its chip draws in the table — its own, or a page's, an empty one
// while its body holds nothing. A
// related row is seldom in the reader's page list, where the preview read
// its icon from before, and drew every one without its own as a page with
// something in it.
//
// Every row the version shows is named: its own values' related rows, which
// the page's updates tab names a change of them by, and those of the rows its
// databases' tables show (a table's first rows, as its preview holds them).
// The first 500 rows found once stood for them all: a relation's change past
// them named none, and the chips of the tables' later rows went missing, as
// rows closed to the reader do. They are read for the version at once.
func pageHistoryRelationRows(
	app core.App, readerID string, response *pageHistorySnapshotResponse,
) (map[string]string, map[string]pageHistoryRelationRowIconWire, error) {
	ids := []string{}
	for _, value := range response.Values {
		ids = append(ids, relationValueIDs(value)...)
	}
	for _, database := range response.databaseTables() {
		for _, row := range database.Rows {
			for _, value := range row.Values {
				ids = append(ids, relationValueIDs(value)...)
			}
		}
	}
	titles := map[string]string{}
	icons := map[string]pageHistoryRelationRowIconWire{}
	if err := nameRelationRowIDs(app, readerID, ids, titles, icons); err != nil {
		return nil, nil, err
	}
	named := make([]string, 0, len(icons))
	for id := range icons {
		named = append(named, id)
	}
	contents, err := pageContentsByID(app, named)
	if err != nil {
		return nil, nil, err
	}
	for id, icon := range icons {
		icon.HasContent = contents[id]
		icons[id] = icon
	}
	return titles, icons, nil
}

// relationChangeKeptLooks bounds the rows a relation kept through a change
// that are looked through for one its reader can open, which only marks the
// rows it gained as added (pageUpdateRelation).
const relationChangeKeptLooks = 100

// relationChangeRowTitles names for its reader the rows a relation's change
// shows, those they can open: every row it gained and every row it lost, as
// a row's update in the inbox and in the workspace's updates says them by
// name, as the page's updates tab does from its versions
// (database_row_change_notices.go, workspace_activity_properties.go). Then,
// where none it lost is theirs to open, the first of the rows it kept that
// is, which has the rows it gained marked as added — looked for among the
// first relationChangeKeptLooks of them. The rows named were the first 100
// found among both values whole: one gained or lost past them went unnamed,
// left out as one closed to the reader, and a reader who opens few of them
// had every row of the relation read for each notice. None where it names
// no row they can open.
func relationChangeRowTitles(app core.App, readerID string, before, after pageHistoryRowValue) (map[string]string, error) {
	was, now := relationValueIDs(before), relationValueIDs(after)
	held, holds := make(map[string]bool, len(was)), make(map[string]bool, len(now))
	for _, id := range was {
		held[id] = true
	}
	for _, id := range now {
		holds[id] = true
	}
	gained, lost, kept := []string{}, []string{}, []string{}
	for _, id := range now {
		if !held[id] {
			gained = append(gained, id)
		}
	}
	for _, id := range was {
		if holds[id] {
			kept = append(kept, id)
		} else {
			lost = append(lost, id)
		}
	}
	titles := map[string]string{}
	icons := map[string]pageHistoryRelationRowIconWire{}
	if err := nameRelationRowIDs(app, readerID, append(gained, lost...), titles, icons); err != nil {
		return nil, err
	}
	heldOpen := false
	for _, id := range lost {
		if _, named := titles[id]; named {
			heldOpen = true
			break
		}
	}
	if !heldOpen {
		kept = kept[:min(len(kept), relationChangeKeptLooks)]
		if err := primeRelationRowsRemembered(app, kept); err != nil {
			return nil, err
		}
		for _, id := range kept {
			named, err := nameRelationRow(app, readerID, id, titles, icons)
			if err != nil {
				return nil, err
			}
			if named {
				break
			}
		}
	}
	if len(titles) == 0 {
		return nil, nil
	}
	return titles, nil
}

// relationValueIDs is the rows a relation value points at; none for a value
// of another kind.
func relationValueIDs(value pageHistoryRowValue) []string {
	ids := []string{}
	if value.Type != graphValueTypeRelation || json.Unmarshal(value.Value, &ids) != nil {
		return nil
	}
	return ids
}

// nameRelationRowIDs adds to titles and icons the rows of ids the reader can
// open, each row's page, record and shares read for them all at once within a
// read scope (database_relation_row_prime.go).
func nameRelationRowIDs(
	app core.App, readerID string, ids []string,
	titles map[string]string, icons map[string]pageHistoryRelationRowIconWire,
) error {
	if len(ids) == 0 {
		return nil
	}
	if err := primeRelationRowsRemembered(app, ids); err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := nameRelationRow(app, readerID, id, titles, icons); err != nil {
			return err
		}
	}
	return nil
}

// nameRelationRow adds the row to titles and icons where the reader can open
// it, and says whether it is among them; a row gone, in the trash — which a
// relation's reads leave out (database_row_trash_relations.go) — or closed
// to them is left out.
func nameRelationRow(
	app core.App, readerID, id string, titles map[string]string, icons map[string]pageHistoryRelationRowIconWire,
) (bool, error) {
	if _, known := titles[id]; known {
		return true, nil
	}
	row, err := loadDatabaseRowPageAuthority(app, id)
	if errors.Is(err, errDatabaseRowPageNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if row.TrashedAt != 0 {
		return false, nil
	}
	if _, err := authorizeDatabaseRowPageRecord(app, readerID, row, pageAccessRoleView); isPermissionDenied(err) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	titles[id] = rowTitleAsRead(app, readerID, id, databaseRowPageTitle(app, id))
	icons[id] = pageHistoryRelationRowIconWire{Icon: row.Icon, IconType: row.IconType}
	return true, nil
}
