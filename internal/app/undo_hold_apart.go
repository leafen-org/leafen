package app

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database being taken back from the page it was moved to goes back part by
// part — its source, views, properties, items, their values — each part
// naming the page it stands on. Stuck, the parts stay on both pages for as
// long as the hold lasts, a day and more, and what read the database from one
// page alone read half of it: a view linked to it had no database to show and
// said its reader had no access, an item had no title, its last items were
// gone, and whoever opens only the page it was to go to read what stood there.
//
// So a database held apart reads as one of one page, wherever its parts
// stand: the page its block is on, where it is and to which it goes back.
//
//   - Whose it is follows that page alone (databaseReadPage): its items and
//     whatever is asked of the database's page. What stands on the other page
//     is no part of that page to anyone.
//   - What a read takes of a database it names — by its source, an item or a
//     property — it takes from both pages (databasePartPages).
//
// This is for reading. A change finds the database held, as before
// (undo_hold_database_lock.go).

// heldDatabaseStand is a database being taken back: the page it reads as on,
// and the other page of its move, where parts of it may stand.
type heldDatabaseStand struct {
	SourceID string `db:"source_id"`
	Home     string `db:"home"`
	Other    string `db:"other"`
}

// heldDatabaseStandsSQL reads the databases of the held ways back, each once:
// a page is held by one move at a time.
const heldDatabaseStandsSQL = `SELECT [[source_id]], [[home]], CASE WHEN [[home]]=[[from_page]] THEN [[to_page]] ELSE [[from_page]] END AS [[other]] FROM (
		SELECT [[scope]].[[data_source_id]] AS [[source_id]], [[move]].[[source_page_id]] AS [[from_page]],
			[[move]].[[destination_page_id]] AS [[to_page]], CASE WHEN EXISTS(
				SELECT 1 FROM {{leafen_database_container_sources}} [[member]]
				JOIN {{leafen_database_containers}} [[container]] ON [[container]].[[id]]=[[member]].[[container_id]]
				WHERE [[member]].[[data_source_id]]=[[scope]].[[data_source_id]] AND [[member]].[[source_container_id]]=''
					AND [[container]].[[page_id]]=[[move]].[[destination_page_id]]
			) THEN [[move]].[[destination_page_id]] ELSE [[move]].[[source_page_id]] END AS [[home]]
		FROM {{leafen_undo_holds}} [[held]]
		CROSS JOIN {{leafen_block_move_jobs}} [[move]] ON [[move]].[[job_id]]=[[held]].[[job_id]] AND [[move]].[[phase]]='rolling_back'
		CROSS JOIN {{leafen_block_move_database_scopes}} [[scope]] ON [[scope]].[[job_id]]=[[move]].[[job_id]]
		WHERE [[held]].[[let_go_at]]=0)`

// heldDatabaseSourcesSQL lists the data sources held apart.
const heldDatabaseSourcesSQL = `SELECT [[source_id]] FROM (` + heldDatabaseStandsSQL + `)`

// heldDatabaseTopRowsSQL lists the items directly under a page of the
// databases held apart that read as on it: a wiki's at its top alone.
func heldDatabaseTopRowsSQL(page string) string {
	return `SELECT [[held_row]].[[id]] FROM (` + heldDatabaseStandsSQL + `) [[stand]]
		CROSS JOIN {{leafen_data_sources}} [[held_source]] ON [[held_source]].[[id]]=[[stand]].[[source_id]]
		CROSS JOIN {{leafen_database_rows}} [[held_row]] ON [[held_row]].[[owner]]=[[held_source]].[[owner]]
			AND [[held_row]].[[page_id]] IN ([[stand]].[[home]],[[stand]].[[other]]) AND [[held_row]].[[data_source_id]]=[[stand]].[[source_id]]
			AND ([[held_source]].[[wiki]]=0 OR [[held_row]].[[subitem_parent_id]]='')
		WHERE [[stand]].[[home]]=` + page
}

type heldDatabaseStandsMemoKey struct{}

// heldDatabaseStands are the databases of the held ways back, by data source.
// A server has a hold or two at the most, and mostly none.
func heldDatabaseStands(app core.App) (map[string]heldDatabaseStand, error) {
	return remembered(app, heldDatabaseStandsMemoKey{}, func() (map[string]heldDatabaseStand, error) {
		held := false
		if err := app.DB().NewQuery(`SELECT EXISTS(SELECT 1 FROM {{leafen_undo_holds}} WHERE [[let_go_at]]=0)`).Row(&held); err != nil || !held {
			return nil, err
		}
		found := []heldDatabaseStand{}
		if err := app.DB().NewQuery(heldDatabaseStandsSQL).All(&found); err != nil {
			return nil, err
		}
		stands := make(map[string]heldDatabaseStand, len(found))
		for _, stand := range found {
			stands[stand.SourceID] = stand
		}
		return stands, nil
	})
}

// databaseReadPage is the page a data source, or an item of it, reads as on:
// pageID, the one its record names, but for a database held apart.
func databaseReadPage(app core.App, dataSourceID, pageID string) (string, error) {
	stands, err := heldDatabaseStands(app)
	if err != nil {
		return "", err
	}
	if stand, held := stands[dataSourceID]; held && (pageID == stand.Home || pageID == stand.Other) {
		return stand.Home, nil
	}
	return pageID, nil
}

