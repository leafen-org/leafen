package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Naming a person anew in what a page keeps is no one's edit, so each block,
// view, property and database it writes keeps who changed it last and when,
// and no one is told of a mention that stood already. A block's last editor
// may be someone kept by name, whose edit stands only while its time does
// (notion_imported_block_authors.go).

type namedPeopleStamp struct {
	table string
	ID    string `db:"id"`
	By    string `db:"by"`
	// At is the time as text, which its column keeps as its own.
	At string `db:"at"`
}

// namedPeopleStamps reads who last changed what the operations write, and
// the blocks named beside them, and when.
func namedPeopleStamps(app core.App, operations []graphOperation, blockIDs []string) ([]namedPeopleStamp, error) {
	written := map[string][]string{"leafen_blocks": blockIDs}
	for _, operation := range operations {
		switch {
		case operation.View != nil:
			written["leafen_database_views"] = append(written["leafen_database_views"], operation.View.ID)
		case operation.Property != nil:
			written["leafen_database_properties"] = append(written["leafen_database_properties"], operation.Property.ID)
		case operation.DataSource != nil:
			written["leafen_data_sources"] = append(written["leafen_data_sources"], operation.DataSource.ID)
		case operation.Row != nil:
			// A row keeps its own (PreserveRowEditStamps); its page's record too.
			written["leafen_pages"] = append(written["leafen_pages"], operation.Row.ID)
		}
	}
	stamps := []namedPeopleStamp{}
	for table, ids := range written {
		if len(ids) == 0 {
			continue
		}
		encoded, err := json.Marshal(ids)
		if err != nil {
			return nil, err
		}
		by := "''"
		if namedPeopleStampedBy[table] {
			by = "[[last_edited_by]]"
		}
		rows := []namedPeopleStamp{}
		if err := app.DB().NewQuery(`SELECT [[id]], ` + by + ` AS [[by]], CAST([[updated]] AS TEXT) AS [[at]] FROM {{` + table + `}}
			WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))`).Bind(dbx.Params{"ids": string(encoded)}).All(&rows); err != nil {
			return nil, err
		}
		for _, row := range rows {
			row.table = table
			stamps = append(stamps, row)
		}
	}
	return stamps, nil
}

// namedPeopleStampedBy are the tables that say who last changed a record.
var namedPeopleStampedBy = map[string]bool{"leafen_blocks": true, "leafen_database_views": true, "leafen_pages": true}

// restoreNamedPeopleStamps puts them back after the write, in its
// transaction.
func restoreNamedPeopleStamps(app core.App, stamps []namedPeopleStamp) error {
	for _, stamp := range stamps {
		set := "[[updated]] = {:at}"
		if namedPeopleStampedBy[stamp.table] {
			set += ", [[last_edited_by]] = {:by}"
		}
		if _, err := app.DB().NewQuery(`UPDATE {{` + stamp.table + `}} SET ` + set + ` WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"at": stamp.At, "by": stamp.By, "id": stamp.ID}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// carryNamedPersonMentions makes the mentions a page is known to hold those
// of the people here: they were made where they came from, and naming who
// they mention isn't mentioning them.
func carryNamedPersonMentions(app core.App, pageID string, people peopleNamedHere) error {
	encoded, err := json.Marshal(people)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`UPDATE OR REPLACE {{leafen_page_person_mentions}}
		SET [[user_id]] = (SELECT [[one]].[[value]] FROM json_each({:people}) AS [[one]] WHERE [[one]].[[key]] = {{leafen_page_person_mentions}}.[[user_id]])
		WHERE [[page_id]] = {:pageId} AND [[user_id]] IN (SELECT [[key]] FROM json_each({:people}))`).
		Bind(dbx.Params{"pageId": pageID, "people": string(encoded)}).Execute()
	return err
}
