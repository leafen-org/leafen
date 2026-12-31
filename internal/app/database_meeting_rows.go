package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// databaseMeetingRowIcon is the gray calendar a meeting notes database
// gives each meeting made there by hand ("+ 새 회의"), its date today.
// The date is the maker's day, which their screen gives the row
// (web lib/newRowStart.ts); the icon is the database's, given here.
const databaseMeetingRowIcon = "calendar:gray"

// prepareDatabaseRowsMade readies the rows a write makes in databases that
// say how they start — a Sprints database's (prepareDatabaseSprintRows) —
// and lists those of a meeting notes database, which get the calendar. A
// form's answer is not a meeting made by hand.
func prepareDatabaseRowsMade(app core.App, pageID string, operations []graphOperation, formResponse bool) ([]string, error) {
	if err := prepareDatabaseSprintRows(app, pageID, operations); err != nil || formResponse {
		return nil, err
	}
	return prepareDatabaseMeetingRows(app, pageID, operations)
}

// prepareDatabaseMeetingRows finds the rows a write makes in a meeting notes
// database: one made from the meeting notes template or of the
// meeting_notes type an import or the API brings (notionStoredDatabaseType).
func prepareDatabaseMeetingRows(app core.App, pageID string, operations []graphOperation) ([]string, error) {
	meeting, made := map[string]bool{}, []string(nil)
	for _, operation := range operations {
		if operation.Kind != graphOperationKindUpsertRow || operation.Row == nil || operation.Row.DataSourceID == "" {
			continue
		}
		row := operation.Row
		is, known := meeting[row.DataSourceID]
		if !known {
			count := 0
			if err := app.DB().NewQuery(`
				SELECT COUNT(*) FROM {{leafen_data_sources}}
				WHERE [[id]] = {:id} AND ([[starter_template]] = {:template} OR [[database_type]] = {:type})
			`).Bind(dbx.Params{"id": row.DataSourceID, "template": databaseStarterMeetings, "type": notionDatabaseTypeMeetingNotes}).Row(&count); err != nil {
				return nil, err
			}
			is = count > 0
			meeting[row.DataSourceID] = is
		}
		if !is {
			continue
		}
		if stored, err := databaseRowRecordSource(app, pageID, row.ID); err != nil {
			return nil, err
		} else if stored == row.DataSourceID {
			continue
		}
		made = append(made, row.ID)
	}
	return made, nil
}

// giveDatabaseMeetingRowsIcon gives the rows made in a meeting notes database
// the calendar, unless they came with an icon of their own.
func giveDatabaseMeetingRowsIcon(app core.App, rowIDs []string) error {
	for _, rowID := range rowIDs {
		if _, err := app.DB().NewQuery(`
			UPDATE {{leafen_pages}} SET [[icon]] = {:icon}, [[icon_type]] = {:iconType}
			WHERE [[id]] = {:id} AND [[data_source_id]] != '' AND [[icon]] = ''
		`).Bind(dbx.Params{"icon": databaseMeetingRowIcon, "iconType": nativeIconType, "id": rowID}).Execute(); err != nil {
			return err
		}
	}
	return nil
}