// databaseReadPageSQL is databaseReadPage in a query: source names the data
// source and page the page its record, or its item's, names.
func databaseReadPageSQL(source, page string) string {
	return `COALESCE((SELECT [[stand]].[[home]] FROM (` + heldDatabaseStandsSQL + `) [[stand]]
		WHERE [[stand]].[[source_id]]=` + source + ` AND ` + page + ` IN ([[stand]].[[home]],[[stand]].[[other]])), ` + page + `)`
}

// dataSourceReadPageSQL is it for a read of {{leafen_data_sources}} by its own name.
var dataSourceReadPageSQL = databaseReadPageSQL("{{leafen_data_sources}}.[[id]]", "{{leafen_data_sources}}.[[page_id]]") + ` AS [[page_id]]`

// heldDatabaseBothPagesSQL selects the two pages of a data source held apart, and
// of any other none.
func heldDatabaseBothPagesSQL(source string) string {
	return `SELECT [[stood]].[[value]] FROM (` + heldDatabaseStandsSQL + `) [[stand]], json_each(json_array([[stand]].[[home]],[[stand]].[[other]])) [[stood]]
		WHERE [[stand]].[[source_id]]=` + source
}

// databaseRowReadPageSQL is the page a query of many rows finds an item, or a
// value of one, on: page as it stands, unless a database is held apart now.
// source is the item's data source.
func databaseRowReadPageSQL(app core.App, source, page string) (string, error) {
	stands, err := heldDatabaseStands(app)
	if err != nil || len(stands) == 0 {
		return page, err
	}
	return databaseReadPageSQL(source, page), nil
}

// databaseValueSourceSQL is the data source of the item a value is of.
const databaseValueSourceSQL = `(SELECT [[valued]].[[data_source_id]] FROM {{leafen_database_rows}} [[valued]]
	WHERE [[valued]].[[id]]={{leafen_database_row_values}}.[[row_id]])`

// databasePartPages are the pages the parts of a page's databases are read
// from: the page, and the other page of one held apart. Only for a read that
// names the database, or a thing of it: the other page's own aren't pageID's.
func databasePartPages(app core.App, pageIDs ...string) ([]string, error) {
	stands, err := heldDatabaseStands(app)
	if err != nil || len(stands) == 0 {
		return pageIDs, err
	}
	pages := slices.Clone(pageIDs)
	for _, stand := range stands {
		if slices.Contains(pageIDs, stand.Home) && !slices.Contains(pages, stand.Other) {
			pages = append(pages, stand.Other)
		}
	}
	slices.Sort(pages[len(pageIDs):])
	return pages, nil
}

// databasePartPagesSQL binds, beside the page params have by a name, the other
// pages its databases' parts are read from (databasePartPages): a list for an IN.
func databasePartPagesSQL(app core.App, params dbx.Params, name string) (string, error) {
	pageID, _ := params[name].(string)
	pages, err := databasePartPages(app, pageID)
	if err != nil {
		return "", err
	}
	list := "{:" + name + "}"
	for index, other := range pages[1:] {
		key := fmt.Sprintf("%sHeld%d", name, index)
		params[key] = other
		list += ", {:" + key + "}"
	}
	return list, nil
}

// databaseSourcePartPagesSQL is databasePartPagesSQL for the parts of one data
// source: no page where the source doesn't read as on the page params have.
func databaseSourcePartPagesSQL(app core.App, params dbx.Params, name, dataSourceID string) (string, error) {
	pageID, _ := params[name].(string)
	if home, err := databaseReadPage(app, dataSourceID, pageID); err != nil || home != pageID {
		return "NULL", err
	}
	return databasePartPagesSQL(app, params, name)
}

// heldDatabasesRead are the databases held apart that a read of some pages'
// databases meets: what it takes of them it takes as of the page they read as
// on. None, as ever but for a hold, leaves its queries as they are.
// Each is bound by its index: {:heldSource0}, {:heldHome0}, {:heldOther0}.
type heldDatabasesRead struct{ stands []heldDatabaseStand }

// readHeldDatabases binds the databases held apart that have to do with any of pageIDs.
func readHeldDatabases(app core.App, params dbx.Params, pageIDs ...string) (heldDatabasesRead, error) {
	read := heldDatabasesRead{}
	stands, err := heldDatabaseStands(app)
	if err != nil {
		return read, err
	}
	for _, sourceID := range slices.Sorted(maps.Keys(stands)) {
		stand := stands[sourceID]
		if !slices.Contains(pageIDs, stand.Home) && !slices.Contains(pageIDs, stand.Other) {
			continue
		}
		index := len(read.stands)
		params[fmt.Sprintf("heldSource%d", index)] = stand.SourceID
		params[fmt.Sprintf("heldHome%d", index)] = stand.Home
		params[fmt.Sprintf("heldOther%d", index)] = stand.Other
		read.stands = append(read.stands, stand)
	}
	return read, nil
}

