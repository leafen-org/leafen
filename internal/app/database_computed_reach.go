package app

import (
	"slices"
	"sort"
)

// A data source's formulas and rollups read past its own relations: a
// rollup of a related formula that reads a rollup there reads that rollup's
// relation's rows too, and a related formula naming its relation's pages
// reads theirs, however far, wherever those databases are.
// databaseComputedReach follows the
// computed values a source's own read, source by source, as each source's
// properties are loaded, and names the sources they reach.

type databaseComputedReach struct {
	// byID and byName are each loaded source's properties.
	byID   map[string]map[string]storedDatabaseQueryProperty
	byName map[string]map[string]storedDatabaseQueryProperty
	// reads are the properties the walk follows, and formulas those read on
	// a source besides its properties.
	reads    []databaseComputedReachRead
	formulas []databaseComputedReachRead
	// ahead are the reached sources not loaded yet, each true when its
	// properties are read, not its rows alone.
	ahead map[string]bool
	// names are what the formulas and rollups name, by property.
	names map[string][]databaseFormulaName
	// pages are the sources whose pages each property read gives, by source
	// and property, as a walk works them out.
	pages map[string][]string
	// starts are the sources the walk began from; a relation of theirs
	// is their own, any other's is past one.
	starts map[string]bool
	// Reached are the sources the computed values read rows of, each true
	// when only past a relation of a starting source.
	Reached map[string]bool
	// Targets are the relations followed, each with the source it points
	// to.
	Targets map[string]string
}

// databaseComputedReachRead is a property, by its name or ID, or a formula
// read on a source.
type databaseComputedReachRead struct{ sourceID, text string }

func newDatabaseComputedReach() *databaseComputedReach {
	return &databaseComputedReach{
		byID: map[string]map[string]storedDatabaseQueryProperty{}, byName: map[string]map[string]storedDatabaseQueryProperty{},
		ahead: map[string]bool{}, names: map[string][]databaseFormulaName{}, starts: map[string]bool{},
		Reached: map[string]bool{}, Targets: map[string]string{},
	}
}

// start begins the walk from a source: every relation of its own is
// reached, as its formulas may read any related page, and each of its
// computed values is read.
func (reach *databaseComputedReach) start(sourceID string, properties []storedDatabaseQueryProperty) {
	reach.starts[sourceID] = true
	for _, property := range properties {
		if property.DataSourceID != sourceID {
			continue
		}
		switch property.Type {
		case graphValueTypeRelation, graphValueTypeFormula, graphValueTypeRollup:
			reach.reads = append(reach.reads, databaseComputedReachRead{sourceID, property.ID})
		}
	}
	reach.load(sourceID, properties)
}

// read follows a property read on a source to what it reads in turn.
func (reach *databaseComputedReach) read(sourceID, reference string) {
	reach.reads = append(reach.reads, databaseComputedReachRead{sourceID, reference})
	reach.walk()
}

// readFormula follows a formula read on a source besides its properties.
func (reach *databaseComputedReach) readFormula(sourceID, expression string) {
	reach.formulas = append(reach.formulas, databaseComputedReachRead{sourceID, expression})
	reach.walk()
}

// loaded is whether a source's properties are known to the walk.
func (reach *databaseComputedReach) loaded(sourceID string) bool {
	_, ok := reach.byID[sourceID]
	return ok
}

// asked is whether properties of a source not loaded yet are read, not its
// rows alone.
func (reach *databaseComputedReach) asked(sourceID string) bool {
	return reach.ahead[sourceID]
}

// waiting are the reached sources whose properties the walk still reads,
// sorted.
func (reach *databaseComputedReach) waiting() []string {
	sources := []string{}
	for sourceID := range reach.ahead {
		sources = append(sources, sourceID)
	}
	sort.Strings(sources)
	return sources
}

// load gives the walk a source's properties, nil for one it can't read,
// and goes on with what was read there.
func (reach *databaseComputedReach) load(sourceID string, properties []storedDatabaseQueryProperty) {
	if reach.loaded(sourceID) {
		return
	}
	byID, byName := map[string]storedDatabaseQueryProperty{}, map[string]storedDatabaseQueryProperty{}
	for _, property := range properties {
		if property.DataSourceID != sourceID {
			continue
		}
		byID[property.ID] = property
		if _, taken := byName[property.Name]; !taken {
			byName[property.Name] = property
		}
	}
	reach.byID[sourceID], reach.byName[sourceID] = byID, byName
	delete(reach.ahead, sourceID)
	reach.walk()
}

