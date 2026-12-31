package app

import (
	"encoding/json"
	"path"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
)

// Which relation nests a database's sub-items Notion's API doesn't say: a
// view that shows them gives how (subtasks), its property_id empty (seen
// 2026-12-22 and 2026-12-23), and the data source gives its two-way relations
// to itself — the one that nests them, and often another its dependencies go
// by. A migration that read the person's own Notion knows it
// (notion_migration_formats_subitems.go). Without that, an import tells the
// one apart, and its Parent item from its Sub-items, by what the API does
// give of it, the surest first:
//
//  1. The ID one of Notion's own templates gave it: such an ID says what the
//     relation is for in every language ("notion://tasks/parent_task_relation",
//     "notion://tasks/task_blocked_by_relation").
//  2. Its two names, as turning sub-items or dependencies on names them.
//  3. A timeline of the data source that draws its dependencies by it
//     (arrows_by): that one is the dependencies'.
//  4. One side held to one page, as turning sub-items on holds a Parent item.
//
// Of several told so, the one its rows are related by is it: turning
// sub-items on makes a pair of their own, which stays empty when a person then
// points them at a relation the database had. Where none is told and a view
// surely shows sub-items (notionImportSubitemsSurelyOn), it is the one pair
// that isn't the dependencies', if its rows say which side is the Parent
// item: no row has several, and some row has several of the other. Otherwise
// it can't be told, and the report says so; nor where the one told is a pair
// turning sub-items on made, which no row uses, beside another that nests rows.

// notionImportStoredProperty is an imported property as stored, with its config.
type notionImportStoredProperty struct {
	ID     string `db:"id"`
	Config string `db:"config"`
}

// notionImportSelfRelation is a side of a two-way relation of a data source to
// itself: its ID in Notion and its name there, and whether it holds one page.
type notionImportSelfRelation struct {
	ID       string
	NotionID string
	Name     string
	Limited  bool
}

// What a two-way relation of a data source to itself is for.
const (
	notionImportSelfPairUntold = iota
	notionImportSelfPairSubitems
	notionImportSelfPairDependencies
)

// notionImportSelfPairs are a data source's two-way relations to itself, each
// once, its two sides by their IDs' order.
func notionImportSelfPairs(dataSourceID string, properties []notionImportStoredProperty, names map[string]string) [][2]notionImportSelfRelation {
	configs := make(map[string]map[string]any, len(properties))
	for _, property := range properties {
		config := map[string]any{}
		if json.Unmarshal([]byte(property.Config), &config) == nil {
			configs[property.ID] = config
		}
	}
	side := func(id string) notionImportSelfRelation {
		notionID, _ := configs[id]["notionPropertyId"].(string)
		notionID = notionImportPropertyKey(notionID)
		return notionImportSelfRelation{ID: id, NotionID: notionID, Name: names[notionID], Limited: databaseRelationLimit(configs[id]) == 1}
	}
	pairs := [][2]notionImportSelfRelation{}
	for _, property := range properties {
		config, read := configs[property.ID]
		other, _ := config["relatedPropertyId"].(string)
		target, _ := config["relationDatabaseId"].(string)
		otherConfig, paired := configs[other]
		if !read || !paired || target != dataSourceID || other <= property.ID || otherConfig["relatedPropertyId"] != property.ID {
			continue
		}
		pairs = append(pairs, [2]notionImportSelfRelation{side(property.ID), side(other)})
	}
	return pairs
}

// notionImportHeldToOnePair is the two-way relation of a data source to itself
// one side of which holds one page; none for no such relation, or more than
// one. It alone was told before (notionImportConversion 2).
func notionImportHeldToOnePair(pairs [][2]notionImportSelfRelation) *databaseSubitemPair {
	var held *databaseSubitemPair
	for _, pair := range pairs {
		if pair[0].Limited == pair[1].Limited {
			continue
		}
		if held != nil {
			return nil
		}
		held = notionImportSubitemPairFrom(pair, pair[1].Limited)
	}
	return held
}

// notionImportSubitemPairFrom is a pair of sides whose Parent item is the
// second where it says so, else the first.
func notionImportSubitemPairFrom(pair [2]notionImportSelfRelation, second bool) *databaseSubitemPair {
	if second {
		return &databaseSubitemPair{Parent: pair[1].ID, Children: pair[0].ID}
	}
	return &databaseSubitemPair{Parent: pair[0].ID, Children: pair[1].ID}
}

// notionImportSelfRelationWord is a relation's name without what its
// spellings differ in: "Sub-items", "Sub-item", "Subitem" and the "Sub-item 1"
// of a database that has a Sub-item already are one.
func notionImportSelfRelationWord(name string) string {
	word := strings.TrimRight(strings.TrimSpace(name), "0123456789")
	word = strings.NewReplacer(" ", "", "-", "").Replace(strings.ToLower(word))
	return strings.TrimSuffix(word, "s")
}

// notionImportSelfRelationNamed is what a side of such a relation is named for.
type notionImportSelfRelationNamed struct {
	use    int
	parent bool
}

