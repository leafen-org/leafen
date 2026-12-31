package app

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A view's filter names an option by its ID, and an option may go: deleted,
// or left behind as the property became a status with options of its own. The
// property keeps the names of those its views, buttons and automations still
// name (goneOptions), so a filter goes on saying what it was set to, not an
// ID no one can read, and takes the option of that name once there is one
// again.
//
// Till then a view's rule on a select or a multi-select that names one isn't
// there: the view shows what its other rules leave, as with a rule still
// without a value. A status's goes on filtering, and shows none. A rule asked
// for beside a view, as a button's or an automation's step asks, finds no
// page by it: without the rule it would take in every page.

const databaseGoneOptionsKey = "goneOptions"

// databaseOptionsPartlyKey marks, in the settings as someone who sees only
// some of the options reads them, that there may be others: a filter's option
// they don't find isn't gone.
const databaseOptionsPartlyKey = "optionsPartly"

// databaseGoneOptionsMax bounds the names one property keeps.
const databaseGoneOptionsMax = 100

type databaseGoneOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func databaseOptionsAndGone(raw json.RawMessage) (options, gone []databaseGoneOption) {
	config := struct {
		Options []databaseGoneOption `json:"options"`
		Gone    []databaseGoneOption `json:"goneOptions"`
	}{}
	if json.Unmarshal(raw, &config) != nil {
		return nil, nil
	}
	return config.Options, config.Gone
}

// databaseOptionsGoneKept is a property's next settings with the options
// they lose that a filter still names, whatever the change says of them. Settings that lose none stay as they are written.
func databaseOptionsGoneKept(app core.App, property *graphProperty, stored json.RawMessage) (json.RawMessage, error) {
	options, _ := databaseOptionsAndGone(property.Config)
	had, gone := databaseOptionsAndGone(stored)
	left := []databaseGoneOption{}
	for _, option := range append(had, gone...) {
		same := func(one databaseGoneOption) bool { return one.ID == option.ID }
		if option.ID != "" && option.Name != "" && !slices.ContainsFunc(options, same) && !slices.ContainsFunc(left, same) {
			left = append(left, option)
		}
	}
	if len(left) == 0 && !strings.Contains(string(property.Config), `"`+databaseGoneOptionsKey+`"`) && !strings.Contains(string(property.Config), `"`+databaseOptionsPartlyKey+`"`) {
		return property.Config, nil
	}
	left, err := databaseOptionsFilteredBy(app, property, left)
	if err != nil {
		return nil, err
	}
	config := map[string]any{}
	if len(property.Config) > 0 && json.Unmarshal(property.Config, &config) != nil {
		return property.Config, nil
	}
	delete(config, databaseOptionsPartlyKey)
	if delete(config, databaseGoneOptionsKey); len(left) > 0 {
		config[databaseGoneOptionsKey] = left[:min(len(left), databaseGoneOptionsMax)]
	}
	return json.Marshal(config)
}

// nameOptionsLeft gives a property whose type an older server changed the
// names of the options it lost then that views still filter by.
func (p *pocketBaseYgoPersistence) nameOptionsLeft(ctx context.Context, conversion storedDatabasePropertyConversion) error {
	named := func(app core.App) ([]graphOperation, error) {
		if _, options := databasePropertyConversionOptionTypes[conversion.FromType]; !options {
			return nil, nil
		}
		stored := struct {
			Name     string `db:"name"`
			Position string `db:"position"`
			Type     string `db:"type"`
			Config   string `db:"config"`
		}{}
		if found, err := queryOne(app.DB().Select("name", "position", "type", "config").From("leafen_database_properties").
			Where(dbx.HashExp{"id": conversion.PropertyID, "type": conversion.ToType}).Build(), &stored); err != nil || !found {
			return nil, err
		}
		if _, options := databasePropertyConversionOptionTypes[stored.Type]; !options {
			return nil, nil
		}
		had, _ := databaseOptionsAndGone(json.RawMessage(conversion.FromConfig))
		_, gone := databaseOptionsAndGone(json.RawMessage(stored.Config))
		known, err := json.Marshal(map[string]any{"options": had, databaseGoneOptionsKey: gone})
		if err != nil {
			return nil, err
		}
		property := graphProperty{ID: conversion.PropertyID, DataSourceID: conversion.DataSourceID, Type: stored.Type, Name: stored.Name, Position: stored.Position, Config: json.RawMessage(stored.Config)}
		if property.Config, err = databaseOptionsGoneKept(app, &property, known); err != nil {
			return nil, err
		}
		if _, now := databaseOptionsAndGone(property.Config); len(now) == len(gone) {
			return nil, nil
		}
		return []graphOperation{{Kind: graphOperationKindUpsertProperty, Property: &property}}, nil
	}
	if operations, err := named(p.app); err != nil || len(operations) == 0 {
		return err
	}
	return p.changeWithType(ctx, conversion, "property-conversion-options:"+conversion.ID, conversion.PageID, named, func(core.App) error { return nil })
}

