package app

import (
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A filter on a select, multi-select or status names its options as Notion's
// API does, by name, and a status filter may name a whole group by its name
// (seen 2026-11-11: "Complete" keeps the rows in that group). A view keeps
// them by ID, as the app writes them, so it reads back by name and a filter
// the API wrote is the same option in the app.

// notionViewOption is an option or a status group: its ID and the name
// Notion's API gives it.
type notionViewOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// notionViewPropertyOptions are a select's, multi-select's or status's
// options, and a status's groups; nil for any other property.
func notionViewPropertyOptions(nativeType, rawConfig string) (options, groups []notionViewOption) {
	switch nativeType {
	case graphValueTypeSelect, graphValueTypeMultiSelect, graphValueTypeStatus:
	default:
		return nil, nil
	}
	config := struct {
		Options      []notionViewOption `json:"options"`
		StatusGroups []map[string]any   `json:"statusGroups"`
	}{}
	_ = json.Unmarshal([]byte(rawConfig), &config)
	options = make([]notionViewOption, 0, len(config.Options))
	for _, option := range config.Options {
		if option.ID = strings.TrimSpace(option.ID); option.ID != "" {
			options = append(options, notionViewOption{ID: option.ID, Name: strings.TrimSpace(option.Name)})
		}
	}
	if nativeType != graphValueTypeStatus {
		return options, nil
	}
	// A group by the name the data source's status gives it (To-do, In
	// progress, Complete), as notionDataSourceStatusConfig does.
	for index, group := range config.StatusGroups {
		id, _ := group["id"].(string)
		name, _ := group["name"].(string)
		if position := notionStatusGroupIndex(config.StatusGroups, index); position >= 0 {
			name = notionStatusGroupNames[position]
		}
		if id != "" {
			groups = append(groups, notionViewOption{ID: id, Name: name})
		}
	}
	return options, groups
}

// nativeOptionValues are the options a filter names, by their IDs: an
// option by its name, then a status's group by its name. A name the property
// has neither for is refused where the scope refuses them (the API's), as
// Notion's API refuses it, in Leafen's words, else kept as written (a Notion
// import's).
// A request that names groups by their own operators names options alone
// here, and a group's name is refused with the operator that takes it.
func (scope notionViewFilterScope) nativeOptionValues(property notionViewProperty, condition string, values []any) ([]any, error) {
	if property.Options == nil {
		// A rollup's values over a select are its options, as the app writes
		// them; a name none has is kept as written.
		ids := make([]any, len(values))
		for index, value := range values {
			name, _ := value.(string)
			ids[index] = value
			if id, found := notionViewOptionNamed(property.RolledOptions, name); found {
				ids[index] = id
			} else if scope.statusGroups {
				ids[index] = notionViewRolledNameAlone(property.RolledOptions, property.RolledGroups, name)
			}
		}
		return ids, nil
	}
	ids := make([]any, 0, len(values))
	for _, value := range values {
		name, _ := value.(string)
		id, found := notionViewOptionNamed(property.Options, name)
		if !found {
			if err := scope.statusGroupNamed(property, condition, name, len(values) > 1); err != nil {
				return nil, err
			}
			id, found = notionViewOptionNamed(property.Groups, name)
		}
		if !found && scope.refusesUnknownOptions {
			if len(property.Options) == 0 {
				return nil, notionViewFilterInvalid("Property %[3]q has no %[1]s option %[2]q.", property.OfficialType, name, property.Name)
			}
			// As Notion's says it (seen 2026-11-11), its groups left unlisted.
			return nil, notionViewFilterInvalid("Property %[3]q has no %[1]s option %[2]q; its options are %[4]s.",
				property.OfficialType, name, property.Name, notionViewOptionNames(property.Options))
		}
		if !found {
			id = name
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// notionViewGoneOptions are the options that are gone and a view still
// filters by, which it reads back by the names they had.
func notionViewGoneOptions(rawConfig string) []notionViewOption {
	_, gone := databaseOptionsAndGone(json.RawMessage(rawConfig))
	options := make([]notionViewOption, 0, len(gone))
	for _, option := range gone {
		options = append(options, notionViewOption(option))
	}
	return options
}

// officialOptionValues are the options a stored filter names, by name: an
// option's or a status group's ID by its name, anything else as stored.
func (property notionViewProperty) officialOptionValues(value any) any {
	if property.Options == nil && property.RolledOptions == nil && property.RolledGroups == nil {
		return value
	}
	if property.Options == nil {
		// A rollup's values over a select read by the options' names.
		property.Options = property.RolledOptions
	}
	name := func(item any) any {
		id, isName := item.(string)
		if alone, marked := strings.CutSuffix(id, notionViewNameAlone); isName && marked {
			return alone
		}
		for _, list := range [][]notionViewOption{property.Options, property.Groups, property.Gone} {
			for _, option := range list {
				if option.ID == id {
					return option.Name
				}
			}
		}
		return item
	}
	if values, listed := value.([]any); listed {
		named := make([]any, len(values))
		for index, item := range values {
			named[index] = name(item)
		}
		return named
	}
	return name(value)
}

// namesOptions is whether each option a stored filter names is one the
// property names here.
func (property notionViewProperty) namesOptions(value any) bool {
	values, listed := value.([]any)
	if !listed {
		values = []any{value}
	}
	for _, item := range values {
		id, _ := item.(string)
		if !slices.ContainsFunc(slices.Concat(property.Options, property.Groups, property.RolledOptions, property.RolledGroups),
			func(option notionViewOption) bool { return option.ID == id }) {
			return false
		}
	}
	return true
}

func notionViewOptionNamed(options []notionViewOption, name string) (string, bool) {
	for _, option := range options {
		if option.Name == name {
			return option.ID, true
		}
	}
	return "", false
}

// notionViewUnnamedCondition is a rule whose condition Notion's API has no
// words for, a range of days or a span from today ("오늘 기준 지난 1주") set
// on the screen: a view's filter and quick filters read without it, the rule
// still counting among its group's rules, as Notion's (seen 2026-11-11).
type notionViewUnnamedCondition struct{}

// notionViewRolledType is the official type of the property a rollup rolls
// up, when it shows the related values themselves or counts them per group,
// with that property's ID, options and a status's groups; "" for any other, and
// for one over a rollup, whose values Leafen can't compare one by one.
func notionViewRolledType(app core.App, nativeType, rawConfig string) (string, string, []notionViewOption, []notionViewOption) {
	if nativeType != graphValueTypeRollup {
		return "", "", nil, nil
	}
	config, err := decodeDatabaseComputedConfig(rawConfig)
	if err != nil || !databaseRollupKeepsLeaves(config.rollupCalculation()) {
		return "", "", nil, nil
	}
	_, targetID, _ := config.rollupFields()
	target := struct {
		Type   string `db:"type"`
		Config string `db:"config"`
	}{}
	if targetID == "" || app.DB().NewQuery(`SELECT [[type]], [[config]] FROM {{leafen_database_properties}} WHERE [[id]] = {:id} LIMIT 1`). // dropped read: a label only; unread, the view's own type is told
																		Bind(dbx.Params{"id": targetID}).One(&target) != nil {
		return "", "", nil, nil
	}
	targetType := normalizeNotionDatabaseRowPagePropertyType(target.Type)
	if targetType == graphValueTypeRollup {
		return "", "", nil, nil
	}
	options, groups := notionViewPropertyOptions(targetType, target.Config)
	return notionDatabaseRowPageOfficialPropertyType(targetType), targetID, options, groups
}
