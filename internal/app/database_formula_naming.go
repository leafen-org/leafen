package app

import (
	"slices"
	"strings"
	"unicode"
)

// A formula reads its own row's properties as prop("Name") and a related
// page's as page.prop("Name"): what it reads, and the rows its reading goes
// over, is followed here by those names, as the evaluator will read them.

// databaseFormulaName is a name a formula's prop() call reads: a property of
// the formula's own row or, onPage, of a page it holds
// (current.prop("Name")).
type databaseFormulaName struct {
	text   string
	onPage bool
}

// databaseFormulaNames are the names an expression's prop() calls read, in
// its text's order. Nothing in a comment is read, a quote in one
// ("/* don't */") opening no text.
func databaseFormulaNames(expression string) []databaseFormulaName {
	runes := []rune(expression)
	names := []databaseFormulaName{}
	past := func(cursor int) int {
		for cursor < len(runes) && unicode.IsSpace(runes[cursor]) {
			cursor++
		}
		return cursor
	}
	// dotted is whether what stands before index, a comment aside, is a dot.
	dotted := false
	for index := 0; index < len(runes); {
		if end := databaseFormulaCommentEnd(runes, index); end >= 0 {
			index = end
			continue
		}
		if unicode.IsSpace(runes[index]) {
			index++
			continue
		}
		onPage := dotted
		dotted = runes[index] == '.'
		if runes[index] == '\'' || runes[index] == '"' {
			// One never closed is passed alone, so the reading always goes on.
			_, end := databaseFormulaQuotedValue(runes, index)
			index = max(end, index+1)
			continue
		}
		if !databaseFormulaWordAt(runes, index, "prop") {
			index++
			continue
		}
		cursor := past(index + len([]rune("prop")))
		if cursor >= len(runes) || runes[cursor] != '(' {
			index++
			continue
		}
		cursor = past(cursor + 1)
		text, next := databaseFormulaQuotedValue(runes, cursor)
		if next <= cursor {
			index++
			continue
		}
		names = append(names, databaseFormulaName{text: text, onPage: onPage})
		index = next
	}
	return names
}

// databaseFormulaPropertyReferences are the names an expression's prop()
// calls read, those of related pages (current.prop("Name")) too.
func databaseFormulaPropertyReferences(expression string) []string {
	references := []string{}
	for _, name := range databaseFormulaNames(expression) {
		references = append(references, name.text)
	}
	return references
}

// databaseComputedNames are the names a formula reads, or those a rollup
// does, as a formula of it would: its relation, and the related property it
// shows. A count, and settings that can't be read, name none.
func databaseComputedNames(property storedDatabaseQueryProperty) []databaseFormulaName {
	config, err := decodeDatabaseComputedConfig(property.Config)
	if err != nil {
		return nil
	}
	if property.Type == graphValueTypeFormula {
		return databaseFormulaNames(cmpOr(config.Formula, config.Expression))
	}
	relationID, targetID, function := config.rollupFields()
	if !databaseRollupShowsValues(function) {
		return nil
	}
	return []databaseFormulaName{{text: relationID}, {text: targetID, onPage: true}}
}

// databaseFormulaNaming is the names a formula reads, in its text's order,
// those of a formula or rollup it names put in where it names it
// (databaseFormulaNamings.within).
type databaseFormulaNaming struct {
	key    string
	names  []databaseFormulaName
	within []string
}

// databaseFormulaNamings are the formulas' names a walk goes by, and what they
// read on a source's rows, each worked out once.
type databaseFormulaNamings struct {
	context    databaseQueryContext
	byProperty map[string][]databaseFormulaName
	byKey      map[string]*databaseFormulaNaming
	read       map[databaseFormulaNamingRead][]databaseRowDependencyStep
	pages      map[string]bool
	// followed counts the namings made of the pages another one gives.
	followed int
}

// databaseFormulaNamingRead is a formula's names from after on, read on its
// own row of a source or, onPage, on a page of it held.
type databaseFormulaNamingRead struct {
	sourceID string
	naming   *databaseFormulaNaming
	after    int
	onPage   bool
}

func newDatabaseFormulaNamings(context databaseQueryContext) *databaseFormulaNamings {
	return &databaseFormulaNamings{
		context: context, byProperty: map[string][]databaseFormulaName{}, byKey: map[string]*databaseFormulaNaming{},
		read: map[databaseFormulaNamingRead][]databaseRowDependencyStep{}, pages: map[string]bool{},
	}
}

func (namings *databaseFormulaNamings) naming(names []databaseFormulaName, within []string) *databaseFormulaNaming {
	var key strings.Builder
	for _, name := range names {
		key.WriteString(name.text)
		key.WriteString(map[bool]string{false: "\x00", true: "\x00.\x00"}[name.onPage])
	}
	for _, id := range within {
		key.WriteString("\x01" + id)
	}
	naming := namings.byKey[key.String()]
	if naming == nil {
		naming = &databaseFormulaNaming{key: key.String(), names: names, within: within}
		namings.byKey[naming.key] = naming
		if len(within) > 0 {
			namings.followed++
		}
	}
	return naming
}

// of is the naming of a property that is a formula.
func (namings *databaseFormulaNamings) of(property storedDatabaseQueryProperty) *databaseFormulaNaming {
	return namings.naming(namings.namesOf(property), nil)
}

