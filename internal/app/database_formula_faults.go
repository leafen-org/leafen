package app

import (
	"sort"
	"strings"
	"sync"
)

// A formula its editor names a problem in, in red, has no value on any row,
// whatever its functions would make of what they are given: round() and
// length() with nothing in them, abs("a") and "a" * 2, a name nothing
// defines. Worked out all the same it said 0 on every row, which its sums,
// sorts and conditions then read as an answer. The problems are the check's
// (notion_formula_type_check.go) with what the editor reads its own way
// (saved); the web's evaluator asks its editor the same (formulaFaults.ts).
//
// One thing is left to each row: arithmetic on a text property of the
// formula's own source, as once a number property it reads is turned to
// text. prop("Amount") * 2 then has no value where the text holds anything
// and is 0 where it is empty (databaseFormulaArithmeticNumber).

// databaseFormulaFaults is which formulas of a query's sources have a
// problem, each looked at once for all its rows.
type databaseFormulaFaults struct {
	mutex   sync.Mutex
	sources map[string]*notionFormulaPropertyKinds
	found   map[string]bool
}

func newDatabaseFormulaFaults() *databaseFormulaFaults {
	return &databaseFormulaFaults{sources: map[string]*notionFormulaPropertyKinds{}, found: map[string]bool{}}
}

// formulaFaulty is whether a formula of a data source has a problem its
// editor names. One that can't be read has too, which its evaluation says.
func (context databaseQueryContext) formulaFaulty(dataSourceID, expression string) bool {
	faults := context.FormulaFaults
	if faults == nil {
		faults = newDatabaseFormulaFaults()
	}
	faults.mutex.Lock()
	defer faults.mutex.Unlock()
	key := dataSourceID + "\x00" + expression
	faulty, known := faults.found[key]
	if known {
		return faulty
	}
	if root, err := parseDatabaseFormula(expression); err == nil {
		checker, _ := context.formulaKinds(faults, dataSourceID).check(root)
		// A string left open is read to its end by the evaluation alone.
		strict, _, _ := notionFormulaReadAs(expression, false)
		faulty = len(checker.problems) > 0 || strict == nil
	}
	faults.found[key] = faulty
	return faulty
}

// givesPages is whether the value of a formula or rollup of a data source may
// be or hold pages, as its type tells: a number, a text or a date holds none,
// and one whose type isn't known may.
func (context databaseQueryContext) givesPages(property storedDatabaseQueryProperty) bool {
	faults := context.FormulaFaults
	if faults == nil {
		faults = newDatabaseFormulaFaults()
	}
	faults.mutex.Lock()
	defer faults.mutex.Unlock()
	kinds := context.formulaKinds(faults, property.DataSourceID)
	index, found := kinds.byID[property.ID]
	if !found {
		return true
	}
	kind := kinds.of(index)
	for strings.HasPrefix(kind, notionFormulaListPrefix) {
		kind = notionFormulaItem(kind)
	}
	_, page := notionFormulaPageSource(kind)
	return page || kind == "" || kind == "array"
}

// formulaKinds are the types of a source's properties as its formulas'
// editor reads them, and through them those of the sources its relations
// lead to.
func (context databaseQueryContext) formulaKinds(faults *databaseFormulaFaults, dataSourceID string) *notionFormulaPropertyKinds {
	kinds, known := faults.sources[dataSourceID]
	if !known {
		kinds = newNotionFormulaPropertyKinds(context.formulaScope(dataSourceID))
		kinds.own, kinds.saved, kinds.sources = dataSourceID, true, faults.sources
		kinds.reads = func(source string) *notionFormulaPropertyKinds {
			if context.formulaSourceClosed(source) {
				return nil
			}
			return context.formulaKinds(faults, source)
		}
		faults.sources[dataSourceID] = kinds
	}
	return kinds
}

// formulaScope is a source's properties in their order.
func (context databaseQueryContext) formulaScope(dataSourceID string) []notionFormulaCheckProperty {
	properties := []storedDatabaseQueryProperty{}
	for _, property := range context.PropertiesByID {
		if property.DataSourceID == dataSourceID && property.Name != "" {
			properties = append(properties, property)
		}
	}
	sort.Slice(properties, func(left, right int) bool {
		if properties[left].Position != properties[right].Position {
			return properties[left].Position < properties[right].Position
		}
		return properties[left].ID < properties[right].ID
	})
	scope := make([]notionFormulaCheckProperty, 0, len(properties))
	for _, property := range properties {
		scope = append(scope, notionFormulaCheckProperty{ID: property.ID, Name: property.Name, Type: property.Type, Config: property.Config})
	}
	return scope
}

// formulaSourceClosed is whether a source's properties are none a formula's
// reader knows: one gone, in the trash, or on a page they can't open. A
// formula reads a relation to one as empty, and is no problem for it.
func (context databaseQueryContext) formulaSourceClosed(dataSourceID string) bool {
	known := false
	for _, property := range context.PropertiesByID {
		if property.DataSourceID == dataSourceID && property.Name != "" {
			known = true
		}
		if context.UnreadRelations[property.ID] && notionFormulaRelationTarget(property.Config) == dataSourceID {
			return true
		}
	}
	return !known
}

// leftToRow is whether a saved formula's arithmetic on a value is each row's
// to work out: on a number, and on what a text property holds.
func (checker *notionFormulaChecker) leftToRow(value *databaseFormulaNode, kind string) bool {
	return checker.saved && (kind == "number" || kind == "text" && value.kind == databaseFormulaNodeCall && value.text == "prop")
}
