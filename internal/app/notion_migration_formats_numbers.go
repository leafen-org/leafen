package app

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// How a number shows is what Notion's API doesn't give: a number property's
// bar or ring and its decimal places — its format the API gives —, and of a
// formula or a rollup its format too. The reading of the person's Notion
// brings it (notion_migration_formats_reader.js), by each database's own data
// sources and their properties, and the run sets each property it made as
// Notion shows it: one Notion shows plain is plain. A bar's color, format or
// places Leafen has none for keeps that property as it is, and the list of
// what is left names it (notion_migration_formats_left_numbers.go).

// notionMigrationNumberFormat is how one property shows its number: As is
// "bar" or "ring", with Color, the value a full one stands for (Of) and
// whether the number stays beside it (Value); its Format by Notion's name;
// and its decimal places ("precision_2"). Each is as Notion's page hands it,
// nil where none is set: one of another kind leaves its property, not the
// whole reading.
type notionMigrationNumberFormat struct {
	As     any `json:"as,omitempty"`
	Color  any `json:"color,omitempty"`
	Of     any `json:"of,omitempty"`
	Value  any `json:"value,omitempty"`
	Format any `json:"format,omitempty"`
	Places any `json:"places,omitempty"`
}

// notionMigrationNumbersMatched is what a run did with a database's numbers:
// the data sources whose reading it set, as the import stages them, and
// their properties it couldn't set, by theirs.
type notionMigrationNumbersMatched struct {
	Sources []string `json:"sources"`
	Left    []string `json:"left,omitempty"`
}

// notionMigrationNumberColors are the colors a bar or a ring takes, as the
// property's settings offer them; green is the one with none set.
var notionMigrationNumberColors = []string{"default", "gray", "brown", "orange", "yellow", "green", "blue", "purple", "pink", "red"}

const (
	notionMigrationNumberMostPlaces  = 5
	notionMigrationNumberPlaces      = "precision_"
	notionMigrationNumberDefaultFull = 100
)

// settings sets a property's config to show its number so; false, the config
// as it was, for a look Leafen has none for. A number property's format came
// with it from Notion's API.
func (format notionMigrationNumberFormat) settings(config map[string]any, computed bool) bool {
	set := map[string]any{}
	switch as, _ := format.As.(string); {
	case as == "bar" || as == "ring":
		set["numberDisplay"] = as
		if format.Color != nil && format.Color != "green" {
			color, _ := format.Color.(string)
			if !slices.Contains(notionMigrationNumberColors, color) {
				return false
			}
			set["numberDisplayColor"] = color
		}
		// A percent's bar fills at 1, which its settings don't offer to change.
		if format.Of != nil {
			full, isNumber := format.Of.(float64)
			if !isNumber || full <= 0 {
				return false
			}
			if full != notionMigrationNumberDefaultFull && format.Format != "percent" {
				set["numberDivideBy"] = full
			}
		}
		if format.Value == false {
			set["numberShowValue"] = false
		}
	case format.As != nil && as != "number":
		return false
	}
	if format.Places != nil {
		text, _ := format.Places.(string)
		written, named := strings.CutPrefix(text, notionMigrationNumberPlaces)
		places, err := strconv.Atoi(written)
		if !named || err != nil || places < 0 || places > notionMigrationNumberMostPlaces {
			return false
		}
		set["decimalPlaces"] = float64(places)
	}
	keys := []string{"numberDisplay", "numberDisplayColor", "numberDivideBy", "numberShowValue", "decimalPlaces"}
	if computed {
		keys = append(keys, "numberFormat")
		if format.Format != nil {
			name, _ := format.Format.(string)
			native, known := notionImportNumberFormats[name]
			if !known {
				return false
			}
			set["numberFormat"] = native
		}
	}
	for _, key := range keys {
		delete(config, key)
	}
	maps.Copy(config, set)
	return true
}

// notionMigrationNumberProperty is a property a run brought over that can
// come to a number: the data source it is of and its own id, as Notion names
// them, and where Leafen has it.
type notionMigrationNumberProperty struct {
	SourceID     string `db:"source_id"`
	PropertyID   string `db:"property_id"`
	DataSourceID string `db:"data_source_id"`
	PageID       string `db:"page_id"`
	Database     string `db:"database"`
	// The parts of SourceID.
	Source   string `db:"-"`
	NotionID string `db:"-"`
}

