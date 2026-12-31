package app

import (
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
)

// Who changed a row's relation since the run that last gave it, and what it
// takes then (notion_migration_relations_here.go says the rule).

type notionMigrationRelationsSettling struct {
	linker     *notionImportLinker
	row        *graphDatabaseRow
	properties map[string]databaseRelationPairProperty
	stands     map[string][]string
}

type notionMigrationRelationTaken struct {
	rows          []string
	write, unsure bool
}

func (linker *notionImportLinker) settleRelations(row *graphDatabaseRow, columns []string) (*notionMigrationRelationsSettling, error) {
	owner := linker.payload.AuthorityOwnerID
	settling := &notionMigrationRelationsSettling{linker: linker, row: row, stands: map[string][]string{}}
	var err error
	if settling.properties, err = loadDatabaseRelationPairProperties(linker.app, owner, columns); err != nil {
		return nil, err
	}
	for _, propertyID := range columns {
		if settling.stands[propertyID], err = loadDatabaseRelationPairTargets(linker.app, owner, row.ID, propertyID); err != nil {
			return nil, err
		}
	}
	return settling, nil
}

func (settling *notionMigrationRelationsSettling) pair(propertyID string) *databaseRelationPair {
	property, known := settling.properties[propertyID]
	if !known {
		return nil
	}
	pair := databaseRelationPairOf(propertyID, property.DataSourceID, property.Type, property.Config)
	if pair == nil || pair.selfPaired(propertyID) {
		return nil
	}
	return pair
}

// given are the rows the source gives a column now. One the column names for
// another row's property is given still when a person took it out here.
func (settling *notionMigrationRelationsSettling) given(propertyID, rowSource string) ([]string, error) {
	linker, given := settling.linker, graphRelationRowIDs(settling.row.Values[propertyID].Value)
	pair := settling.pair(propertyID)
	if pair == nil || !linker.run.sharesColumns() {
		return given, nil
	}
	for _, id := range linker.relations.kept.Gave[propertyID] {
		if slices.Contains(given, id) {
			continue
		}
		if writes, err := linker.writesShared(id, pair.PairPropertyID, rowSource); err != nil {
			return nil, err
		} else if writes {
			given = append(slices.Clone(given), id)
		}
	}
	return given, nil
}

// take is what the column takes of the rows the source gives it.
func (settling *notionMigrationRelationsSettling) take(propertyID string, given []string) (notionMigrationRelationTaken, error) {
	relations := &settling.linker.relations
	stands := settling.stands[propertyID]
	stood := stands
	if kept, changed := relations.kept.Stood[propertyID]; changed && relations.kept.StoodIn == settling.linker.job.ID {
		stood = kept
	}
	gave, sure, err := settling.gave(propertyID)
	if err != nil {
		return notionMigrationRelationTaken{}, err
	}
	// Before a run of the move has finished nobody sees what it makes: whatever
	// stands is what a stopped one came to.
	unkept := relations.kept.Run == ""
	unseen := unkept && settling.linker.payload.lastDone() == 0
	write := func(rows []string) (notionMigrationRelationTaken, error) {
		return notionMigrationRelationTaken{rows: rows, write: true}, nil
	}
	switch same := notionMigrationSameRows; {
	case unseen || same(stood, given):
		// In step: written again, for its other side to be put in step too.
		if sure && slices.Equal(gave, given) && same(stands, given) {
			return write(stands)
		}
		return write(given)
	case !sure:
		return notionMigrationRelationTaken{unsure: true}, nil
	case same(gave, given):
		return notionMigrationRelationTaken{unsure: unkept && settling.linker.payload.RelationsUnsure}, nil
	case same(stood, gave):
		return write(given)
	}
	lists, err := settling.lists(propertyID, gave, given, stood)
	if err != nil {
		return notionMigrationRelationTaken{}, err
	}
	if lists {
		added, gone := databaseRelationPairDiff(gave, given)
		rows := slices.DeleteFunc(slices.Clone(stands), func(id string) bool { return slices.Contains(gone, id) })
		for _, id := range added {
			if !slices.Contains(rows, id) {
				rows = append(rows, id)
			}
		}
		return write(rows)
	}
	if over := settling.linker.payload.overwrote; over != nil {
		say := notionMigrationTouchSayer(settling.linker.app, settling.linker.job.WorkspaceID)
		over.add(notionMigrationTouch{PageID: settling.row.ID, PropertyID: propertyID, Was: notionMigrationTouchCut(notionMigrationRelationWords(stood, say))})
	}
	return write(given)
}

