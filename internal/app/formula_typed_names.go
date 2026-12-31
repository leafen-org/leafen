package app

import (
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The screen's editor saves a formula that names no property its writer sees.
// The name may be of nothing, or of a property closed to them, and which it is
// they aren't told: read back by the closed property's ID it told them, as a
// name of nothing is read back as it was typed. So a name typed so is kept as
// typed, with who typed it, and is read as they typed it by everyone its
// property is closed to, whether there is such a property or not. One typed by
// someone who sees the property, once there is one, is closed as any other
// (settings_closed_tables.go).
//
// What the formula gives them is alike too: naming nothing it is taken to read
// everything it could (databasePropertyAccessComputedReads), and its kind is
// not told by the property (notionViewFormulaExpression).

// formulaTypedNamesKey is, in a formula's kept settings, who typed each name
// that told them of no property. No reader is shown it.
const formulaTypedNamesKey = "formulaTypedNames"

// typedNames are those names, each with the ID of who typed it.
type typedNames map[string]string

func formulaTypedNames(config map[string]any) typedNames {
	kept, _ := config[formulaTypedNamesKey].(map[string]any)
	names := make(typedNames, len(kept))
	for name, writer := range kept {
		if id, ok := writer.(string); ok {
			names[name] = id
		}
	}
	return names
}

// storedFormulaTypedNames are formulaTypedNames of settings as they are kept.
func storedFormulaTypedNames(raw string) typedNames {
	config := map[string]any{}
	if !strings.Contains(raw, formulaTypedNamesKey) || json.Unmarshal([]byte(raw), &config) != nil {
		return nil
	}
	return formulaTypedNames(config)
}

// noteTypedFormulaNames keeps, with each formula someone writes on the screen,
// the names in it they were shown no property by: those typed into it now, and
// those kept with it before that it still has. A name the formula had as they
// read it is not theirs. What the change says itself of what the server keeps
// on its own is dropped.
func noteTypedFormulaNames(app core.App, writerID string, operations []graphOperation) ([]graphOperation, error) {
	made := map[string]bool{}
	for _, operation := range operations {
		if operation.Property != nil {
			made[operation.Property.Name] = true
		}
	}
	if len(made) == 0 {
		return operations, nil
	}
	operations = slices.Clone(operations)
	var sight *settingsSight
	for index, operation := range operations {
		if operation.Property == nil {
			continue
		}
		property := *operation.Property
		config, changed := configWithoutOwnKeys(property.Config)
		if property.Base != nil {
			base := *property.Base
			if read, dropped := configWithoutOwnKeys(base.Config); dropped {
				encoded, err := json.Marshal(read)
				if err != nil {
					return nil, err
				}
				base.Config, property.Base = encoded, &base
				operations[index].Property = &property
			}
		}
		if property.Type == graphValueTypeFormula && config != nil {
			if sight == nil {
				sight = newSettingsSight(app, writerID)
			}
			names, kept, err := sight.formulaNamesTyped(property, storedFormulaText(config), writerID, made)
			if err != nil {
				return nil, err
			}
			if len(names) > 0 || kept { // None of them, where some were kept, says so.
				config[formulaTypedNamesKey], changed = names, true
			}
		}
		if !changed {
			continue
		}
		encoded, err := json.Marshal(config)
		if err != nil {
			return nil, err
		}
		property.Config = encoded
		operations[index].Property = &property
	}
	return operations, nil
}

// configWithoutOwnKeys is a property's settings without what only the server
// says in them, and whether they said it; nil where they don't read.
func configWithoutOwnKeys(raw json.RawMessage) (map[string]any, bool) {
	config := map[string]any{}
	if len(raw) == 0 || json.Unmarshal(raw, &config) != nil || config == nil {
		return nil, false
	}
	held := len(config)
	delete(config, formulaTypedNamesKey)
	delete(config, databaseRelationFormerTargetsKey)
	return config, len(config) != held
}

// formulaNamesTyped are the names of a formula as written that told its writer
// of no property, each with who typed it, and whether some are kept with it.
func (sight *settingsSight) formulaNamesTyped(property graphProperty, expression, writerID string, made map[string]bool) (typedNames, bool, error) {
	stored, err := sight.storedSettings(`SELECT [[config]] FROM {{leafen_database_properties}} WHERE [[id]] = {:id}`, property.ID)
	if err != nil {
		return nil, false, err
	}
	before := formulaTypedNames(stored)
	read := map[string]bool{}
	if kept := storedFormulaText(stored); kept != "" {
		shown, _, err := sight.formulaShown(keptFormula{text: kept, typed: before}, property.DataSourceID)
		if err != nil {
			return nil, false, err
		}
		for _, call := range databaseFormulaEveryPropCall([]rune(shown)) {
			read[call.Name] = true
		}
	}
	names := typedNames{}
	for _, call := range databaseFormulaEveryPropCall([]rune(expression)) {
		if by, typed := before[call.Name]; typed {
			unseen, err := sight.sightOf(by).tellsOfNone(call, property.DataSourceID)
			if err != nil {
				return nil, false, err
			}
			if unseen {
				names[call.Name] = by
				continue
			}
		}
		if read[call.Name] || made[call.Name] {
			continue
		}
		unseen, err := sight.tellsOfNone(call, property.DataSourceID)
		if err != nil {
			return nil, false, err
		}
		if unseen {
			names[call.Name] = writerID
		}
	}
	return names, len(before) > 0, nil
}

// tellsOfNone is whether a name in a formula of a data source is of no property
// to the reader: of nothing, or of a closed one.
func (sight *settingsSight) tellsOfNone(call databaseFormulaPropCall, dataSourceID string) (bool, error) {
	found, err := sight.callClosed(call, []string{dataSourceID})
	return found.nothing || found.closedSo, err
}

// settleTypedFormulaNames drops the names kept as typed in a workspace's
// formulas that whoever typed them sees a property by now: one made or called
// so since, opened to them, or on the database a relation made with the formula
// leads to. Each reads from there on as if typed after it, so its kind is told
// again, who doesn't see what it reads doesn't change it, and once the property
// is closed its name is too.
func settleTypedFormulaNames(app core.App, workspaceID string) error {
	formulas := []struct {
		ID           string `db:"id"`
		DataSourceID string `db:"data_source_id"`
		Config       string `db:"config"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[data_source_id]], [[config]] FROM {{leafen_database_properties}}
		WHERE [[workspace_id]] = {:workspaceId} AND [[type]] = {:formula} AND instr([[config]], {:key}) > 0
	`).Bind(dbx.Params{"workspaceId": workspaceID, "formula": graphValueTypeFormula, "key": formulaTypedNamesKey}).All(&formulas); err != nil {
		return err
	}
	sight := newSettingsSight(app, "")
	for _, formula := range formulas {
		config := map[string]any{}
		if json.Unmarshal([]byte(formula.Config), &config) != nil {
			continue
		}
		typed, kept := formulaTypedNames(config), typedNames{}
		for _, call := range databaseFormulaEveryPropCall([]rune(storedFormulaText(config))) {
			by, was := typed[call.Name]
			if !was || kept[call.Name] != "" {
				continue
			}
			unseen, err := sight.sightOf(by).tellsOfNone(call, formula.DataSourceID)
			if err != nil {
				return err
			}
			if unseen {
				kept[call.Name] = by
			}
		}
		if len(kept) == len(typed) {
			continue
		}
		config[formulaTypedNamesKey] = kept
		if len(kept) == 0 {
			delete(config, formulaTypedNamesKey)
		}
		encoded, err := json.Marshal(config)
		if err != nil {
			return err
		}
		if _, err := app.DB().NewQuery(`UPDATE {{leafen_database_properties}} SET [[config]] = {:config} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": formula.ID, "config": string(encoded)}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// graphOperationsSetProperties is whether a change writes a property.
func graphOperationsSetProperties(operations []graphOperation) bool {
	return slices.ContainsFunc(operations, func(operation graphOperation) bool {
		return operation.Kind == graphOperationKindUpsertProperty && operation.Property != nil
	})
}

// typedUnseen is whether a name was typed by someone who sees no property by it
// still, so it is as they typed it to everyone.
func (sight *settingsSight) typedUnseen(call databaseFormulaPropCall, databases []string, typed typedNames) (bool, error) {
	writerID, was := typed[call.Name]
	if !was {
		return false, nil
	}
	if writerID == sight.values.readerID {
		return true, nil
	}
	found, err := sight.sightOf(writerID).callClosed(call, databases)
	return found.nothing || found.closed != "", err
}

// sightOf is the sight of someone who typed names into the formulas read here.
func (sight *settingsSight) sightOf(writerID string) *settingsSight {
	if writerID == sight.values.readerID {
		return sight
	}
	writer := sight.writers[writerID]
	if writer == nil {
		writer = newSettingsSight(sight.values.app, writerID)
		sight.writers[writerID] = writer
	}
	return writer
}

// typedNamesLeft are the names of a formula's kept settings that a renamed
// property's formulas don't follow: typed by someone the property they name is
// closed to, who by the new name would be told of it.
func typedNamesLeft(app core.App, property databaseFormulaReferenceProperty) (map[string]bool, error) {
	typed := formulaTypedNames(property.Config)
	if property.Type != graphValueTypeFormula || len(typed) == 0 {
		return nil, nil
	}
	left := map[string]bool{}
	sight := newSettingsSight(app, "")
	for _, call := range databaseFormulaPropCalls([]rune(storedFormulaText(property.Config))) {
		is, err := sight.typedUnseen(call, []string{property.DataSourceID}, typed)
		if err != nil {
			return nil, err
		}
		if is {
			left[call.Name] = true
		}
	}
	return left, nil
}

// formulaNamesReplacedBut is replace for every name but those left.
func formulaNamesReplacedBut(left map[string]bool, replace func(string) (string, bool)) func(string) (string, bool) {
	return func(reference string) (string, bool) {
		if left[reference] {
			return "", false
		}
		return replace(reference)
	}
}