// walk follows all that is read as far as the sources loaded go.
func (reach *databaseComputedReach) walk() {
	reach.pages = map[string][]string{}
	for _, read := range reach.reads {
		if property, found := reach.lookup(read.sourceID, read.text); found {
			reach.pagesOf(property)
		}
	}
	for _, formula := range reach.formulas {
		reach.pagesNamed(formula.sourceID, databaseFormulaNames(formula.text))
	}
}

// lookup is a source's property by name, or by ID as a formula may name it;
// none of a source not loaded yet, whose properties are then waited for.
func (reach *databaseComputedReach) lookup(sourceID, reference string) (storedDatabaseQueryProperty, bool) {
	if !reach.loaded(sourceID) {
		reach.ahead[sourceID] = true
		return storedDatabaseQueryProperty{}, false
	}
	if property, found := reach.byName[sourceID][reference]; found {
		return property, true
	}
	property, found := reach.byID[sourceID][reference]
	return property, found
}

// pagesOf follows a property to what it reads and is the sources whose pages
// its value may give: a relation's own, those of the related property a
// rollup shows, and those a formula's names lead over.
func (reach *databaseComputedReach) pagesOf(property storedDatabaseQueryProperty) []string {
	key := property.DataSourceID + "\x00" + property.ID
	if pages, known := reach.pages[key]; known {
		return pages
	}
	reach.pages[key] = nil
	switch property.Type {
	case graphValueTypeRelation:
		reach.follow(property)
		reach.pages[key] = []string{databaseRelationTargetSource(property)}
	case graphValueTypeRollup:
		config, err := decodeDatabaseComputedConfig(property.Config)
		if err != nil {
			return nil
		}
		relationID, targetID, function := config.rollupFields()
		relation, found := reach.byID[property.DataSourceID][relationID]
		if !found || relation.Type != graphValueTypeRelation {
			return nil
		}
		target := reach.follow(relation)
		if function == "count" || target == "" || targetID == "" {
			return nil
		}
		if shown, found := reach.lookup(target, targetID); found {
			if pages := reach.pagesOf(shown); databaseRollupShowsValues(function) {
				reach.pages[key] = pages
			}
		}
	case graphValueTypeFormula:
		names, read := reach.names[key]
		if !read {
			names = databaseComputedNames(property)
			reach.names[key] = names
		}
		reach.pages[key] = reach.pagesNamed(property.DataSourceID, names)
	}
	return reach.pages[key]
}

// pagesNamed follows the properties a formula names on its own source and,
// over the pages those give, the ones it names on a page it holds, as
// current.prop() in a map over them reads them, however many relations over:
// prop("A").first().prop("B").first().prop("C") reads C's pages' values too.
// It is the sources gone over.
func (reach *databaseComputedReach) pagesNamed(sourceID string, names []databaseFormulaName) []string {
	pages := []string{}
	readOn := func(sourceID string, onPage bool) {
		for _, name := range names {
			if name.onPage != onPage {
				continue
			}
			if named, found := reach.lookup(sourceID, name.text); found {
				for _, page := range reach.pagesOf(named) {
					if !slices.Contains(pages, page) {
						pages = append(pages, page)
					}
				}
			}
		}
	}
	readOn(sourceID, false)
	for index := 0; index < len(pages); index++ {
		readOn(pages[index], true)
	}
	return pages
}

// follow reaches the source a relation points to and names it.
func (reach *databaseComputedReach) follow(relation storedDatabaseQueryProperty) string {
	target := graphRelationTarget(relation.Type, []byte(relation.Config))
	if target == "" {
		return ""
	}
	reach.Targets[relation.ID] = target
	past := !reach.starts[relation.DataSourceID]
	if earlier, known := reach.Reached[target]; !known || earlier && !past {
		reach.Reached[target] = past
	}
	if _, waiting := reach.ahead[target]; !waiting && !reach.loaded(target) {
		reach.ahead[target] = false
	}
	return target
}
