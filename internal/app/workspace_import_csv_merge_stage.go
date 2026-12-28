package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	// workspaceCSVMergeOptionsKey marks a staged property that only adds
	// options; they join its options as they are when the import applies.
	workspaceCSVMergeOptionsKey = "csvMergeOptions"
	// workspaceCSVMergeShowKey marks a staged table that shows the import's
	// new properties after those it shows when the import applies.
	workspaceCSVMergeShowKey = "csvMergeShow"
)

// parseWorkspaceCSVMerge stages a CSV's rows for a database: the properties
// it makes, the options it adds and the tables that show its new properties,
// then a row for each CSV row after the header, or the header's too when the
// first row is kept as a row. An admission that names no column's property
// takes them, and the new ones, by the columns' headers
// (workspace_import_csv_merge_headers.go), kept in the admission for its job.
func parseWorkspaceCSVMerge(
	app core.App,
	ownerID, jobID string,
	admission *workspaceImportAdmission,
	reading *workspaceImportCSVReading,
) (workspaceImportItemSource, int, error) {
	records, err := readWorkspaceCSVMergeRecords(admission.Input.CSV)
	if err != nil {
		return nil, 0, err
	}
	dataSourceID := admission.MergeDataSourceID
	stored, err := loadWorkspaceCSVMergeProperties(app, dataSourceID)
	if err != nil {
		return nil, 0, err
	}
	// One closed to who brings the CSV takes no column of it (database_property_names_written.go).
	named, _, err := propertiesNamedTo(app, ownerID, stored, func(property workspaceCSVMergeProperty) string { return property.ID })
	if err != nil {
		return nil, 0, err
	}
	if len(admission.MergeColumns) == 0 {
		admission.MergeColumns, admission.MergeNewProperties, err = workspaceCSVMergeColumnsByHeader(
			records, workspaceImportCSVOptionSample(admission.Input.CSV), admission.Input.Locale, named,
		)
		if err != nil {
			return nil, 0, err
		}
	}
	created, err := workspaceCSVMergeNewProperties(app, dataSourceID, stored, admission.MergeNewProperties)
	if err != nil {
		return nil, 0, err
	}
	properties := make(map[string]workspaceCSVMergeProperty, len(named)+len(created))
	for _, property := range append(slices.Clone(named), created...) {
		properties[property.ID] = property
	}
	// The first row names the columns, and is a row too when it is kept.
	firstLine := 2
	if admission.Input.CSVKeepFirstRow {
		firstLine = 1
	}
	var workspaceID string
	if err := app.DB().NewQuery(`SELECT [[workspace]] FROM {{leafen_pages}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": admission.TargetPageID}).Row(&workspaceID); err != nil {
		return nil, 0, refusedUnlessStorage(workspaceImportInputError(), err)
	}
	mapped := make([]*workspaceCSVMergeColumn, len(admission.MergeColumns))
	columns := map[string]*workspaceCSVMergeColumn{}
	for index, raw := range admission.MergeColumns {
		propertyID := strings.TrimSpace(raw)
		if propertyID == "" {
			continue
		}
		property, found := properties[propertyID]
		_, writable := workspaceCSVMergeWritable[property.Type]
		if _, repeated := columns[propertyID]; !found || !writable || repeated {
			return nil, 0, workspaceImportInvalid(fmt.Sprintf("columnPropertyIds[%d] is no property of this database a CSV writes, or one named twice", index))
		}
		column, err := newWorkspaceCSVMergeColumn(app, ownerID, workspaceID, dataSourceID, len(records), property)
		if err != nil {
			return nil, 0, err
		}
		column.clock, column.decimalComma = reading.importerClock(), reading.decimalCommas()
		mapped[index], columns[propertyID] = column, column
	}
	if len(columns) == 0 {
		return nil, 0, workspaceImportInvalid(`columnPropertyIds names no property: give, for each of the CSV's columns in order, the property it goes into ("" leaves that column out), or leave columnPropertyIds out to pair the columns with properties by their headers`)
	}
	if firstLine == 2 {
		records = records[1:]
	}
	// A date column reads its days of two numbers in one order, its
	// property's format breaking a tie (workspace_import_csv_day_order.go).
	for index, column := range mapped {
		if column != nil && column.property.Type == graphValueTypeDate {
			column.dayOrder = reading.dayOrder(column.property.Name, workspaceImportCSVColumnCells(records, index), workspaceCSVMergeDateFormat(column.property))
		}
	}
	// A first pass over the rows finds the options and related rows they
	// name, what refuses the merge and the cells their properties can't
	// read; the rows are made again as they are staged.
	if err := stageWorkspaceCSVMergeRows(app, dataSourceID, records, mapped, reading.from(firstLine), nil); err != nil {
		return nil, 0, err
	}
	// The related rows a relation cell names that its database didn't have
	// come first, in their database's page.
	related := []workspaceImportStagedItem{}
	for _, column := range mapped {
		if column == nil || column.related == nil {
			continue
		}
		for _, row := range column.related.rows {
			item := stagedWorkspaceImportOperation(graphOperation{Kind: graphOperationKindUpsertRow, Row: &row})
			item.PageID = column.related.pageID
			related = append(related, item)
		}
	}
	items := []workspaceImportStagedItem{}
	for _, property := range created {
		column := columns[property.ID]
		if column == nil {
			return nil, 0, workspaceImportInputError()
		}
		config := map[string]any{}
		if err := json.Unmarshal([]byte(property.Config), &config); err != nil {
			return nil, 0, workspaceImportInputError()
		}
		if len(column.added) > 0 {
			if config, err = appendWorkspaceCSVMergeOptions(config, column.added); err != nil {
				return nil, 0, workspaceImportInputError()
			}
		}
		encoded, err := json.Marshal(config)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, stagedWorkspaceImportOperation(graphOperation{
			Kind: graphOperationKindUpsertProperty,
			Property: &graphProperty{
				ID: property.ID, DataSourceID: dataSourceID, Type: property.Type,
				Name: property.Name, Position: property.Position, Config: encoded,
			},
		}))
	}
	for _, property := range stored {
		column := columns[property.ID]
		if column == nil || len(column.added) == 0 {
			continue
		}
		encoded, err := json.Marshal(map[string]any{workspaceCSVMergeOptionsKey: column.added})
		if err != nil {
			return nil, 0, err
		}
		items = append(items, stagedWorkspaceImportOperation(graphOperation{
			Kind: graphOperationKindUpsertProperty,
			Property: &graphProperty{
				ID: property.ID, DataSourceID: dataSourceID, Type: property.Type,
				Name: property.Name, Position: property.Position, Config: encoded,
			},
		}))
	}
	shown, err := stageWorkspaceCSVMergeTables(app, admission.TargetPageID, dataSourceID, created)
	if err != nil {
		return nil, 0, err
	}
	before := append(append(items, shown...), related...)
	return func(emit func(workspaceImportStagedItem) error) error {
		for _, item := range before {
			if err := emit(item); err != nil {
				return err
			}
		}
		// The import's rows take its own IDs, in order.
		next := 0
		return stageWorkspaceCSVMergeRows(app, dataSourceID, records, mapped, &workspaceImportCSVReading{firstLine: firstLine}, func(item workspaceImportStagedItem) error {
			operation, row := *item.Operation, *item.Operation.Row
			row.ID = workspaceCSVMergeRowID(jobID, next)
			operation.Row = &row
			item.Operation = &operation
			next++
			return emit(item)
		})
	}, len(records), nil
}

