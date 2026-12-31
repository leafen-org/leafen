package app

import (
	"encoding/json"
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
)

// An option of a select, a multi-select or a status is what its cells hold:
// typed into one, brought in with them, or made of their text as the property
// changed type. So its name, its color and how many there are show to whoever
// sees the property's values, wherever the property's settings are read
// (propertyConfig), and to no one the property shows its name alone. Someone a
// rule shows the values of some rows only, by a person property that names
// them there, reads the options those rows hold — or all of them, where the
// rule lets them set the value there and so pick one (picksOptions).
//
// The property's own rule says who; what the settings keep besides — which
// options there are, a status's groups — isn't told to be missing: the options
// they read are the ones there are for them, and what they write keeps the
// rest (settings_as_written.go).

// optionTypes are the properties whose settings hold options.
var optionTypes = databasePropertyConversionOptionTypes

// optionsSeen are the options of a property its reader sees: all, or those by
// their IDs.
type optionsSeen struct {
	all bool
	ids map[string]bool
}

func (seen optionsSeen) sees(id string) bool { return seen.all || seen.ids[id] }

// seesGroup is sees for a group of a view, the one of no value among them.
func (seen optionsSeen) seesGroup(group any) bool {
	id, named := group.(string)
	return seen.all || named && (id == "" || seen.ids[id])
}

// groupsShown is what a view's setting says of its groups — a list of them, or
// such lists by their names — as someone who doesn't see them all reads it;
// nil where they see none.
func (seen optionsSeen) groupsShown(setting any) any {
	if len(seen.ids) == 0 {
		return nil
	}
	switch groups := setting.(type) {
	case []any:
		return slices.DeleteFunc(slices.Clone(groups), func(group any) bool { return !seen.seesGroup(group) })
	case map[string]any:
		shown := maps.Clone(groups)
		for key, value := range groups {
			if shown[key] = seen.groupsShown(value); shown[key] == nil {
				delete(shown, key)
			}
		}
		return shown
	}
	return nil
}

// groupsKept is such a setting as they write it, with what they didn't see of
// it put back where it stood.
func (seen optionsSeen) groupsKept(written, kept any) any {
	switch groups := kept.(type) {
	case []any:
		next := slices.Clone(anyList(written))
		for index, group := range groups {
			if !seen.seesGroup(group) {
				next = slices.Insert(next, min(index, len(next)), group)
			}
		}
		return next
	case map[string]any:
		given, _ := written.(map[string]any)
		next := maps.Clone(given)
		if next == nil {
			next = map[string]any{}
		}
		for key, value := range groups {
			next[key] = seen.groupsKept(given[key], value)
		}
		return next
	}
	return firstPresent(written, kept)
}

func firstPresent(values ...any) any {
	for _, value := range values {
		if value != nil {
			return value
		}
	}
	return nil
}

// optionsKept puts back, in a property's settings as someone who doesn't see
// all its options writes them, those they didn't see: each where it stood,
// in its group, and the one a row without a value takes.
func (seen optionsSeen) optionsKept(next, stored map[string]any) {
	delete(next, databaseOptionsPartlyKey)
	if delete(next, databaseGoneOptionsKey); stored[databaseGoneOptionsKey] != nil {
		next[databaseGoneOptionsKey] = stored[databaseGoneOptionsKey]
	}
	options := slices.Clone(anyList(next["options"]))
	has := func(items []any, id string) bool {
		return slices.ContainsFunc(items, func(raw any) bool {
			option, _ := raw.(map[string]any)
			return raw == id || mapString(option, "id") == id
		})
	}
	for index, raw := range anyList(stored["options"]) {
		option, _ := raw.(map[string]any)
		if id := mapString(option, "id"); !seen.sees(id) && !has(options, id) {
			options = slices.Insert(options, min(index, len(options)), raw)
		}
	}
	if _, held := stored["options"]; held {
		next["options"] = options
	}
	groups := anyList(next["statusGroups"])
	for _, raw := range anyList(stored["statusGroups"]) {
		kept, _ := raw.(map[string]any)
		at := slices.IndexFunc(groups, func(one any) bool {
			group, _ := one.(map[string]any)
			return mapString(group, "id") == mapString(kept, "id")
		})
		if at < 0 {
			continue
		}
		group := maps.Clone(groups[at].(map[string]any))
		ids := slices.Clone(anyList(group["optionIds"]))
		for index, id := range anyList(kept["optionIds"]) {
			if text, _ := id.(string); !seen.sees(text) && !has(ids, text) {
				ids = slices.Insert(ids, min(index, len(ids)), id)
			}
		}
		group["optionIds"] = ids
		groups = slices.Clone(groups)
		groups[at] = group
		next["statusGroups"] = groups
	}
	if first := mapString(stored, "defaultOptionId"); first != "" && !seen.sees(first) && mapString(next, "defaultOptionId") == "" {
		next["defaultOptionId"] = first
	}
}