// pageSQL is the page a record of alias reads as on: sourceColumn is its data
// source, and own, given, the condition that makes it a part of that source.
func (read heldDatabasesRead) pageSQL(alias, sourceColumn, own string) string {
	page := alias + ".[[page_id]]"
	if len(read.stands) == 0 {
		return page
	}
	homes := strings.Builder{}
	for index := range read.stands {
		fmt.Fprintf(&homes, " WHEN {:heldSource%d} THEN {:heldHome%d}", index, index)
	}
	source := alias + "." + sourceColumn
	if own != "" {
		source = "CASE WHEN " + own + " THEN " + source + " END"
	}
	return "CASE " + source + homes.String() + " ELSE " + page + " END"
}

// onSQL says a record of alias reads as on one of pages, a list for an IN.
func (read heldDatabasesRead) onSQL(alias, sourceColumn, own, pages string) string {
	if pages == "" {
		return "0"
	}
	if len(read.stands) == 0 {
		return alias + ".[[page_id]] IN (" + pages + ")"
	}
	others := strings.Builder{}
	for index := range read.stands {
		fmt.Fprintf(&others, ", {:heldHome%d}, {:heldOther%d}", index, index)
	}
	return "(" + alias + ".[[page_id]] IN (" + pages + others.String() + ") AND " + read.pageSQL(alias, sourceColumn, own) + " IN (" + pages + "))"
}

// partPages are the pages the parts of a data source stand on, read as on pageID.
func (read heldDatabasesRead) partPages(sourceID, pageID string) []string {
	for _, stand := range read.stands {
		if stand.SourceID == sourceID && stand.Home == pageID {
			return []string{pageID, stand.Other}
		}
	}
	return []string{pageID}
}

// hereSQL says a data source, named by an expression, is one held apart that
// reads as on pageID; awaySQL, that a part of it stands there without being so.
func (read heldDatabasesRead) hereSQL(source, pageID string) string {
	return read.among(source, pageID, true)
}
func (read heldDatabasesRead) awaySQL(source, pageID string) string {
	return read.among(source, pageID, false)
}

func (read heldDatabasesRead) among(source, pageID string, home bool) string {
	names := []string{}
	for index, stand := range read.stands {
		if home && stand.Home == pageID || !home && stand.Other == pageID {
			names = append(names, fmt.Sprintf("{:heldSource%d}", index))
		}
	}
	if len(names) == 0 {
		return "0"
	}
	return source + " IN (" + strings.Join(names, ", ") + ")"
}

// databaseOwnViewSQL says a view is its data source's own, which a move of the
// database carries; a view another block shows it through is that block's.
func databaseOwnViewSQL(view string) string { return view + ".[[container_id]]=''" }

// databaseViewReadPageSQL is the page a view reads as on in a query.
func databaseViewReadPageSQL(view string) string {
	return "CASE WHEN " + databaseOwnViewSQL(view) + " THEN " +
		databaseReadPageSQL(view+".[[data_source_id]]", view+".[[page_id]]") + " ELSE " + view + ".[[page_id]] END"
}

// resettleHeldDatabaseShares has the published pages' graphs ask again which
// of them an item of a held way back's databases is in (public_share_graph_upkeep.go):
// as its hold begins they read as on one page, and as it is let go each is
// where it stands.
func resettleHeldDatabaseShares(app core.App, jobID string) error {
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_public_share_graph_jobs}} ([[share_link_id]], [[page_id]], [[queued_at]])
		SELECT DISTINCT [[member]].[[share_link_id]], [[row]].[[id]], {:queuedAt}
		FROM {{leafen_block_move_jobs}} [[move]]
		CROSS JOIN {{leafen_block_move_database_scopes}} [[scope]] ON [[scope]].[[job_id]]=[[move]].[[job_id]]
		CROSS JOIN {{leafen_data_sources}} [[source]] ON [[source]].[[id]]=[[scope]].[[data_source_id]]
		CROSS JOIN {{leafen_database_rows}} [[row]] ON [[row]].[[owner]]=[[source]].[[owner]]
			AND [[row]].[[page_id]] IN ([[move]].[[source_page_id]],[[move]].[[destination_page_id]]) AND [[row]].[[data_source_id]]=[[source]].[[id]]
		CROSS JOIN {{leafen_public_share_graph_memberships}} [[member]]
			ON [[member]].[[page_id]] IN ([[row]].[[id]],[[move]].[[source_page_id]],[[move]].[[destination_page_id]])
		CROSS JOIN {{leafen_public_share_links}} [[link]] ON [[link]].[[id]]=[[member]].[[share_link_id]]
			AND [[link]].[[source_revision]]=[[member]].[[source_revision]] AND [[link]].[[enabled]]=1
		WHERE [[move]].[[job_id]]={:jobId}
		ON CONFLICT ([[share_link_id]], [[page_id]]) DO NOTHING
	`).Bind(dbx.Params{"jobId": jobID, "queuedAt": time.Now().UnixMilli()}).Execute()
	if err == nil {
		wakePublicShareGraphUpkeep(app)
	}
	return err
}