func readWorkspaceCSVMergeRecords(value string) ([][]string, error) {
	reader := newWorkspaceImportCSVReader(value)
	records := [][]string{}
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, workspaceImportInputError()
		}
		if workspaceImportCSVRowHasValue(record) {
			records = append(records, record)
		}
	}
	if len(records) < 2 {
		return nil, workspaceImportInputError()
	}
	return records, nil
}

// workspaceCSVMergeNewProperties are the properties the import makes for
// its columns, after the database's own.
func workspaceCSVMergeNewProperties(
	app core.App,
	dataSourceID string,
	stored []workspaceCSVMergeProperty,
	requested []workspaceCSVMergeNewProperty,
) ([]workspaceCSVMergeProperty, error) {
	if len(requested) == 0 {
		return nil, nil
	}
	tail := ""
	for _, property := range stored {
		tail = max(tail, property.Position)
	}
	base, err := databasePositionAfter(tail)
	if err != nil || len(base)+4 > maxGraphPositionLength {
		return nil, workspaceImportInputError()
	}
	created := make([]workspaceCSVMergeProperty, 0, len(requested))
	seen := map[string]struct{}{}
	for index, request := range requested {
		if _, allowed := workspaceCSVMergeNewTypes[strings.TrimSpace(request.Type)]; !allowed {
			return nil, workspaceImportInputError()
		}
		config := request.Config
		if config == nil {
			config = map[string]any{}
		}
		encoded, err := json.Marshal(config)
		property := graphProperty{
			ID: request.ID, DataSourceID: dataSourceID, Type: request.Type, Name: request.Name,
			Position: fmt.Sprintf("%s%04d", base, index), Config: encoded,
		}
		if err != nil || normalizeGraphProperty(&property) != nil {
			return nil, workspaceImportInputError()
		}
		if _, repeated := seen[property.ID]; repeated {
			return nil, workspaceImportInputError()
		}
		seen[property.ID] = struct{}{}
		var exists int
		if err := app.DB().NewQuery(`
			SELECT COUNT(*) FROM {{leafen_database_properties}} WHERE [[id]] = {:id}
		`).Bind(dbx.Params{"id": property.ID}).Row(&exists); err != nil {
			return nil, err
		}
		if exists > 0 {
			return nil, workspaceImportInputError()
		}
		created = append(created, workspaceCSVMergeProperty{
			ID: property.ID, Type: property.Type, Name: property.Name,
			Position: property.Position, Config: string(property.Config),
		})
	}
	return created, nil
}