// optionsOf are the options of a property the reader sees.
func (sight *settingsSight) optionsOf(propertyID string) (optionsSeen, error) {
	every := optionsSeen{all: true}
	if ruled, err := sight.hasRules(); err != nil || !ruled || propertyID == "" {
		return every, err
	}
	if seen, asked := sight.options[propertyID]; asked {
		return seen, nil
	}
	seen, err := sight.values.optionsShown(propertyID)
	if err == nil {
		if sight.options == nil {
			sight.options = map[string]optionsSeen{}
		}
		sight.options[propertyID] = seen
	}
	return seen, err
}

// optionsShown are the options of a property whose values the reader sees.
func (sight *databaseValueSight) optionsShown(propertyID string) (optionsSeen, error) {
	sourceID, err := sight.source(propertyID)
	if err != nil || sourceID == "" {
		return optionsSeen{all: true}, err
	}
	reader, err := sight.reader(sourceID, "")
	if err != nil || !reader.restricted(sourceID, propertyID) {
		return optionsSeen{all: true}, err
	}
	if err := reader.readsRowsAlone(sourceID); err != nil {
		return optionsSeen{}, err
	}
	level, err := reader.level(sourceID, propertyID, nil)
	if err != nil || propertyAccessShowsValues(level) {
		return optionsSeen{all: err == nil}, err
	}
	seen := optionsSeen{ids: map[string]bool{}}
	if sight.readerID == "" {
		return seen, nil
	}
	if picks, err := sight.picksOptions(reader, sourceID, propertyID); err != nil || picks {
		return optionsSeen{all: err == nil}, err
	}
	// In some rows alone: those a person property the rule names holds them in.
	for _, exception := range reader.rules[sourceID][propertyID].exceptionsByPerson() {
		if err := sight.optionsWhereNamed(sourceID, propertyID, exception.PrincipalID, seen.ids); err != nil {
			return optionsSeen{}, err
		}
	}
	return seen, nil
}

// picksOptions is whether the rule lets the reader set the property's value in
// a row that names them: one they make — whoever makes pages in the database
// may put themselves in one — or one that is there. They pick among its
// options, so they read them all; which row holds which, they don't.
func (sight *databaseValueSight) picksOptions(reader *databasePropertyAccessReader, sourceID, propertyID string) (bool, error) {
	named := slices.DeleteFunc(reader.rules[sourceID][propertyID].exceptionsByPerson(), func(exception storedDatabasePropertyAccessException) bool {
		return !propertyAccessEditsValues(exception.Level) && exception.Level != propertyAccessInherit
	})
	if len(named) == 0 {
		return false, nil
	}
	// The database's own role: a row's, given alone, makes none in it.
	if role, err := databaseSourceRoleOf(sight.app, sight.readerID, sourceID); err != nil || role.Role >= pageAccessRoleEdit {
		return err == nil, err
	}
	database, err := dataSourceOwnDatabase(sight.app, sourceID)
	if err != nil {
		return false, err
	}
	if _, err := authorizePageMaking(sight.app, sight.readerID, database.PageID, database.ContainerID); err == nil || !isPermissionDenied(err) {
		return err == nil, err
	}
	// Who only reads the database, or some rows of it, changes those shared with them to edit.
	shared, err := rowsSharedToEdit(sight.app, sight.readerID, sourceID)
	if err != nil || len(shared) == 0 {
		return false, err
	}
	for _, exception := range named {
		rowIDs := []string{}
		if err := sight.app.DB().NewQuery(`SELECT [[theirs]].[[id]] FROM (` + rowsNamingSQL(exception.PrincipalID) + `) AS [[theirs]]
			WHERE ` + databaseRowNotTrashedSQL("[[theirs]].[[id]]")).
			Bind(dbx.Params{"source": sourceID, "person": exception.PrincipalID, "reader": sight.readerID}).Column(&rowIDs); err != nil {
			return false, err
		}
		for _, rowID := range rowIDs {
			if !shared[rowID] {
				continue
			}
			if edits, err := sight.edits(rowID, propertyID); err != nil || edits {
				return err == nil, err
			}
		}
	}
	return false, nil
}