// gave are the rows the run that last came to the row gave the column, but
// those it can't name now; false when nothing says.
func (settling *notionMigrationRelationsSettling) gave(propertyID string) ([]string, bool, error) {
	linker, relations := settling.linker, &settling.linker.relations
	placed := func(rows []string) []string {
		return slices.DeleteFunc(slices.Clone(rows), func(id string) bool { return relations.unplaced[id] })
	}
	if relations.kept.Run != "" {
		return placed(relations.kept.Gave[propertyID]), true, nil
	}
	if relations.made {
		return nil, true, nil
	}
	if relations.before == nil {
		return nil, false, nil
	}
	target, _ := settling.properties[propertyID].Config["relationDatabaseId"].(string)
	gave := []string{}
	for _, propertySource := range relations.from[propertyID] {
		value := relations.before[propertySource]
		if entry, object := linker.run.objectColumn(propertySource); object {
			rows, err := settling.objectsGiven(propertyID, target, entry, propertySource, value)
			if err != nil {
				return nil, false, err
			}
			gave = append(gave, rows...)
			continue
		}
		related, _ := value.Value.([]any)
		candidates, ordered := map[string]struct{}{}, []string{}
		for _, item := range related {
			notionID, _ := item.(string)
			// One this run brought is the source's to add, though it named it before.
			if brought, err := linker.broughtBefore(notionID); err != nil || !brought {
				if err != nil {
					return nil, false, err
				}
				continue
			}
			nativeID, err := linker.lookup(notionID, "row")
			if err != nil {
				return nil, false, err
			}
			if _, twice := candidates[nativeID]; nativeID != "" && !twice {
				candidates[nativeID] = struct{}{}
				ordered = append(ordered, nativeID)
			}
		}
		references, err := loadGraphReferences(linker.app, "leafen_database_rows", candidates)
		if err != nil {
			return nil, false, err
		}
		for _, id := range ordered {
			if reference, found := references[id]; found && reference.DataSourceID == target && !slices.Contains(gave, id) {
				gave = append(gave, id)
			}
		}
	}
	// Those it names for another row's property that row's own cell says.
	for _, id := range relations.shared[propertyID] {
		if !slices.Contains(gave, id) {
			gave = append(gave, id)
		}
	}
	return placed(gave), true, nil
}

// broughtBefore is whether a run before this one brought a row.
func (linker *notionImportLinker) broughtBefore(notionID string) (bool, error) {
	forms := []string{notionID}
	if compact := strings.ReplaceAll(notionID, "-", ""); compact != notionID {
		forms = append(forms, compact)
	} else if len(compact) == 32 {
		forms = append(forms, compact[:8]+"-"+compact[8:12]+"-"+compact[12:16]+"-"+compact[16:20]+"-"+compact[20:])
	}
	encoded, err := json.Marshal(forms)
	if err != nil {
		return false, err
	}
	var found int
	err = linker.app.DB().NewQuery(`
		SELECT EXISTS(SELECT 1 FROM {{leafen_notion_migration_ledger}}
			WHERE [[migration_id]]={:migrationId} AND [[kind]]='row' AND [[source_id]] IN (SELECT [[value]] FROM json_each({:forms})))
	`).Bind(dbx.Params{"migrationId": linker.payload.MigrationID, "forms": string(encoded)}).Row(&found)
	return found == 1, err
}