// stageWorkspaceCSVMergeTables stages the database's tables that show its new
// properties only where they are named: those that list the properties they
// show, and those that keep an order of their columns, one a CSV made among
// them, which take the CSV's new columns after their own in the CSV's order
// rather than by name.
func stageWorkspaceCSVMergeTables(
	app core.App,
	pageID, dataSourceID string,
	created []workspaceCSVMergeProperty,
) ([]workspaceImportStagedItem, error) {
	if len(created) == 0 {
		return nil, nil
	}
	ids := make([]string, len(created))
	for index, property := range created {
		ids[index] = property.ID
	}
	views := []struct {
		ID          string `db:"id"`
		ContainerID string `db:"container_id"`
		Name        string `db:"name"`
		Position    string `db:"position"`
		Config      string `db:"config"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[container_id]], [[name]], [[position]], [[config]] FROM {{leafen_database_views}}
		WHERE [[page_id]] = {:pageId} AND [[data_source_id]] = {:dataSourceId} AND [[type]] = {:table}
		ORDER BY [[position]], [[id]]
	`).Bind(dbx.Params{"pageId": pageID, "dataSourceId": dataSourceID, "table": graphViewTypeTable}).All(&views); err != nil {
		return nil, err
	}
	items := []workspaceImportStagedItem{}
	for _, view := range views {
		config := map[string]any{}
		if json.Unmarshal([]byte(view.Config), &config) != nil {
			continue
		}
		if !workspaceCSVMergeTablePlaces(config) {
			continue
		}
		encoded, err := json.Marshal(map[string]any{workspaceCSVMergeShowKey: ids})
		if err != nil {
			return nil, err
		}
		items = append(items, stagedWorkspaceImportOperation(graphOperation{
			Kind: graphOperationKindUpsertView,
			View: &graphDatabaseView{
				ID: view.ID, DataSourceID: dataSourceID, ContainerID: view.ContainerID, Type: graphViewTypeTable,
				Name: view.Name, Position: view.Position, Config: encoded,
			},
		}))
	}
	return items, nil
}

// stageWorkspaceCSVMergeRows stages a row for each CSV row, after the
// database's last row in the CSV's order; a cell its property can't read is
// left empty and counted.
func stageWorkspaceCSVMergeRows(
	app core.App,
	dataSourceID string,
	records [][]string,
	mapped []*workspaceCSVMergeColumn,
	reading *workspaceImportCSVReading,
	emit func(workspaceImportStagedItem) error,
) error {
	firstLine := reading.firstLine
	var tail string
	if err := app.DB().NewQuery(`
		SELECT COALESCE(MAX([[row]].[[position]]), '') FROM {{leafen_database_rows}} AS [[row]] WHERE ` + databaseSourceRowsSQL("[[row]]", "{:dataSourceId}") + `
	`).Bind(dbx.Params{"dataSourceId": dataSourceID}).Row(&tail); err != nil {
		return err
	}
	base, err := databasePositionAfter(tail)
	if err != nil || len(base)+8 > maxGraphPositionLength {
		return workspaceImportInputError()
	}
	for index, cells := range records {
		values := map[string]graphRowValue{}
		for column, target := range mapped {
			if target == nil || column >= len(cells) || strings.TrimSpace(cells[column]) == "" {
				continue
			}
			if value, ok := target.value(cells[column]); ok {
				values[target.property.ID] = graphRowValue{Type: target.property.Type, Value: value}
			} else {
				reading.missed(target.property.Name, index)
			}
			// A new option longer than an option's name may be refuses the
			// merge, as Notion's fails (seen 2026-10-14).
			if target.tooLong {
				return workspaceImportInvalid(fmt.Sprintf("line %d: a new option for %q is longer than %d characters",
					firstLine+index, target.property.Name, workspaceCSVMergeNewOptionNameRunes))
			}
		}
		row := &graphDatabaseRow{
			ID: fmt.Sprintf("csv-merge-row-%d", index), DataSourceID: dataSourceID,
			Position: fmt.Sprintf("%s%08d", base, index), Values: values,
		}
		if err := normalizeGraphRow(row, nil); err != nil {
			return workspaceImportInputError()
		}
		if emit != nil {
			if err := emit(stagedWorkspaceImportOperation(graphOperation{Kind: graphOperationKindUpsertRow, Row: row})); err != nil {
				return err
			}
		}
	}
	return nil
}