// rowsNamingSQL are the rows of the data source {:source} that the person
// property {:person} names {:reader} in, or, of who made them, that they made.
// They are few of the database's, and are found by its owner and page.
func rowsNamingSQL(personID string) string {
	if personID == propertyAccessPageCreator {
		return `SELECT [[made]].[[id]] FROM {{leafen_data_sources}} AS [[source]]
			CROSS JOIN {{leafen_database_rows}} AS [[made]] ON [[made]].[[owner]] = [[source]].[[owner]]
				AND [[made]].[[page_id]] IN (SELECT [[source]].[[page_id]] UNION ` + heldDatabaseBothPagesSQL("[[source]].[[id]]") + `)
				AND [[made]].[[data_source_id]] = [[source]].[[id]]
			CROSS JOIN {{leafen_pages}} AS [[record]] ON [[record]].[[id]] = [[made]].[[id]]
			WHERE [[source]].[[id]] = {:source} AND ` + keptCreatedBySQL("[[record]].[[id]]", "[[record]]") + ` = {:reader}`
	}
	return `SELECT [[who]].[[row_id]] AS [[id]] FROM {{leafen_data_sources}} AS [[source]]
		CROSS JOIN {{leafen_database_row_values}} AS [[who]] ON [[who]].[[owner]] = [[source]].[[owner]]
			AND [[who]].[[page_id]] IN (SELECT [[source]].[[page_id]] UNION ` + heldDatabaseBothPagesSQL("[[source]].[[id]]") + `)
			AND [[who]].[[property_id]] = {:person}
		WHERE [[source]].[[id]] = {:source} AND instr([[who]].[[value]], {:reader}) > 0`
}

// exceptionsByPerson are a rule's exceptions that show values to whom a
// person property names in the row.
func (rule *databasePropertyAccessRule) exceptionsByPerson() []storedDatabasePropertyAccessException {
	if rule == nil {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(rule.Exceptions), func(exception storedDatabasePropertyAccessException) bool {
		return exception.PrincipalType != propertyAccessPrincipalProperty || !propertyAccessShowsValues(exception.Level) && exception.Level != propertyAccessInherit
	})
}