// notionImportSelfRelationNames are what the sides are named when sub-items
// or dependencies are turned on.
var notionImportSelfRelationNames = func() map[string]notionImportSelfRelationNamed {
	names := map[string]notionImportSelfRelationNamed{}
	add := func(named notionImportSelfRelationNamed, given ...string) {
		for _, name := range given {
			names[notionImportSelfRelationWord(name)] = named
		}
	}
	for _, spoken := range []map[string]generatedNames{generatedNamesElsewhere, generatedNamesByLanguage} {
		for _, given := range spoken {
			add(notionImportSelfRelationNamed{notionImportSelfPairSubitems, true}, given.ParentItem, given.ParentTask, given.ParentPage)
			add(notionImportSelfRelationNamed{notionImportSelfPairSubitems, false}, given.SubItems, given.SubTasks, given.SubPages)
			add(notionImportSelfRelationNamed{use: notionImportSelfPairDependencies}, given.BlockedBy, given.Blocking)
		}
	}
	return names
}()

// notionImportSelfPairUse is what a two-way relation of a data source to
// itself is for, by what the API gives of it, and whether its second side is
// the Parent item. arrows are the properties its timelines draw dependencies by.
func notionImportSelfPairUse(pair [2]notionImportSelfRelation, arrows map[string]bool) (int, bool) {
	for index, side := range pair {
		template, ofTemplate := strings.CutPrefix(side.NotionID, "notion://")
		part, relation := strings.CutSuffix(path.Base(template), "_relation")
		switch {
		case !ofTemplate || !relation:
		case strings.HasSuffix(part, "_blocked_by"), strings.HasSuffix(part, "_blocking"):
			return notionImportSelfPairDependencies, false
		case strings.HasPrefix(part, "parent_"):
			return notionImportSelfPairSubitems, index == 1
		case strings.HasPrefix(part, "sub_"):
			return notionImportSelfPairSubitems, index == 0
		}
	}
	first, firstNamed := notionImportSelfRelationNames[notionImportSelfRelationWord(pair[0].Name)]
	second, secondNamed := notionImportSelfRelationNames[notionImportSelfRelationWord(pair[1].Name)]
	if firstNamed && secondNamed && first.use == second.use && (first.use == notionImportSelfPairDependencies || first.parent != second.parent) {
		return first.use, second.parent
	}
	if arrows[pair[0].NotionID] || arrows[pair[1].NotionID] {
		return notionImportSelfPairDependencies, false
	}
	if pair[0].Limited != pair[1].Limited {
		return notionImportSelfPairSubitems, pair[1].Limited
	}
	return notionImportSelfPairUntold, false
}

// notionImportSubitemsSurelyOn reports whether a view's settings say its
// database shows sub-items: how was chosen, or which of them its filter goes
// by, as turning them on sets it. A table changed on the screen says the other
// scope of any database, and a view that was once a chart that it shows them
// flat (seen 2026-11-18).
func notionImportSubitemsSurelyOn(mode, scope string) bool {
	return mode == "show" || mode == "hidden" || mode == "" && (scope == "parents" || scope == "subitems")
}

// notionImportSubitemsSaid is what a data source's views say of its self
// relations: whether one says anything of sub-items, shows sub-items nested, or surely does, and the
// properties its timelines draw dependencies by.
type notionImportSubitemsSaid struct {
	any    bool
	nested bool
	sure   bool
	arrows map[string]bool
}

// subitemsSaid reads what the staged views of a data source say.
func (linker *notionImportLinker) subitemsSaid(dataSourceKey string) (notionImportSubitemsSaid, error) {
	said, texts := notionImportSubitemsSaid{arrows: map[string]bool{}}, []string{}
	if err := linker.app.DB().NewQuery(`SELECT [[text]] FROM {{leafen_notion_import_sources}}
		WHERE [[job_id]]={:jobId} AND [[kind]]='view' AND (instr([[text]], '"subtasks"')>0 OR instr([[text]], '"arrows_by"')>0)
			AND COALESCE(NULLIF(json_extract([[text]], '$.dataSourceKey'), ''), [[parent_source_id]])={:key}`).
		Bind(dbx.Params{"jobId": linker.job.ID, "key": dataSourceKey}).Column(&texts); err != nil {
		return said, err
	}
	for _, text := range texts {
		plan := notionImportViewPlan{}
		settings := struct {
			Subtasks *struct {
				DisplayMode string `json:"display_mode"`
				FilterScope string `json:"filter_scope"`
			} `json:"subtasks"`
			ArrowsBy *struct {
				PropertyID string `json:"property_id"`
			} `json:"arrows_by"`
		}{}
		if json.Unmarshal([]byte(text), &plan) != nil || json.Unmarshal(plan.Configuration, &settings) != nil {
			continue
		}
		if settings.ArrowsBy != nil && settings.ArrowsBy.PropertyID != "" {
			said.arrows[notionImportPropertyKey(settings.ArrowsBy.PropertyID)] = true
		}
		said.any = said.any || settings.Subtasks != nil
		if subtasks := settings.Subtasks; subtasks != nil && subtasks.DisplayMode != "disabled" && subtasks.DisplayMode != "flattened" {
			said.nested = true
			said.sure = said.sure || notionImportSubitemsSurelyOn(subtasks.DisplayMode, subtasks.FilterScope)
		}
	}
	return said, nil
}