// givesPages is databaseQueryContext.givesPages, asked once a property.
func (namings *databaseFormulaNamings) givesPages(property storedDatabaseQueryProperty) bool {
	gives, asked := namings.pages[property.ID]
	if !asked {
		gives = namings.context.givesPages(property)
		namings.pages[property.ID] = gives
	}
	return gives
}

func (namings *databaseFormulaNamings) namesOf(property storedDatabaseQueryProperty) []databaseFormulaName {
	names, read := namings.byProperty[property.ID]
	if !read {
		names = databaseComputedNames(property)
		namings.byProperty[property.ID] = names
	}
	return names
}

// databaseFormulaWithinLimit is how many formulas and rollups deep the pages
// another one gives are followed, and databaseFormulaNamingLimit how many
// namings one walk makes of them. Formulas giving pages that each name all
// those before them have twice as many ways through them with each one more;
// past the limit the ways left are read as they were before any was followed,
// by their own names alone.
const (
	databaseFormulaWithinLimit = 8
	databaseFormulaNamingLimit = 500
)

// steps are what a formula reads on a row, by its names: the computed values
// it names there, and the relations, each gone on over with the names past
// it. What a formula reads over a relation it names after the relation —
// prop("A").map(current.prop("B")), let(x, prop("A").first(), x.prop("B")) —
// so one read over three relations goes three rows far, and one over a
// relation of a database to itself no further than it names it. The pages a
// formula or rollup named there gives are gone on over the same way. They are
// the same on every row, which each is given with (databaseRowSteps).
func (namings *databaseFormulaNamings) steps(read databaseFormulaNamingRead) []databaseRowDependencyStep {
	if steps, known := namings.read[read]; known {
		return steps
	}
	steps := []databaseRowDependencyStep{}
	for index, name := range read.naming.names[read.after:] {
		if name.onPage != read.onPage {
			continue
		}
		named, found := namings.context.propertyNamed(read.sourceID, name.text)
		if !found || named.DataSourceID != read.sourceID {
			continue
		}
		switch named.Type {
		case graphValueTypeRelation:
			steps = append(steps, databaseRowDependencyStep{propertyID: named.ID, naming: read.naming, after: read.after + index + 1})
		case graphValueTypeFormula, graphValueTypeRollup:
			steps = append(steps, databaseRowDependencyStep{propertyID: named.ID})
			if within := namings.past(read.naming, read.after+index, named); within != nil {
				steps = append(steps, namings.steps(databaseFormulaNamingRead{sourceID: read.sourceID, naming: within})...)
			}
		}
	}
	namings.read[read] = steps
	return steps
}

// own are the steps of a formula on its own row of a source.
func (namings *databaseFormulaNamings) own(sourceID string, naming *databaseFormulaNaming) []databaseRowDependencyStep {
	return namings.steps(databaseFormulaNamingRead{sourceID: sourceID, naming: naming})
}

// over are the steps of a formula on the pages of the relation step goes on
// over.
func (namings *databaseFormulaNamings) over(step databaseRowDependencyStep) []databaseRowDependencyStep {
	return namings.steps(databaseFormulaNamingRead{
		sourceID: databaseRelationTargetSource(namings.context.PropertiesByID[step.propertyID]),
		naming:   step.naming, after: step.after, onPage: true,
	})
}

// databaseRowSteps are steps on each of the rows.
func databaseRowSteps(steps []databaseRowDependencyStep, rowIDs ...string) []databaseRowDependencyStep {
	if len(steps) == 0 {
		return nil
	}
	result := make([]databaseRowDependencyStep, 0, len(steps)*len(rowIDs))
	for _, rowID := range rowIDs {
		for _, step := range steps {
			step.rowID = rowID
			result = append(result, step)
		}
	}
	return result
}

// past is naming going on, past its name at index, over the pages the
// formula or rollup named there gives, nil where it gives none — a sum's
// number leads nowhere — or nothing is read on a page after it. Followed
// through whatever they named, thirty formulas each adding up those before it
// took a table's query from 0.06 seconds to all the server's memory.
func (namings *databaseFormulaNamings) past(
	naming *databaseFormulaNaming, index int, named storedDatabaseQueryProperty,
) *databaseFormulaNaming {
	onPages := []databaseFormulaName{}
	for _, name := range naming.names[index+1:] {
		if name.onPage {
			onPages = append(onPages, name)
		}
	}
	names := namings.namesOf(named)
	if len(onPages) == 0 || len(names) == 0 || !namings.givesPages(named) ||
		len(naming.within) >= databaseFormulaWithinLimit || namings.followed >= databaseFormulaNamingLimit ||
		slices.Contains(naming.within, named.ID) {
		return nil
	}
	return namings.naming(slices.Concat(names, onPages), append(slices.Clone(naming.within), named.ID))
}

// goesPast is whether a formula going on over a relation as step does reads
// rows past the relation's pages: those of a relation of theirs, or a
// computed value that reads rows of their own.
func (namings *databaseFormulaNamings) goesPast(step databaseRowDependencyStep) bool {
	return slices.ContainsFunc(namings.over(step), func(next databaseRowDependencyStep) bool {
		return next.naming != nil || namings.context.computedReadsRows(namings.context.PropertiesByID[next.propertyID])
	})
}