// objectsGiven are the rows an earlier version's run linked for the names a
// value gave then: those they stand for now where it gives the same names, but
// one the plan has chosen since among several of that name; else the one row of
// each name, and for a name no one row has, one that isn't here.
func (settling *notionMigrationRelationsSettling) objectsGiven(
	propertyID, dataSourceID string, entry notionMigrationPlanProperty, propertySource string, value notionDatabaseRowValuePlan,
) ([]string, error) {
	linker := settling.linker
	titled, _, err := linker.objectRowsByTitle(dataSourceID)
	if err != nil {
		return nil, err
	}
	chosen := map[string]string{}
	for _, choice := range entry.Values {
		name := comparedText(strings.TrimSpace(choice.From))
		if chosen[name], err = linker.lookup(strings.TrimSpace(choice.To), "row"); err != nil {
			return nil, err
		}
	}
	if linker.relations.same[propertySource] {
		rows := slices.Clone(linker.relations.objects[propertySource])
		for name, id := range chosen {
			if len(titled.rows[name]) > 1 && !slices.Contains(settling.stands[propertyID], id) {
				rows = slices.DeleteFunc(rows, func(row string) bool { return row == id })
			}
		}
		return rows, nil
	}
	names, err := linker.objectNames(propertySource, value)
	if err != nil {
		return nil, err
	}
	rows := []string{}
	for _, name := range names {
		id := chosen[comparedText(name)]
		if held := titled.rows[comparedText(name)]; id == "" && len(held) == 1 {
			id = held[0]
		}
		if id = cmpOr(id, "name:"+name); !slices.Contains(rows, id) {
			rows = append(rows, id)
		}
	}
	return rows, nil
}

// lists is whether a column is the side of a two-way relation that lists the
// rows naming it, each by its own cell, rather than a choice of the row's own:
// the side whose other is held to one page, and else the one that names
// several, in this very row or somewhere in the source where the other never does.
func (settling *notionMigrationRelationsSettling) lists(propertyID string, cells ...[]string) (bool, error) {
	pair := settling.pair(propertyID)
	if pair == nil || databaseRelationLimit(settling.properties[propertyID].Config) == 1 {
		return false, nil
	}
	others, err := loadDatabaseRelationPairProperties(settling.linker.app, settling.linker.payload.AuthorityOwnerID, []string{pair.PairPropertyID})
	if err != nil {
		return false, err
	}
	other, known := others[pair.PairPropertyID]
	if !known {
		return false, nil
	}
	if databaseRelationLimit(other.Config) == 1 || slices.ContainsFunc(cells, func(rows []string) bool { return len(rows) > 1 }) {
		return true, nil
	}
	many, err := settling.linker.namesSeveral(propertyID)
	if err != nil || !many {
		return false, err
	}
	many, err = settling.linker.namesSeveral(pair.PairPropertyID)
	return !many, err
}

// namesSeveral is whether the source gives a row several rows by a relation:
// read there, as the rows here hold what this run has changed on their other
// side and not come to yet.
func (linker *notionImportLinker) namesSeveral(propertyID string) (bool, error) {
	if many, known := linker.relations.many[propertyID]; known {
		return many, nil
	}
	var found int
	if err := linker.app.DB().NewQuery(`
		SELECT EXISTS(SELECT 1 FROM {{leafen_notion_import_mappings}} AS [[property]]
			JOIN {{leafen_notion_import_sources}} AS [[staged]] ON [[staged]].[[job_id]]={:jobId} AND [[staged]].[[source_id]]=[[property]].[[source_id]]
			JOIN {{leafen_notion_import_sources}} AS [[row]] ON [[row]].[[job_id]]={:jobId} AND [[row]].[[kind]]='row'
				AND [[row]].[[parent_source_id]]=[[staged]].[[parent_source_id]]
			WHERE [[property]].[[job_id]]={:jobId} AND [[property]].[[kind]]='property' AND [[property]].[[native_id]]={:property}
				AND EXISTS(SELECT 1 FROM json_each([[row]].[[text]]) AS [[cell]]
					WHERE [[cell]].[[key]]=[[property]].[[source_id]] AND json_array_length([[cell]].[[value]], '$.value')>1))
	`).Bind(dbx.Params{"jobId": linker.job.ID, "property": propertyID}).Row(&found); err != nil {
		return false, err
	}
	linker.relations.many[propertyID] = found == 1
	return found == 1, nil
}

func notionMigrationSameRows(left, right []string) bool {
	return len(left) == len(right) && !slices.ContainsFunc(left, func(id string) bool { return !slices.Contains(right, id) })
}
