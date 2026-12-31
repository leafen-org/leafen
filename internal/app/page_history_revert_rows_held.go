package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A row the reverted versions added goes to the trash with all it holds: its
// page's body, the pages under that and its sub-items. So it goes only while
// nobody else put anything there: one whose page, or a page under it, someone
// else wrote in after them, that holds a page or a sub-item of someone
// else's, or that someone else gave an icon or a cover, stays as it is,
// named. Only its values were asked after, and a page a person had written
// notes in went to the trash with an agent's row, unsaid (2026-12-29).

// pageHistoryRevertRowGoing is a row the reverted versions added, or brought
// back, that is to go to the trash, and whether its values were changed since.
type pageHistoryRevertRowGoing struct {
	authority databaseRowPageAuthority
	row       *pageHistoryRevertRow
	changed   bool
}

// pageHistoryRevertRowsHeld are the reasons, by row, for which rows that are
// to go stay instead. with says which versions are the reverted ones. The
// first version of a page under a row is its making; a row's own is only
// where its history begins.
func pageHistoryRevertRowsHeld(
	app core.App, going []pageHistoryRevertRowGoing, with func(storedPageHistoryVersion) bool,
) (map[string]string, error) {
	reasons, since, rows := map[string]string{}, map[string]int64{}, map[string]*pageHistoryRevertRow{}
	for _, row := range going {
		if row.changed {
			reasons[row.authority.RowID] = pageHistoryRevertChangedLater
		} else {
			since[row.authority.RowID], rows[row.authority.RowID] = row.row.Since, row.row
		}
	}
	if len(since) == 0 {
		return reasons, nil
	}
	encoded, err := json.Marshal(since)
	if err != nil {
		return nil, err
	}
	params := dbx.Params{"rows": string(encoded)}
	written := []struct {
		storedPageHistoryVersion
		RowID string `db:"row_id"`
	}{}
	if err := app.DB().NewQuery(`
		WITH RECURSIVE [[held]] ([[row_id]], [[since]], [[page_id]]) AS (
			SELECT [[key]], [[value]], [[key]] FROM json_each({:rows})
			UNION
			SELECT [[held]].[[row_id]], [[held]].[[since]], [[page]].[[id]] FROM [[held]]
			CROSS JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[parent_id]] = [[held]].[[page_id]] AND [[page]].[[data_source_id]] = ''
		)
		SELECT [[held]].[[row_id]], [[version]].[[id]], [[version]].[[page_id]], [[version]].[[version_cursor]], [[version]].[[actor_id]],
			[[version]].[[source]], [[version]].[[created_at]], [[version]].[[connection_name]], [[version]].[[connection_id]]
		FROM [[held]] CROSS JOIN {{leafen_page_history_versions}} AS [[version]] ON [[version]].[[page_id]] = [[held]].[[page_id]]
		WHERE [[version]].[[created_at]] > [[held]].[[since]]
			AND ([[version]].[[source]] = '` + pageHistoryVersionBaseline + `' AND [[version]].[[page_id]] != [[held]].[[row_id]]
				OR [[version]].[[source]] != '` + pageHistoryVersionBaseline + `' AND ` + pageHistoryEditVersion("version") + `)
	`).Bind(params).All(&written); err != nil {
		return nil, err
	}
	looks := map[string]bool{}
	for _, version := range written {
		if reasons[version.RowID] != "" || with(version.storedPageHistoryVersion) {
			continue
		}
		// A row's own page keeps a version of its values too, asked after apart.
		if source := version.Source; version.PageID == version.RowID && (source == pageHistoryEventPage || source == pageHistoryEventMetadata) {
			same, asked := looks[version.RowID]
			if !asked {
				if same, err = pageHistoryRowLooksAsThen(app, version.RowID, rows[version.RowID].At); err != nil {
					return nil, err
				}
				looks[version.RowID] = same
			}
			if same {
				continue
			}
		}
		reasons[version.RowID] = pageHistoryRevertChangedLater
	}
	subitems := []struct {
		ID       string `db:"id"`
		ParentID string `db:"subitem_parent_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[child]].[[id]], [[child]].[[subitem_parent_id]] FROM json_each({:rows}) AS [[going]]
		CROSS JOIN {{leafen_database_rows}} AS [[row]] ON [[row]].[[id]] = [[going]].[[key]]
		CROSS JOIN {{leafen_database_rows}} AS [[child]] ON [[child]].[[owner]] = [[row]].[[owner]]
			AND [[child]].[[workspace_id]] = [[row]].[[workspace_id]] AND [[child]].[[page_id]] = [[row]].[[page_id]]
			AND [[child]].[[data_source_id]] = [[row]].[[data_source_id]] AND [[child]].[[subitem_parent_id]] = [[row]].[[id]]
		WHERE ` + databaseRowNotTrashedSQL("[[child]].[[id]]"),
	).Bind(params).All(&subitems); err != nil {
		return nil, err
	}
	for held := true; held; {
		held = false
		for _, child := range subitems {
			if _, goes := since[child.ID]; reasons[child.ParentID] == "" && (!goes || reasons[child.ID] != "") {
				reasons[child.ParentID] = pageHistoryRevertHoldsLaterBlock
				held = true
			}
		}
	}
	return reasons, nil
}

// pageHistoryRowLooksAsThen is whether a row's page reads as it did at a
// moment apart from its values: its icon, its cover, how its text is set.
func pageHistoryRowLooksAsThen(app core.App, rowID string, at int64) (bool, error) {
	then, err := pageHistoryRowStateAt(app, rowID, at)
	if err != nil {
		return false, err
	}
	page, err := app.FindRecordById(pagesCollection, rowID)
	if err != nil {
		return false, err
	}
	now, err := pageHistoryPageStateFor(app, page)
	if err != nil {
		return false, err
	}
	then.Values, now.Values, then.Title, now.Title = nil, nil, "", ""
	left, err := json.Marshal(then)
	if err != nil {
		return false, err
	}
	right, err := json.Marshal(now)
	return pageHistorySameJSON(string(left), string(right)), err
}