// optionsWhereNamed adds to ids the options a property holds in the rows a
// person property, or who made them, names the reader in: each checked in the
// rows that hold it, until one shows it.
func (sight *databaseValueSight) optionsWhereNamed(sourceID, propertyID, personID string, ids map[string]bool) error {
	// Their rows first, and each one's cell by its key.
	held := []struct {
		Value string `db:"value"`
		Rows  string `db:"rows"`
	}{}
	if err := sight.app.DB().NewQuery(`
		SELECT [[cell]].[[value]] AS [[value]], json_group_array([[cell]].[[row_id]]) AS [[rows]] FROM (` + rowsNamingSQL(personID) + `) AS [[theirs]]
		CROSS JOIN {{leafen_database_row_values}} AS [[cell]] ON [[cell]].[[row_id]] = [[theirs]].[[id]] AND [[cell]].[[property_id]] = {:property}
		WHERE ` + databaseRowNotTrashedSQL("[[cell]].[[row_id]]") + ` GROUP BY [[cell]].[[value]]
	`).Bind(dbx.Params{"source": sourceID, "property": propertyID, "person": personID, "reader": sight.readerID}).All(&held); err != nil {
		return err
	}
	for _, value := range held {
		named, rows := optionIDsHeld(json.RawMessage(value.Value)), []string{}
		if json.Unmarshal([]byte(value.Rows), &rows) != nil {
			continue
		}
		for _, rowID := range rows {
			if !slices.ContainsFunc(named, func(id string) bool { return !ids[id] }) {
				break
			}
			if shown, err := sight.shows(rowID, propertyID); err != nil {
				return err
			} else if shown {
				for _, id := range named {
					ids[id] = true
				}
			}
		}
	}
	return nil
}

// optionIDsHeld are the options a cell holds.
func optionIDsHeld(value json.RawMessage) []string {
	ids, one := []string{}, ""
	if json.Unmarshal(value, &ids) == nil {
		return ids
	}
	if json.Unmarshal(value, &one) == nil && one != "" {
		return []string{one}
	}
	return nil
}

// changedPropertyConfig is a property's settings as they go with values of it
// its reader is shown, before and after a change: the options those name
// among the ones they see.
func (sight *settingsSight) changedPropertyConfig(propertyID, propertyType string, raw json.RawMessage, values ...json.RawMessage) (json.RawMessage, error) {
	if _, options := optionTypes[propertyType]; !options {
		return raw, nil
	}
	seen, err := sight.optionsOf(propertyID)
	config := map[string]any{}
	if err != nil {
		return nil, err
	}
	if seen.all || json.Unmarshal(raw, &config) != nil {
		return raw, nil
	}
	shown := optionsSeen{ids: maps.Clone(seen.ids)}
	if shown.ids == nil {
		shown.ids = map[string]bool{}
	}
	for _, value := range values {
		for _, id := range optionIDsHeld(value) {
			shown.ids[id] = true
		}
	}
	shown.config(config)
	return json.Marshal(config)
}

// optionConfig puts the settings of a property with options as they are
// shown, and says whether they differ from those kept.
func (sight *settingsSight) optionConfig(propertyID string, config map[string]any) (bool, error) {
	seen, err := sight.optionsOf(propertyID)
	if err != nil || seen.all {
		return false, err
	}
	seen.config(config)
	return true, nil
}

// config takes out of a property's settings the options not seen.
func (seen optionsSeen) config(config map[string]any) {
	// The names of options that are gone are words of the values too.
	if gone := goneOptionsUnnamed(config); len(gone) > 0 {
		config[databaseGoneOptionsKey] = gone
	}
	if options, held := config["options"].([]any); held {
		config[databaseOptionsPartlyKey] = true
		config["options"] = slices.DeleteFunc(slices.Clone(options), func(raw any) bool {
			option, _ := raw.(map[string]any)
			return !seen.sees(mapString(option, "id"))
		})
	}
	if groups, held := config["statusGroups"].([]any); held {
		shown := make([]any, 0, len(groups))
		for _, raw := range groups {
			if group, ok := raw.(map[string]any); ok {
				group = maps.Clone(group)
				group["optionIds"] = slices.DeleteFunc(slices.Clone(anyList(group["optionIds"])), func(id any) bool {
					text, _ := id.(string)
					return !seen.sees(text)
				})
				raw = group
			}
			shown = append(shown, raw)
		}
		config["statusGroups"] = shown
	}
	if first := mapString(config, "defaultOptionId"); first != "" && !seen.sees(first) {
		delete(config, "defaultOptionId")
	}
	withoutImportedSettings(config)
}

func anyList(value any) []any {
	items, _ := value.([]any)
	if items == nil {
		return []any{}
	}
	return items
}
