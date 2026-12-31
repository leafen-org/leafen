package app

import (
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database's settings name its properties: a button's and an automation's
// steps, what an automation waits on, a view's rules, a formula. settingsSight
// tells which of what they name is closed to someone under the properties'
// access rules (databaseValueSight.property), and in a formula and a
// relation's pair by the databases they are in too (settings_closed_tables.go):
// for the settings as they read them (settings_as_shown.go), as they write them
// (settings_as_written.go), and for an automation as they save it
// (database_automation_closed_values.go).
type settingsSight struct {
	// pageID is the page whose settings are written (settings_as_written.go),
	// and imported the import of a Leafen file they are written by, nil for none.
	pageID   string
	imported *importedSettings
	values   *databaseValueSight
	// ruled is whether any property of the server has a rule, once asked: with
	// none, only what a formula reads of another database may be closed.
	ruled *bool
	// opens tells which databases open to the reader; open holds what it told,
	// and reached the databases a formula of each data source reaches.
	opens   tablesOpening
	open    map[string]bool
	reached map[string][]formulaTable
	// properties are the properties a formula of each data source may name: its
	// own and those of the databases its relations lead to.
	properties map[string][]databasePropertyAccessComputedSource
	// writers are the sights of those who typed names into formulas
	// (formula_typed_names.go).
	writers map[string]*settingsSight
	// rows are the rows of each data source that don't open to the reader
	// (settings_row_order.go).
	rows map[string]rowsHidden
	// changes are the places whose steps the reader was found to change, or not
	// to (settings_sending_steps.go).
	changes map[stepsPlace]bool
	// options are the options of the properties asked about that the reader
	// sees (settings_options_shown.go).
	options map[string]optionsSeen
	// scope is the scope of the key it reads for where no call says it — an
	// export made later for one —, the whole for its person alone; whole reads
	// every step as it is kept, for what goes to another server of theirs.
	scope userKeyScope
	whole bool
}

func newSettingsSight(app core.App, readerID string) *settingsSight {
	return &settingsSight{
		values: newDatabaseValueSight(app, readerID), opens: tablesOpenTo(app, readerID),
		open: map[string]bool{}, reached: map[string][]formulaTable{}, properties: map[string][]databasePropertyAccessComputedSource{},
		writers: map[string]*settingsSight{}, rows: map[string]rowsHidden{}, changes: map[stepsPlace]bool{}, scope: userKeyScopeAdmin,
	}
}

// settingsSightFor is the sight of someone some property of the server may be
// closed to, for settings with no formula among them, a view's; nil where no
// property has a rule, and they are as they are kept.
func settingsSightFor(app core.App, readerID string) (*settingsSight, error) {
	sight := newSettingsSight(app, readerID)
	if ruled, err := sight.hasRules(); err != nil || !ruled {
		return nil, err
	}
	return sight, nil
}

// hasRules is whether any property of the server has an access rule.
func (sight *settingsSight) hasRules() (bool, error) {
	if sight.ruled == nil {
		ruled, err := anyPropertyAccessRule(sight.values.app)
		if err != nil {
			return false, err
		}
		sight.ruled = &ruled
	}
	return *sight.ruled, nil
}

// unnamed is a property that shows someone nothing, its name neither.
func unnamed(shown databasePropertySight) bool { return !shown.Named }

// unseen is a property whose values someone doesn't see, in some row or in all.
func unseen(shown databasePropertySight) bool { return !shown.Values }

// propertyClosed is whether a property is closed as closed reads it.
func (sight *settingsSight) propertyClosed(propertyID string, closed func(databasePropertySight) bool) (bool, error) {
	if propertyID == "" {
		return false, nil
	}
	if ruled, err := sight.hasRules(); err != nil || !ruled {
		return false, err
	}
	shown, err := sight.values.property(propertyID)
	return err == nil && closed(shown), err
}

// propertyNamed is what another property's settings call a property: its name,
// or its ID where it shows them nothing, as a formula's settings call it.
func (sight *settingsSight) propertyNamed(propertyID, name, publicID string) (string, error) {
	if closed, err := sight.propertyClosed(propertyID, unnamed); err != nil || closed {
		return publicID, err
	}
	return name, nil
}

// settingObject is a setting as it is stored, whatever its type.
func settingObject(value any) (any, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var object any
	return object, json.Unmarshal(encoded, &object)
}

// storedSettings are settings as they are kept: a row's config or content, by
// its ID; nil for none yet.
func (sight *settingsSight) storedSettings(query, id string) (map[string]any, error) {
	stored := ""
	if found, err := queryRow(sight.values.app.DB().NewQuery(query).Bind(dbx.Params{"id": id}), &stored); err != nil || !found {
		return nil, err
	}
	settings := map[string]any{}
	if json.Unmarshal([]byte(stored), &settings) != nil {
		return nil, nil
	}
	return settings, nil
}

// closed is whether a setting of a data source ("" for a button on a page)
// names a property that is closed as closed reads it, by its ID or, in a
// formula, by its name.
func (sight *settingsSight) closed(setting any, dataSourceID string, closed func(databasePropertySight) bool) (bool, error) {
	databases := settingDatabases(setting, []string{dataSourceID})
	found := false
	note := func(is bool, err error) error {
		found = found || is
		return err
	}
	var walk func(value any) error
	walk = func(value any) error {
		switch typed := value.(type) {
		case []any:
			for _, item := range typed {
				if err := walk(item); err != nil || found {
					return err
				}
			}
		case map[string]any:
			if err := note(sight.propertyClosed(mapString(typed, "propertyId"), closed)); err != nil {
				return err
			}
			for _, propertyID := range mapStrings(typed, "propertyIds") {
				if err := note(sight.propertyClosed(propertyID, closed)); err != nil {
					return err
				}
			}
			for _, formula := range settingFormulas(typed) {
				if err := note(sight.formulaClosed(formula, databases, closed)); err != nil {
					return err
				}
			}
			for _, item := range typed {
				if err := walk(item); err != nil || found {
					return err
				}
			}
		}
		return nil
	}
	return found, walk(setting)
}

// stepClosed is whether a step of a data source ("" for a button on a page) is
// closed to who reads it: it names a property that shows them nothing, or
// holds the very value it sets where they don't see values.
func (sight *settingsSight) stepClosed(step map[string]any, dataSourceID string) (bool, error) {
	if closed, err := sight.stepReadsClosed(step, dataSourceID); err != nil || closed {
		return closed, err
	}
	if ruled, err := sight.hasRules(); err != nil || !ruled {
		return false, err
	}
	if closed, err := sight.closed(step, dataSourceID, unnamed); err != nil || closed {
		return closed, err
	}
	for _, propertyID := range stepValuesSet(step, nil) {
		if closed, err := sight.propertyClosed(propertyID, unseen); err != nil || closed {
			return closed, err
		}
	}
	return false, nil
}

// stepValuesSet are the properties a step sets to a value it holds itself.
func stepValuesSet(setting any, properties []string) []string {
	switch typed := setting.(type) {
	case []any:
		for _, item := range typed {
			properties = stepValuesSet(item, properties)
		}
	case map[string]any:
		if value, _ := typed["value"].(map[string]any); value["kind"] == "literal" && (value["value"] != nil || value["spans"] != nil) {
			properties = append(properties, mapString(typed, "propertyId"))
		}
		for _, item := range typed {
			properties = stepValuesSet(item, properties)
		}
	}
	return properties
}

// settingDatabases are databases and those a setting's steps name.
func settingDatabases(setting any, databases []string) []string {
	switch typed := setting.(type) {
	case []any:
		for _, item := range typed {
			databases = settingDatabases(item, databases)
		}
	case map[string]any:
		if id := mapString(typed, "databaseId"); id != "" && !slices.Contains(databases, id) {
			databases = append(databases, id)
		}
		for _, item := range typed {
			databases = settingDatabases(item, databases)
		}
	}
	return databases
}

// settingFormulas are the formulas an object of a step holds itself.
func settingFormulas(object map[string]any) []string {
	formulas := []string{}
	for _, formula := range []string{mapString(object, "messageFormula"), mapString(object, "automation")} {
		if formula != "" {
			formulas = append(formulas, formula)
		}
	}
	if expression := mapString(object, "expression"); expression != "" && mapString(object, "kind") == interactiveAutomationRecipientFormula {
		formulas = append(formulas, expression)
	}
	return formulas
}

// formulaClosed is whether a formula of the first of databases reads a closed
// property.
func (sight *settingsSight) formulaClosed(expression string, databases []string, closed func(databasePropertySight) bool) (bool, error) {
	for _, call := range databaseFormulaEveryPropCall([]rune(expression)) {
		if propertyID, err := sight.closedNamed(call, databases, closed); err != nil || propertyID != "" {
			return err == nil, err
		}
	}
	return false, nil
}

// closedNamed is the closed property a formula's prop() call reads, "" where
// what it may read is open.
func (sight *settingsSight) closedNamed(call databaseFormulaPropCall, databases []string, closed func(databasePropertySight) bool) (string, error) {
	found, err := sight.closedCall(call, databases, func(property databasePropertyAccessComputedSource) (bool, error) {
		return sight.propertyClosed(property.ID, closed)
	})
	return found.closed, err
}

// formulaCallFound is what a formula's prop() call names.
type formulaCallFound struct {
	// closed is the closed property it reads, "" where it may read an open one.
	closed string
	// closedSo is whether a closed one is called so, though an open one is too.
	closedSo bool
	// nothing is whether no property is called so.
	nothing bool
}

// closedCall is what a formula's prop() call names, by which properties closed
// closes. A name read of a page the formula holds
// may be a property of any database it could be of: it is closed when none it
// may be is open. One no property has now is read as the name one had
// (database_formula_former_names.go).
func (sight *settingsSight) closedCall(
	call databaseFormulaPropCall, databases []string, closed func(databasePropertyAccessComputedSource) (bool, error),
) (formulaCallFound, error) {
	for _, isNamed := range []func(databasePropertyAccessComputedSource) bool{
		func(property databasePropertyAccessComputedSource) bool {
			return property.Name == call.Name || property.ID == call.Name
		},
		func(property databasePropertyAccessComputedSource) bool { return property.formerlyNamed(call.Name) },
	} {
		found, open := formulaCallFound{}, false
		if err := sight.eachCallMayName(call, databases, func(property databasePropertyAccessComputedSource) (bool, error) {
			if !isNamed(property) {
				return true, nil
			}
			is, err := closed(property)
			if !is {
				open = true
				return err == nil, err
			}
			found.closed, found.closedSo = firstNonempty(found.closed, property.ID), found.closedSo || property.ID != call.Name
			return true, err
		}); err != nil {
			return formulaCallFound{}, err
		}
		if open {
			found.closed = ""
		}
		if open || found.closed != "" {
			return found, nil
		}
	}
	// A page's own fields and its name are read where no property has them.
	_, field := databaseFormulaPageFields[call.Name]
	return formulaCallFound{nothing: !field && !(call.Related && call.Name == interactiveAutomationButtonPageName)}, nil
}

// eachCallMayName goes through the properties a formula's prop() call may name
// until next is done: its own database's, and for one read of a page the
// formula holds those of every database it reaches.
func (sight *settingsSight) eachCallMayName(
	call databaseFormulaPropCall, databases []string, next func(databasePropertyAccessComputedSource) (bool, error),
) error {
	for index, databaseID := range databases {
		if databaseID == "" || !call.Related && index > 0 {
			continue
		}
		properties, err := sight.formulaProperties(databaseID)
		if err != nil {
			return err
		}
		for _, property := range properties {
			if !call.Related && property.DataSourceID != databaseID {
				continue
			}
			if goOn, err := next(property); err != nil || !goOn {
				return err
			}
		}
	}
	return nil
}

// formerlyNamed is whether a property had a name before.
func (property databasePropertyAccessComputedSource) formerlyNamed(name string) bool {
	if !strings.Contains(property.Config, databasePropertyFormerNamesKey) {
		return false
	}
	config := map[string]any{}
	return json.Unmarshal([]byte(property.Config), &config) == nil && slices.Contains(databasePropertyFormerNames(config), name)
}

// formulaProperties are the properties a formula of a database may name, those
// deleted among them, which a formula goes on naming.
func (sight *settingsSight) formulaProperties(databaseID string) ([]databasePropertyAccessComputedSource, error) {
	if properties, read := sight.properties[databaseID]; read {
		return properties, nil
	}
	tables, err := sight.reachedTables(databaseID)
	if err != nil {
		return nil, err
	}
	sources := make([]string, 0, len(tables))
	for _, table := range tables {
		sources = append(sources, table.ID)
	}
	properties, err := loadDatabasePropertyAccessComputedSources(sight.values.app, sources, "TRUE")
	if err == nil {
		sight.properties[databaseID] = properties
	}
	return properties, err
}
