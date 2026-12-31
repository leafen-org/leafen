package app

import (
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A property made a number reads its cells' words as one column, in the
// decimal mark they show (decimal_mark.go), as a CSV's number column is read
// (workspace_import_csv_numbers.go): with a "0,125" in it "1.234" is 1234,
// with a "0.125" 1.234. A column whose cells all read two ways goes by how
// the person who changes the type writes numbers. Which it is is kept with
// the conversion as the type changes: its cells are converted a turn at a
// time, and those converted no longer say. Before, every comma but one before
// one or two last digits parted thousands, so a text "0,125" became 125.

// databasePropertyConversionNumbers is numberMarks as a conversion keeps it.
type databasePropertyConversionNumbers struct {
	DecimalComma    bool   `json:"decimalComma,omitempty"`
	SpacedThousands bool   `json:"spacedThousands,omitempty"`
	Settled         string `json:"settled,omitempty"`
}

// numbers are the marks the conversion's words read in, nil for one that
// makes no number or was recorded before they were kept (writtenNumber).
func (conversion storedDatabasePropertyConversion) numbers() *numberMarks {
	kept := databasePropertyConversionNumbers{}
	if conversion.NumberMarks == "" || json.Unmarshal([]byte(conversion.NumberMarks), &kept) != nil {
		return nil
	}
	marks := numberMarks{decimalComma: kept.DecimalComma, spacedThousands: kept.SpacedThousands}
	for _, mark := range kept.Settled {
		marks.settled = mark
	}
	return &marks
}

// settleDatabasePropertyConversionNumbers finds how a recorded conversion to
// a number reads its cells' words and keeps it; another conversion has none.
func settleDatabasePropertyConversionNumbers(app core.App, id string) error {
	conversion, err := loadDatabasePropertyConversion(app, id)
	if err != nil || conversion.ToType != graphValueTypeNumber {
		return err
	}
	marks, err := personNumberMarks(app, conversion.ActorID)
	if err != nil {
		return err
	}
	history, err := loadDatabasePropertyConversionHistory(app, conversion)
	if err != nil {
		return err
	}
	reader, err := newDatabasePropertyConversionReader(app, history, nil)
	if err != nil {
		return err
	}
	var failed error
	marks = marks.in(func(yield func(string) bool) {
		failed = eachDatabasePropertyConversionTurn(app, history, func(turn *databasePropertyConversionTurn) (bool, error) {
			for _, cell := range turn.cells() {
				words, err := reader.words(turn.stored[cell.RowID])
				if err != nil {
					return false, err
				}
				for number := range writtenNumberTexts(words) {
					if !yield(number) {
						return false, nil
					}
				}
			}
			return true, nil
		})
	})
	if failed != nil {
		return failed
	}
	kept := databasePropertyConversionNumbers{DecimalComma: marks.decimalComma, SpacedThousands: marks.spacedThousands}
	if marks.settled != 0 {
		kept.Settled = string(marks.settled)
	}
	encoded, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	result, err := app.DB().NewQuery(`UPDATE {{leafen_database_property_conversions}} SET [[number_marks]]={:marks}
		WHERE [[id]]={:id}`).Bind(dbx.Params{"id": id, "marks": string(encoded)}).Execute()
	return requireDatabaseMutationJobUpdate(result, err)
}

// words are what a cell's value says as text, less what it mentions.
func (reader *databasePropertyConversionReader) words(value databasePropertyConversionStored) (string, error) {
	if len(value.value) == 0 || string(value.value) == "null" || value.valueType == reader.conversion.ToType ||
		databasePropertyConversionMentionedByText(value.valueType) {
		return "", nil
	}
	rules, err := reader.rulesOf(value)
	if err != nil {
		return "", err
	}
	return rules.sourceText(databasePropertyConversionOwnWords(value))
}

// databasePropertyConversionCellsPerScan is how many cells of a column are
// read at a time where it is read whole as its type changes.
const databasePropertyConversionCellsPerScan = 2000

// eachDatabasePropertyConversionTurn reads a recorded conversion's cells from
// its first as its turns will, before any of them, until each says to stop.
func eachDatabasePropertyConversionTurn(
	app core.App, history databasePropertyConversionHistory, each func(*databasePropertyConversionTurn) (bool, error),
) error {
	after := ""
	for {
		turn, err := planDatabasePropertyConversionCells(app, history, after, databasePropertyConversionCellsPerScan)
		if err != nil {
			return err
		}
		if goOn, err := each(&turn); err != nil || !goOn || turn.complete {
			return err
		}
		cells := turn.cells()
		after = cells[len(cells)-1].RowID
	}
}

func ensureNativePropertyConversionNumberMarksSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`ALTER TABLE {{leafen_database_property_conversions}}
		ADD COLUMN [[number_marks]] TEXT NOT NULL DEFAULT ''`).Execute(); err != nil {
		return err
	}
	return validateNativePropertyConversionNumberMarksSchema(app)
}

func validateNativePropertyConversionNumberMarksSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_database_property_conversions')
		WHERE [[name]] = 'number_marks' AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
