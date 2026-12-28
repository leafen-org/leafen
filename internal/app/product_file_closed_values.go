package app

import (
	"bytes"
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A file in a database page's property opens to who sees that value under the
// property's access rule (database_property_access.go), as the page shows it,
// not to everyone who reads the page: so does one a template presets there,
// and one the page's versions keep from it. A file that stands where they see
// it too — another property, the page's body, another page — opens by that.

// closedFileProperties are the file properties whose values the reader
// doesn't see: in a database page (rowID), or, with none, in the templates of
// the databases on a page (pageID).
func closedFileProperties(app core.App, readerID, pageID, rowID string) (map[string]struct{}, error) {
	from, id := `{{leafen_database_rows}} AS [[of]]
		CROSS JOIN {{leafen_database_property_access}} AS [[rule]] ON [[rule]].[[data_source_id]] = [[of]].[[data_source_id]]`, rowID
	where := "[[of]].[[id]]"
	if rowID == "" {
		from, id = `{{leafen_data_sources}} AS [[of]]
		CROSS JOIN {{leafen_database_property_access}} AS [[rule]] ON [[rule]].[[data_source_id]] = [[of]].[[id]]`, pageID
		where = "[[of]].[[page_id]]"
	}
	ruled := []string{}
	if err := queryColumn(app.DB().NewQuery(`
		SELECT [[property]].[[id]] FROM `+from+`
		CROSS JOIN {{leafen_database_properties}} AS [[property]]
			ON [[property]].[[id]] = [[rule]].[[property_id]] AND [[property]].[[type]] = {:files}
		WHERE `+where+` = {:id} ORDER BY [[property]].[[id]]
	`).Bind(dbx.Params{"files": graphValueTypeFiles, "id": id}), &ruled); err != nil {
		return nil, err
	}
	closed, sight := map[string]struct{}{}, newDatabaseValueSight(app, readerID)
	for _, propertyID := range ruled {
		shown, err := sight.shows(rowID, propertyID)
		if err != nil {
			return nil, err
		}
		if !shown {
			closed[propertyID] = struct{}{}
		}
	}
	return closed, nil
}

// referencedFileShown is whether a reference shows its file to someone who
// reads the page it is on, as sight has them see the values there.
func referencedFileShown(sight *databaseValueSight, pageID, fileID string, reference readableProductFileReference) (bool, error) {
	switch reference.Kind {
	case productFileReferenceOwnerDatabaseProperty:
		return recordPropertyShown(sight.app, sight.readerID, reference.OwnerID)
	case productFileReferenceOwnerRow:
		return sight.shows(reference.OwnerID, reference.PropertyID)
	case productFileReferenceOwnerTemplate:
		return sight.shows("", reference.PropertyID)
	case productFileReferenceOwnerComment:
		on, err := commentValues(sight.app, []string{reference.OwnerID})
		if err != nil {
			return false, err
		}
		if value, found := on[reference.OwnerID]; found {
			return sight.shows(value.RowID, value.PropertyID)
		}
	case productFileReferenceOwnerPageHistory:
		if reference.OwnerID == pageHistoryNamedFilesOwner {
			return versionsShowFile(sight.app, sight.readerID, pageID, fileID)
		}
	}
	return true, nil
}

// versionsShowFile is whether the versions of a page that keep a file show it
// to the reader: any version of a page of no database, and of a database page
// one where it stands somewhere else than in the values they don't see, as
// the version's own reading leaves those out (page_history_property_access.go).
func versionsShowFile(app core.App, readerID, pageID, fileID string) (bool, error) {
	closed, err := closedFileProperties(app, readerID, "", pageID)
	if err != nil || len(closed) == 0 {
		return err == nil, err
	}
	rows, err := app.DB().NewQuery(`
		SELECT [[payload]] FROM {{leafen_page_history_events}} WHERE [[page_id]] = {:page} AND [[kind]] IN ('page', 'metadata')
		UNION ALL
		SELECT [[page_json]] FROM {{leafen_page_history_checkpoints}} WHERE [[page_id]] = {:page}
	`).Bind(dbx.Params{"page": pageID}).Rows()
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		stored := []byte{}
		if err := rows.Scan(&stored); err != nil {
			return false, err
		}
		text, err := unpackPageHistory(stored)
		if err != nil {
			return false, err
		}
		state := map[string]any{}
		if !bytes.Contains(text, []byte(fileID)) || json.Unmarshal(text, &state) != nil {
			continue
		}
		if values, _ := state["values"].(map[string]any); values != nil {
			for propertyID := range closed {
				delete(values, propertyID)
			}
		}
		shown := map[string]struct{}{}
		workspaceFileIDsNamed(state, shown)
		if _, there := shown[fileID]; there {
			return true, nil
		}
	}
	return false, rows.Err()
}

// withoutClosedValueFiles are the references but those of database pages'
// values the reader doesn't see.
func withoutClosedValueFiles(app core.App, readerID string, references []pageDuplicationFileReference) ([]pageDuplicationFileReference, error) {
	kept, sight := make([]pageDuplicationFileReference, 0, len(references)), newDatabaseValueSight(app, readerID)
	for _, reference := range references {
		if reference.OwnerKind == productFileReferenceOwnerRow {
			if shown, err := sight.shows(reference.OwnerID, reference.PropertyID); err != nil {
				return nil, err
			} else if !shown {
				continue
			}
		}
		kept = append(kept, reference)
	}
	return kept, nil
}
