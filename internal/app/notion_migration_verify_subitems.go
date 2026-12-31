package app

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
)

// The check's sub-items: in a database whose sub-items are on, each row the
// run brought stands under the row its Parent item names. A move that turned
// them on and left the rows side by side had every relation right, and the
// check said nothing differed (2026-12-30). A row somebody moved here has its
// Parent item moved with it, so one that differs is the run's.
const notionMigrationVerifyRunAgainFix = "leafen_notion_migration_run: running the move again puts it under its parent"

func (v *notionMigrationVerifier) subitems() error {
	for _, dataSourceID := range slices.Compact(slices.Sorted(maps.Values(v.sources))) {
		pair, _, err := notionImportSubitemsOn(v.app, dataSourceID)
		if err != nil {
			return err
		}
		if pair == nil {
			continue
		}
		moves, err := databaseSubitemRenests(v.app, dataSourceID, *pair)
		if err != nil {
			return err
		}
		if len(moves) == 0 {
			continue
		}
		if err := v.misplaced(dataSourceID, *pair, moves); err != nil {
			return err
		}
	}
	return nil
}

// misplaced lists those of the rows that came from the source, in its order.
func (v *notionMigrationVerifier) misplaced(dataSourceID string, pair databaseSubitemPair, moves map[string]databaseSubitemRenest) error {
	parents := map[string]string{}
	for rowID, move := range moves {
		parents[rowID] = move.parent
	}
	encoded, err := json.Marshal(parents)
	if err != nil {
		return err
	}
	rows := []struct {
		ID       string `db:"id"`
		Title    string `db:"title"`
		Parent   string `db:"parent_title"`
		StandsID string `db:"stands_id"`
		Stands   string `db:"stands_title"`
	}{}
	if err := v.app.DB().NewQuery(`
		SELECT [[row]].[[id]], COALESCE([[page]].[[title]], '') AS [[title]], COALESCE([[parent]].[[title]], '') AS [[parent_title]],
			COALESCE([[row]].[[subitem_parent_id]], '') AS [[stands_id]], COALESCE([[stands]].[[title]], '') AS [[stands_title]]
		FROM json_each({:moves}) AS [[move]]
		JOIN {{leafen_notion_import_mappings}} AS [[mapping]] ON [[mapping]].[[job_id]]={:jobId} AND [[mapping]].[[kind]]='row'
			AND [[mapping]].[[native_id]]=[[move]].[[key]]
		JOIN {{leafen_notion_import_sources}} AS [[source]] ON [[source]].[[job_id]]={:jobId} AND [[source]].[[source_id]]=[[mapping]].[[source_id]]
			AND [[source]].[[kind]]='row' AND instr([[source]].[[text]], {:countedTemplate})=0 AND instr([[source]].[[text]], {:countedTrashed})=0
		JOIN {{leafen_database_rows}} AS [[row]] ON [[row]].[[id]]=[[move]].[[key]]
		JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]]=[[row]].[[id]]
		LEFT JOIN {{leafen_pages}} AS [[parent]] ON [[parent]].[[id]]=[[move]].[[value]]
		LEFT JOIN {{leafen_pages}} AS [[stands]] ON [[stands]].[[id]]=[[row]].[[subitem_parent_id]]
		ORDER BY [[source]].[[sequence]]
	`).Bind(notionImportCountedParams(dbx.Params{"jobId": v.jobID, "moves": string(encoded)})).All(&rows); err != nil {
		return err
	}
	untitled := notionMigrationVerifyText[accountLanguageEn]["untitled"]
	if text := notionMigrationVerifyText[v.language]; text != nil {
		untitled = text["untitled"]
	}
	named := func(id, title string) string {
		if id == "" {
			return ""
		}
		return cmpOr(strings.TrimSpace(title), untitled)
	}
	database := notionMigrationVerifyDatabase(v.sourceKey(dataSourceID))
	for _, row := range rows {
		pages := slices.DeleteFunc([]string{parents[row.ID], row.StandsID}, func(id string) bool { return id == "" })
		v.differ(notionMigrationVerifyDifference{
			Kind: notionMigrationVerifyKindSubitem, Setting: notionMigrationVerifySettingParent, NotionID: database, ID: row.ID,
			Title: named(row.ID, row.Title), Notion: named(parents[row.ID], row.Parent), Leafen: named(row.StandsID, row.Stands),
			Reason: notionMigrationVerifyUnexplained, Fix: notionMigrationVerifyRunAgainFix,
			About: notionMigrationVerifyRowNamed(row.ID, pair.Parent, pages...),
		})
	}
	return nil
}