// tellSubitemPair tells a converter the relation a data source's sub-items
// nest by, and the one a version before this one told, by the names the
// source gives its properties.
func (linker *notionImportLinker) tellSubitemPair(
	converter *notionImportViewConverter, said notionImportSubitemsSaid, dataSourceKey, dataSourceID string, names map[string]string,
) error {
	pairs := notionImportSelfPairs(dataSourceID, converter.stored, names)
	if err := linker.guessSubitemPair(converter, said, pairs); err != nil {
		return err
	}
	return linker.takeReadSubitemPair(converter, said, dataSourceKey, pairs) // notion_migration_formats_subitems.go
}

// guessSubitemPair tells it by what Notion's API gives.
func (linker *notionImportLinker) guessSubitemPair(converter *notionImportViewConverter, said notionImportSubitemsSaid, pairs [][2]notionImportSelfRelation) error {
	converter.subitemsBefore = notionImportHeldToOnePair(pairs)
	told, left := []*databaseSubitemPair{}, [][2]notionImportSelfRelation{}
	for _, pair := range pairs {
		switch use, second := notionImportSelfPairUse(pair, said.arrows); use {
		case notionImportSelfPairSubitems:
			told = append(told, notionImportSubitemPairFrom(pair, second))
			if made := told[len(told)-1]; pair[0].Limited && made.Parent == pair[0].ID || pair[1].Limited && made.Parent == pair[1].ID {
				converter.subitemsMade = append(converter.subitemsMade, *made)
			}
		case notionImportSelfPairUntold:
			left = append(left, pair)
		}
	}
	if len(told) == 1 && (len(left) == 0 || !said.sure || len(converter.subitemsMade) == 0) {
		converter.subitems = told[0]
		return nil
	}
	if len(told) == 0 && (len(left) == 0 || !said.sure) {
		return nil
	}
	most, err := linker.mostRelated(pairs)
	if err != nil {
		return err
	}
	if len(told) == 1 && most[told[0].Parent]+most[told[0].Children] == 0 && slices.ContainsFunc(left, func(pair [2]notionImportSelfRelation) bool {
		return most[pair[0].ID] > 1 != (most[pair[1].ID] > 1)
	}) {
		// Made as sub-items were turned on and used by no row, beside a
		// relation some row has several of: pointed at that one since, as like as not.
		converter.subitemsUntold = true
		return nil
	} else if len(told) == 1 {
		converter.subitems = told[0]
		return nil
	}
	related := []*databaseSubitemPair{}
	for _, pair := range told {
		if most[pair.Parent]+most[pair.Children] > 0 {
			related = append(related, pair)
		}
	}
	switch {
	case len(related) == 1:
		converter.subitems = related[0]
	case len(told) == 0 && len(left) == 1:
		if first, second := most[left[0][0].ID] > 1, most[left[0][1].ID] > 1; first != second {
			converter.subitems = notionImportSubitemPairFrom(left[0], first)
		}
	case len(told) > 1 && len(related) == 0:
		// None nests anything: the one held to one page is as they were made.
		converter.subitems = converter.subitemsBefore
	}
	converter.subitemsUntold = converter.subitems == nil
	return nil
}

// mostRelated is how many rows a row relates to at most by each side of the
// pairs; 0 for one no row is related by.
func (linker *notionImportLinker) mostRelated(pairs [][2]notionImportSelfRelation) (map[string]int, error) {
	most := map[string]int{}
	for _, pair := range pairs {
		for _, side := range pair {
			count := 0
			if err := linker.app.DB().NewQuery(`SELECT COALESCE(MAX(json_array_length([[value]])), 0) FROM {{leafen_database_row_values}} AS [[cell]]
				WHERE ` + databasePropertyValuesSQL("[[cell]]", "{:id}") + ` AND json_valid([[value]]) AND json_type([[value]])='array'`).
				Bind(dbx.Params{"id": side.ID}).Row(&count); err != nil {
				return nil, err
			}
			most[side.ID] = count
		}
	}
	return most, nil
}

// subitemsOnByEarlier reports whether the pair a data source's sub-items are
// on by is the one an earlier version's import turned them on by, which this
// run corrects (notion_import_corrections.go), or the one this one tells
// without the reading that has just come: this one tells another. The first
// conversion alone turned them on so: what was moved before it came with none
// on, and where they are on, a person turned them on, by the relation they
// chose.
func (linker *notionImportLinker) subitemsOnByEarlier(converter *notionImportViewConverter, on databaseSubitemPair) (bool, error) {
	if unread := converter.subitemsUnread; unread != nil && unread.subitems != nil && unread.subitems.Parent == on.Parent {
		return true, nil
	}
	if converter.subitemsBefore == nil || converter.subitemsBefore.Parent != on.Parent {
		return false, nil
	}
	earlier, corrects, err := linker.earlierConversion()
	return corrects && earlier == 1, err
}