// databaseOptionsFilteredBy are the options among those given that a view of
// the property's data source names, on whichever page it stands, or a step
// of a button or an automation that names the property.
func databaseOptionsFilteredBy(app core.App, property *graphProperty, options []databaseGoneOption) ([]databaseGoneOption, error) {
	workspaceID := ""
	if len(options) == 0 {
		return nil, nil
	} else if found, err := queryRow(app.DB().Select("workspace_id").From("leafen_data_sources").Where(dbx.HashExp{"id": property.DataSourceID}).Build(), &workspaceID); err != nil || !found {
		return nil, err
	}
	settings := []string{}
	// reads every one: of the workspace alone, by its index, as an option goes; a linked view stands on any page
	if err := app.DB().NewQuery(`SELECT [[config]] FROM {{leafen_database_views}} WHERE [[workspace_id]]={:workspaceId} AND [[data_source_id]]={:dataSourceId}
		UNION ALL SELECT [[trigger_json]] || [[action_json]] FROM {{leafen_database_automation_definitions}}
		WHERE [[workspace_id]]={:workspaceId} AND [[status]]!='deleted' AND instr([[trigger_json]] || [[action_json]], {:propertyId}) > 0`).
		Bind(dbx.Params{"workspaceId": workspaceID, "dataSourceId": property.DataSourceID, "propertyId": property.ID}).Column(&settings); err != nil {
		return nil, err
	}
	buttons, err := loadStepButtons(app, workspaceID, property.ID, "")
	if err != nil {
		return nil, err
	}
	for _, button := range buttons {
		settings = append(settings, button.Content)
	}
	return slices.DeleteFunc(options, func(option databaseGoneOption) bool {
		named, _ := json.Marshal(option.ID)
		return !slices.ContainsFunc(settings, func(config string) bool { return strings.Contains(config, string(named)) })
	}), nil
}

// databaseViewRuleOfGoneOption is whether a view's rule on a select or a
// multi-select compares with an option the property doesn't have, its name
// kept or not: one deleted before names were, or a name a brought-in view
// came with. The rule isn't there till an option has the name.
func databaseViewRuleOfGoneOption(filter databaseQueryFilter, property storedDatabaseQueryProperty) bool {
	if property.Type != graphValueTypeSelect && property.Type != graphValueTypeMultiSelect {
		return false
	}
	switch filter.Operator {
	case "equals", "does_not_equal", "contains", "does_not_contain":
	default:
		return false
	}
	config := databaseQueryParsedPropertyConfig(property)
	there := func(named func(id, name string) bool) bool {
		return databaseQueryOptionTarget(property.Type, config, map[string]struct{}{}, named)
	}
	return slices.ContainsFunc(databaseQueryValueStrings(databaseQueryRawValue(filter.Value)), func(value string) bool {
		if there(func(id, _ string) bool { return id == value }) {
			return false
		}
		if name, gone := config.goneName(value); gone {
			return !there(namedAs(name))
		}
		folded := foldDatabaseNaturalText(value)
		return !there(func(id, name string) bool {
			return folded == foldDatabaseNaturalText(id) || folded == foldDatabaseNaturalText(name)
		})
	})
}

// goneName is the name an option that is gone had.
func (config databaseQueryPropertyConfig) goneName(id string) (string, bool) {
	for _, option := range config.GoneOptions {
		if option.ID == id {
			return option.Name, true
		}
	}
	return "", false
}

// goneOptionNamed is goneName of a property's settings as they were read.
func goneOptionNamed(config map[string]any, id string) (string, bool) {
	for _, raw := range anyList(config[databaseGoneOptionsKey]) {
		if option, _ := raw.(map[string]any); id != "" && mapString(option, "id") == id {
			return mapString(option, "name"), true
		}
	}
	return "", false
}

// namedAs finds an option by its name in any case.
func namedAs(name string) func(id, name string) bool {
	folded := foldDatabaseNaturalText(name)
	return func(_, other string) bool { return folded == foldDatabaseNaturalText(other) }
}

// goneOptionsUnnamed are the options that are gone as someone who doesn't see
// all of a property's options reads them: the names go, and each says the
// option that took its place instead.
func goneOptionsUnnamed(config map[string]any) []any {
	shown := []any{}
	for _, raw := range anyList(config[databaseGoneOptionsKey]) {
		gone, _ := raw.(map[string]any)
		one := map[string]any{"id": mapString(gone, "id")}
		for _, raw := range anyList(config["options"]) {
			if option, _ := raw.(map[string]any); namedAs(mapString(gone, "name"))("", mapString(option, "name")) {
				one["now"] = mapString(option, "id")
				break
			}
		}
		shown = append(shown, one)
	}
	return shown
}
