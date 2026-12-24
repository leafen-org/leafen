package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a workspace keeps of people apart from its pages' bodies: page
// titles, databases' templates and automations, comments, and what is kept
// to be brought back — a deleted block, a value whose property went, the
// values and settings a property had before its type changed. Whoever it
// names is named anew with the rest (people_named_here.go).

// peopleApartTable is a table that keeps them, its workspace's rows by where.
type peopleApartTable struct {
	name, where string
	// kept says it holds what goes back into a page some day.
	kept bool
	// also is written with a row named anew.
	also    string
	columns []namedPeopleColumn
}

// namedPeopleColumn is a column that names people, and whether it is rich
// text through and through.
type namedPeopleColumn struct {
	name     string
	richText bool
}

var peopleApartTables = []peopleApartTable{
	{name: "leafen_pages", where: "[[workspace]] = {:workspaceId}", columns: []namedPeopleColumn{{name: "title_spans", richText: true}}},
	{name: "leafen_database_templates", where: "[[workspace_id]] = {:workspaceId}",
		columns: []namedPeopleColumn{{name: "properties_json"}, {name: "property_spans_json", richText: true}, {name: "blocks_json"}}},
	// An automation is on its next revision, as its editor and its runs tell
	// one from what they read before.
	{name: "leafen_database_automation_definitions", where: "[[workspace_id]] = {:workspaceId}", also: ", [[revision]] = [[revision]] + 1",
		columns: []namedPeopleColumn{{name: "trigger_json"}, {name: "action_json"}}},
	{name: "leafen_comments", where: "[[workspace_id]] = {:workspaceId}", columns: []namedPeopleColumn{{name: "body_json"}}},
	{name: "leafen_block_trash_tombstones", kept: true, where: "[[workspace_id]] = {:workspaceId}", columns: []namedPeopleColumn{{name: "snapshot_json"}}},
	{name: "leafen_database_row_kept_values", kept: true, where: "[[page_id]] IN (SELECT [[id]] FROM {{leafen_pages}} WHERE [[workspace]] = {:workspaceId})",
		columns: []namedPeopleColumn{{name: "value"}, {name: "spans", richText: true}}},
	{name: "leafen_database_property_conversions", kept: true, where: "[[workspace_id]] = {:workspaceId}", columns: []namedPeopleColumn{{name: "from_config"}}},
	{name: "leafen_database_property_conversion_cells", kept: true,
		where:   "[[conversion_id]] IN (SELECT [[id]] FROM {{leafen_database_property_conversions}} WHERE [[workspace_id]] = {:workspaceId})",
		columns: []namedPeopleColumn{{name: "value"}, {name: "spans", richText: true}}},
}

// peopleApartRecord is a column of a row that can name one of the people.
type peopleApartRecord struct {
	table  peopleApartTable
	column namedPeopleColumn
	rowID  int64
}

// peopleNamedApart finds what a workspace keeps apart that can name one of
// the people. It reads the workspace's titles and comments whole, so a
// runner reads it before its write, which then holds no one up for it.
func peopleNamedApart(app core.App, workspaceID string, people peopleNamedHere) ([]peopleApartRecord, error) {
	records := []peopleApartRecord{}
	if len(people) == 0 {
		return records, nil
	}
	for _, table := range peopleApartTables {
		for _, column := range table.columns {
			rows := []int64{}
			if err := app.DB().NewQuery(`SELECT [[rowid]] FROM {{` + table.name + `}} WHERE ` + table.where + ` AND ` + people.markedSQL("[["+column.name+"]]")).
				Bind(dbx.Params{"workspaceId": workspaceID}).Column(&rows); err != nil {
				return nil, err
			}
			for _, rowID := range rows {
				records = append(records, peopleApartRecord{table: table, column: column, rowID: rowID})
			}
		}
	}
	return records, nil
}

// namePeopleApart names the people here in the records found, read again as
// they are now, and says how many named any, whoever waits left as they are
// (people_rule_waits.go). It is no one's edit: none of them reads as changed
// by it.
func namePeopleApart(app core.App, records []peopleApartRecord, people peopleNamedHere, waiting peopleRuleWaiting) (int, error) {
	written, comments := 0, []int64{}
	for _, record := range records {
		stored := []string{}
		if err := app.DB().NewQuery(`SELECT [[` + record.column.name + `]] FROM {{` + record.table.name + `}} WHERE [[rowid]] = {:row}`).
			Bind(dbx.Params{"row": record.rowID}).Column(&stored); err != nil {
			return written, err
		}
		if len(stored) == 0 || stored[0] == "" {
			continue
		}
		allowed := waiting.inText(people, stored[0])
		if record.table.kept {
			allowed = waiting.inKept(people)
		} else if record.column.richText || record.table.name == "leafen_comments" {
			allowed = people
		}
		named, err := allowed.stored("", stored[0], record.column.richText)
		if err != nil {
			return written, err
		}
		if named == "" {
			continue
		}
		if _, err := app.DB().NewQuery(`UPDATE {{` + record.table.name + `}} SET [[` + record.column.name + `]] = {:written}` + record.table.also + ` WHERE [[rowid]] = {:row}`).
			Bind(dbx.Params{"written": named, "row": record.rowID}).Execute(); err != nil {
			return written, err
		}
		written++
		if record.table.name == "leafen_comments" {
			comments = append(comments, record.rowID)
		}
	}
	return written, advanceCommentsNamed(app, comments)
}

// nameWorkspacePeopleApart names the people here in all a workspace keeps
// apart, in the caller's transaction.
func nameWorkspacePeopleApart(app core.App, workspaceID string, people peopleNamedHere, waiting peopleRuleWaiting) error {
	records, err := peopleNamedApart(app, workspaceID, people)
	if err != nil {
		return err
	}
	_, err = namePeopleApart(app, records, people, waiting)
	return err
}

// advanceCommentsNamed has open comment panels read these comments' pages
// again.
func advanceCommentsNamed(app core.App, rows []int64) error {
	encoded, err := json.Marshal(rows)
	if err != nil || len(rows) == 0 {
		return err
	}
	pages := []string{}
	if err := app.DB().NewQuery(`SELECT DISTINCT [[page_id]] FROM {{leafen_comments}} WHERE [[rowid]] IN (SELECT [[value]] FROM json_each({:rows}))`).
		Bind(dbx.Params{"rows": string(encoded)}).Column(&pages); err != nil {
		return err
	}
	for _, pageID := range pages {
		if err := advanceCommentPageRevision(app, pageID); err != nil {
			return err
		}
	}
	return nil
}
