package app

import (
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A formula names the properties of other databases it reads through a
// relation, and who reads the formula may not open such a database: its values
// come out empty for them, and the formula's text goes on telling what its
// properties are called. So a property of a database that doesn't open to the
// reader is closed to them there as one whose access rule shows them nothing
// is, with no rule anywhere: the formula names it by its ID
// (settings_as_shown.go), and written back, whatever else of it they changed,
// names it as it did (formulaKept). A step of a button or an automation with
// such a formula is closed to them whole (stepReadsClosed). What a relation
// called its other side there is left out as where a rule closes that side
// (pairClosed).

// formulaClosedReadsKey is, in a formula's settings as they are shown, the IDs
// by which the formula names what is closed to the reader, for its editor to
// show as such. It is never kept.
const formulaClosedReadsKey = "formulaClosedReads"

// formulaTable is a database a formula reaches, and the page it is on.
type formulaTable struct {
	ID     string `db:"id"`
	PageID string `db:"page_id"`
}

// tablesOpening tells which of some databases open to who reads a formula.
type tablesOpening func(tables []formulaTable) (map[string]bool, error)

// tablesOpenTo are the databases a person opens: those on a page of theirs,
// one in the trash too, and one shared with them on its own.
func tablesOpenTo(app core.App, readerID string) tablesOpening {
	return func(tables []formulaTable) (map[string]bool, error) {
		pages := make([]string, 0, len(tables))
		for _, table := range tables {
			if !slices.Contains(pages, table.PageID) {
				pages = append(pages, table.PageID)
			}
		}
		readable, err := openablePageIDs(app, readerID, pages)
		if err != nil {
			return nil, err
		}
		open := make(map[string]bool, len(tables))
		for _, table := range tables {
			if open[table.ID] = readable[table.PageID]; open[table.ID] {
				continue
			}
			_, err := authorizeSourceReader(app, readerID, table.PageID, table.ID)
			if storageFailure(err) {
				return nil, err
			}
			open[table.ID] = err == nil
		}
		return open, nil
	}
}

// eachTableOpening is tablesOpening for a reader asked of one database at a time.
func eachTableOpening(opens func(dataSourceID string) (bool, error)) tablesOpening {
	return func(tables []formulaTable) (map[string]bool, error) {
		open := make(map[string]bool, len(tables))
		for _, table := range tables {
			is, err := opens(table.ID)
			if err != nil {
				return nil, err
			}
			open[table.ID] = is
		}
		return open, nil
	}
}

// everyTableOpens is tablesOpening for settings kept where whoever reads them
// is asked again.
func everyTableOpens(tables []formulaTable) (map[string]bool, error) {
	open := make(map[string]bool, len(tables))
	for _, table := range tables {
		open[table.ID] = true
	}
	return open, nil
}

// reachedTables are a data source and the databases a formula of it reaches
// through relations. A relation deleted from its database leads on, and so do
// one that led elsewhere before and one deleted for good, for the formulas that
// go on naming what they read there (database_relation_former_targets.go).
func (sight *settingsSight) reachedTables(dataSourceID string) ([]formulaTable, error) {
	if tables, read := sight.reached[dataSourceID]; read {
		return tables, nil
	}
	tables := []formulaTable{}
	err := sight.values.app.DB().NewQuery(`
		WITH RECURSIVE [[reached]] ([[id]]) AS (
			SELECT {:source}
			UNION
			SELECT [[target]].[[target_source_id]] FROM [[reached]]
			JOIN {{leafen_database_relation_property_targets}} [[target]] ON [[target]].[[source_id]] = [[reached]].[[id]]
			WHERE [[target]].[[target_source_id]] != ''
			UNION
			SELECT [[former]].[[value]] FROM [[reached]]
			JOIN {{leafen_database_properties}} [[property]] ON [[property]].[[data_source_id]] = [[reached]].[[id]]
				AND instr([[property]].[[config]], {:former}) > 0
			JOIN json_each([[property]].[[config]], '$.' || {:former}) [[former]]
		)
		SELECT [[source]].[[id]], ` + databaseReadPageSQL("[[source]].[[id]]", "[[source]].[[page_id]]") + ` AS [[page_id]] FROM [[reached]]
		JOIN {{leafen_data_sources}} [[source]] ON [[source]].[[id]] = [[reached]].[[id]]
		ORDER BY [[source]].[[id]]
	`).Bind(dbx.Params{"source": dataSourceID, "former": databaseRelationFormerTargetsKey}).All(&tables)
	if err == nil {
		sight.reached[dataSourceID] = tables
	}
	return tables, err
}

// closesTables is whether some database a formula of the first of databases
// reaches, or one of the others does, doesn't open to the reader, each asked
// about once (tableClosed). The first is where the formula is read.
func (sight *settingsSight) closesTables(databases []string) (bool, error) {
	asked, closes := []formulaTable{}, false
	for _, databaseID := range databases {
		if databaseID == "" {
			continue
		}
		tables, err := sight.reachedTables(databaseID)
		if err != nil {
			return false, err
		}
		for _, table := range tables {
			if _, known := sight.open[table.ID]; !known && table.ID != databases[0] && !slices.Contains(asked, table) {
				asked = append(asked, table)
			}
			closes = closes || table.ID != databases[0] && sight.tableClosed(table.ID)
		}
	}
	if len(asked) == 0 {
		return closes, nil
	}
	open, err := sight.opens(asked)
	if err != nil {
		return false, err
	}
	for _, table := range asked {
		sight.open[table.ID] = open[table.ID]
		closes = closes || !open[table.ID]
	}
	return closes, nil
}

// tableClosed is whether a database asked about doesn't open to the reader.
func (sight *settingsSight) tableClosed(dataSourceID string) bool {
	open, asked := sight.open[dataSourceID]
	return asked && !open
}

// pairClosed is whether the property a relation of a data source pairs with is
// closed to the reader, by its rule or with the database it is in.
func (sight *settingsSight) pairClosed(relation map[string]any, dataSourceID string) (bool, error) {
	if closed, err := sight.propertyClosed(mapString(relation, "relatedPropertyId"), unnamed); err != nil || closed {
		return closed, err
	}
	target := mapString(relation, "relationDatabaseId")
	if target == "" || target == dataSourceID {
		return false, nil
	}
	_, err := sight.closesTables([]string{dataSourceID, target})
	return err == nil && sight.tableClosed(target), err
}

// formulaClosedRead is a prop() call that reads what is closed to the reader.
type formulaClosedRead struct {
	databaseFormulaPropCall
	PropertyID string
}

// callClosed is what a formula's prop() call names, by what shows the reader
// nothing, by its rule or by the database it is in.
func (sight *settingsSight) callClosed(call databaseFormulaPropCall, databases []string) (formulaCallFound, error) {
	if call.Related {
		if _, err := sight.closesTables(databases); err != nil {
			return formulaCallFound{}, err
		}
	}
	return sight.closedCall(call, databases, func(property databasePropertyAccessComputedSource) (bool, error) {
		if property.DataSourceID != databases[0] && sight.tableClosed(property.DataSourceID) {
			return true, nil
		}
		return sight.propertyClosed(property.ID, unnamed)
	})
}

// callMayBeClosed is whether some property a prop() call may name shows the
// reader nothing, whatever the call names.
func (sight *settingsSight) callMayBeClosed(call databaseFormulaPropCall, databases []string) (bool, error) {
	if call.Related {
		if closes, err := sight.closesTables(databases); err != nil || closes {
			return closes, err
		}
	}
	found := false
	return found, sight.eachCallMayName(call, databases, func(property databasePropertyAccessComputedSource) (bool, error) {
		closed, err := sight.propertyClosed(property.ID, unnamed)
		found = closed
		return !closed, err
	})
}

// closedReads are the calls of a formula of the first of databases that read a
// property that shows the reader nothing, by its rule or by the database it is
// in, and with no PropertyID those that name nothing where some property is
// closed to them: told apart, they would tell what a closed one is called. The
// others are those the step that holds it names (settingDatabases).
func (sight *settingsSight) closedReads(expression string, databases ...string) ([]formulaClosedRead, error) {
	ruled, err := sight.hasRules()
	if err != nil {
		return nil, err
	}
	reads := []formulaClosedRead{}
	for _, call := range databaseFormulaEveryPropCall([]rune(expression)) {
		closes := false
		if call.Related {
			if closes, err = sight.closesTables(databases); err != nil {
				return nil, err
			}
		}
		if !ruled && !closes {
			continue
		}
		found, err := sight.callClosed(call, databases)
		if err != nil {
			return nil, err
		}
		if found.nothing {
			if found.nothing, err = sight.callMayBeClosed(call, databases); err != nil {
				return nil, err
			}
		}
		if found.closed != "" || found.nothing {
			reads = append(reads, formulaClosedRead{databaseFormulaPropCall: call, PropertyID: found.closed})
		}
	}
	return reads, nil
}

// toldReads are the calls of a kept formula that name a property closed to the
// reader, but for the names someone who sees none by them typed
// (formula_typed_names.go).
func (sight *settingsSight) toldReads(formula keptFormula, dataSourceID string) ([]formulaClosedRead, error) {
	reads, err := sight.closedReads(formula.text, dataSourceID)
	if err != nil {
		return nil, err
	}
	told := reads[:0]
	for _, read := range reads {
		if read.PropertyID == "" {
			continue
		}
		if unseen, err := sight.typedUnseen(read.databaseFormulaPropCall, []string{dataSourceID}, formula.typed); err != nil {
			return nil, err
		} else if !unseen {
			told = append(told, read)
		}
	}
	return told, nil
}

// formulaShown is a formula of a data source as its reader reads it, each
// closed property it reads named by its ID, and those IDs.
func (sight *settingsSight) formulaShown(formula keptFormula, dataSourceID string) (string, []string, error) {
	expression := formula.text
	reads, err := sight.toldReads(formula, dataSourceID)
	if err != nil || len(reads) == 0 {
		return expression, nil, err
	}
	closed, at := []string{}, map[int]string{}
	for _, read := range reads {
		at[read.Start] = read.PropertyID
		if !slices.Contains(closed, read.PropertyID) {
			closed = append(closed, read.PropertyID)
		}
	}
	return formulaReadsRenamed(expression, func(call databaseFormulaPropCall) string { return firstNonempty(at[call.Start], call.Name) }), closed, nil
}

// formulaKept is a formula as someone who read the kept one writes it, the
// closed properties they read there by their IDs named as the kept one names
// them. One it doesn't name, put back by an undo or in a copy of a property, is
// named as it is called, for who opens it to read. By a name typed into it
// beside that told of no property (typed), one is left named by its ID.
func (sight *settingsSight) formulaKept(written string, typed typedNames, kept keptFormula, dataSourceID string) (string, error) {
	names, err := sight.closedNames(kept, dataSourceID)
	if err != nil {
		return written, err
	}
	reads, err := sight.closedReads(written, dataSourceID)
	if err != nil {
		return written, err
	}
	for _, read := range reads {
		if read.PropertyID != "" && read.Name == read.PropertyID && names[read.PropertyID] == "" {
			if names[read.PropertyID], err = sight.calledAlone(read.PropertyID, dataSourceID); err != nil {
				return written, err
			}
		}
	}
	for id, name := range names {
		if _, beside := typed[name]; beside {
			delete(names, id)
		}
	}
	if len(names) == 0 {
		return written, nil
	}
	return formulaReadsRenamed(written, func(call databaseFormulaPropCall) string { return firstNonempty(names[call.Name], call.Name) }), nil
}

// calledAlone is a property's name where no other a formula of a data source
// may name is or was called so, "" otherwise: by a name one open to the reader
// has too they would read what the closed one is called.
func (sight *settingsSight) calledAlone(propertyID, dataSourceID string) (string, error) {
	properties, err := sight.formulaProperties(dataSourceID)
	if err != nil {
		return "", err
	}
	at := slices.IndexFunc(properties, func(property databasePropertyAccessComputedSource) bool { return property.ID == propertyID })
	if at < 0 {
		return "", nil
	}
	name := properties[at].Name
	for _, other := range properties {
		if other.ID != propertyID && (other.Name == name || other.ID == name || other.formerlyNamed(name)) {
			return "", nil
		}
	}
	return name, nil
}

// closedNames is what a kept formula calls each closed property it reads, by
// the ID its reader reads it by.
func (sight *settingsSight) closedNames(kept keptFormula, dataSourceID string) (map[string]string, error) {
	reads, err := sight.toldReads(kept, dataSourceID)
	names := make(map[string]string, len(reads))
	for _, read := range reads {
		if names[read.PropertyID] == "" && read.Name != read.PropertyID {
			names[read.PropertyID] = read.Name
		}
	}
	return names, err
}

// stepReadsClosed is whether a formula in a step of a data source ("" for a
// button on a page) reads what is closed to the reader, or names nothing where
// something is (closedReads).
func (sight *settingsSight) stepReadsClosed(step map[string]any, dataSourceID string) (bool, error) {
	formulas := stepFormulas(step, nil)
	if len(formulas) == 0 {
		return false, nil
	}
	databases := settingDatabases(step, []string{dataSourceID})
	for _, formula := range formulas {
		if reads, err := sight.closedReads(formula, databases...); err != nil || len(reads) > 0 {
			return err == nil, err
		}
	}
	return false, nil
}

// stepFormulas are the formulas a step holds, wherever in it they are.
func stepFormulas(setting any, formulas []string) []string {
	switch typed := setting.(type) {
	case []any:
		for _, item := range typed {
			formulas = stepFormulas(item, formulas)
		}
	case map[string]any:
		formulas = append(formulas, settingFormulas(typed)...)
		for _, item := range typed {
			formulas = stepFormulas(item, formulas)
		}
	}
	return formulas
}

// formulaReadsRenamed is an expression with each property its prop() calls
// read named as name tells.
func formulaReadsRenamed(expression string, name func(databaseFormulaPropCall) string) string {
	characters := []rune(expression)
	var renamed strings.Builder
	at := 0
	for _, call := range databaseFormulaEveryPropCall(characters) {
		called := name(call)
		if called == call.Name {
			continue
		}
		renamed.WriteString(string(characters[at:call.ArgumentStart]))
		renamed.WriteString(databaseFormulaQuoted(called))
		at = call.ArgumentEnd
	}
	if at == 0 {
		return expression
	}
	renamed.WriteString(string(characters[at:]))
	return renamed.String()
}