// notionMigrationNumberProperties are the number, formula and rollup
// properties a run brought over, in the order the databases and their
// properties came, each once: one that databases merged into it share looks
// as the first's, and a column a split, a merge or a conversion made stands
// for no property's look.
func notionMigrationNumberProperties(app core.App, jobID string) ([]notionMigrationNumberProperty, error) {
	rows := []notionMigrationNumberProperty{}
	if err := app.DB().NewQuery(`
		SELECT [[mapping]].[[source_id]], [[property]].[[id]] AS [[property_id]], [[property]].[[data_source_id]], [[property]].[[page_id]],
			COALESCE([[source]].[[title]], '') AS [[database]]
		FROM {{leafen_notion_import_mappings}} AS [[mapping]]
		JOIN {{leafen_database_properties}} AS [[property]] ON [[property]].[[id]] = [[mapping]].[[native_id]]
		JOIN {{leafen_data_sources}} AS [[source]] ON [[source]].[[id]] = [[property]].[[data_source_id]]
		WHERE [[mapping]].[[job_id]] = {:jobId} AND [[mapping]].[[kind]] = 'property'
			AND [[property]].[[type]] IN ({:number}, {:formula}, {:rollup})
		ORDER BY [[mapping]].[[created]], [[mapping]].[[source_id]]
	`).Bind(dbx.Params{
		"jobId": jobID, "number": graphValueTypeNumber, "formula": graphValueTypeFormula, "rollup": graphValueTypeRollup,
	}).All(&rows); err != nil {
		return nil, err
	}
	brought, seen := []notionMigrationNumberProperty{}, map[string]bool{}
	for _, row := range rows {
		row.Source, row.NotionID, _ = strings.Cut(row.SourceID, ":property:")
		if strings.Contains(row.NotionID, ":") || seen[row.PropertyID] {
			continue
		}
		seen[row.PropertyID] = true
		brought = append(brought, row)
	}
	return brought, nil
}

// numbers sets how a database's numbers show as the reading has them, each
// of its data sources' by itself.
func (matcher *notionMigrationFormatsMatcher) numbers(databaseID string, format *notionMigrationDatabaseFormat) error {
	format.NumbersMatched = nil
	if format.Numbers == nil {
		return nil // A reader before it read none.
	}
	if matcher.numbered == nil {
		brought, err := notionMigrationNumberProperties(matcher.app, matcher.job.ID)
		if err != nil {
			return err
		}
		matcher.numbered = map[string][]notionMigrationNumberProperty{}
		for _, property := range brought {
			matcher.numbered[property.Source] = append(matcher.numbered[property.Source], property)
		}
	}
	matched := notionMigrationNumbersMatched{Sources: []string{}}
	for _, collectionID := range slices.Sorted(maps.Keys(format.Numbers)) {
		source, err := matcher.sourceKey(databaseID, collectionID)
		if err != nil {
			return err
		}
		if source == "" {
			continue
		}
		left, err := matcher.sourceNumbers(source, format.Numbers[collectionID])
		if err != nil {
			return err
		}
		matched.Sources, matched.Left = append(matched.Sources, source), append(matched.Left, left...)
	}
	format.NumbersMatched = &matched
	return nil
}

// sourceNumbers sets a data source's properties as its reading has them and
// gives those it couldn't, by their keys: a look Leafen has none for, or a
// property someone changed or took away since.
func (matcher *notionMigrationFormatsMatcher) sourceNumbers(source string, read map[string]notionMigrationNumberFormat) ([]string, error) {
	byID := map[string]notionMigrationNumberFormat{}
	for id, format := range read {
		byID[notionImportPropertyKey(id)] = format
	}
	left, stored, changes := []string{}, map[string]map[string]databasePropertyAuthority{}, map[string][]graphOperation{}
	changed := map[string][]string{}
	for _, brought := range matcher.numbered[source] {
		format, found := byID[notionImportPropertyKey(brought.NotionID)]
		if !found {
			continue // Notion's isn't one that shows a number.
		}
		if stored[brought.PageID] == nil {
			var err error
			if stored[brought.PageID], err = loadDatabasePropertyRecords(matcher.app, brought.PageID); err != nil {
				return nil, err
			}
		}
		property, found := stored[brought.PageID][brought.PropertyID]
		if !found {
			continue
		}
		config := maps.Clone(property.Config)
		if config == nil {
			config = map[string]any{}
		}
		if !format.settings(config, property.Type != graphValueTypeNumber) {
			left = append(left, brought.SourceID)
			continue
		}
		if maps.EqualFunc(config, property.Config, notionImportSameSetting) {
			continue
		}
		encoded, err := json.Marshal(config)
		if err != nil {
			return nil, err
		}
		changes[brought.PageID] = append(changes[brought.PageID], graphOperation{Kind: graphOperationKindUpsertProperty, Property: &graphProperty{
			ID: brought.PropertyID, DataSourceID: brought.DataSourceID, Type: property.Type, Name: property.Name, Position: property.Position, Config: encoded,
		}})
		changed[brought.PageID] = append(changed[brought.PageID], brought.SourceID)
	}
	for _, pageID := range slices.Sorted(maps.Keys(changes)) {
		if err := matcher.apply(pageID, changes[pageID]); err != nil {
			if err := ignoreNotionMigrationFormatConflict(err); err != nil {
				return nil, err
			}
			left = append(left, changed[pageID]...)
		}
	}
	return left, nil
}
