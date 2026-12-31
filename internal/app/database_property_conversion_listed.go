package app

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A property the Notion-compatible API makes a select or multi-select from
// another type has the options its request lists and no others, whatever
// the type it had: none carried over from the old type or
// made from its values, so {"select":{}} has none. Only a select made a
// multi-select, or a multi-select a select, by its type alone keeps its
// options as they are, IDs and colors too (notionDataSourceOptionsCarried).
// Each cell keeps the listed options it holds, by ID, or that its value names,
// in any case: a text by its comma-separated parts
// ("Z, b, A" takes B with A and B listed), a multi-select by its options'
// names, a number, checkbox or URL by what it shows; a select takes the first
// so named. A date and people name none. A change back to a type the property had
// reads the values it had then by the same rule (a multi-select made a
// select and a multi-select again with A and c listed has A and c on the
// rows that had A and C).

// databasePropertyConversionListsOptions tells the types the API makes with
// just the options listed.
func databasePropertyConversionListsOptions(valueType string) bool {
	return valueType == graphValueTypeSelect || valueType == graphValueTypeMultiSelect
}

// notionDataSourceOptionsCarried tells a select made a multi-select, or the
// other way around, by a request that lists no options (raw): it asks for
// none to go, so the column's stay.
func notionDataSourceOptionsCarried(from, to string, raw json.RawMessage) bool {
	return databasePropertyConversionListsOptions(from) && databasePropertyConversionListsOptions(to) &&
		!notionDataSourceOptionsNamed(raw)
}

// newDatabasePropertyListedConversion prepares a conversion to a select or
// multi-select whose options are just those targetConfig lists.
func newDatabasePropertyListedConversion(
	from, to string, sourceConfig, targetConfig map[string]any, names databasePropertyConversionNames,
) (*databasePropertyConversion, error) {
	conversion, err := newDatabasePropertyConversion(from, to, sourceConfig, nil, names)
	if err != nil {
		return nil, err
	}
	options := databasePropertyConversionOptions(targetConfig)
	conversion.listed, conversion.made = true, newDatabasePropertyConversionOptionSet(options)
	conversion.listedIDs, conversion.listedByName = map[string]bool{}, map[string]string{}
	for _, option := range options {
		id, _ := option["id"].(string)
		name, _ := option["name"].(string)
		if id == "" || name == "" {
			continue
		}
		conversion.listedIDs[id] = true
		if folded := strings.ToLower(name); conversion.listedByName[folded] == "" {
			conversion.listedByName[folded] = id
		}
	}
	return conversion, nil
}

// listedValue is a cell's value as the listed options read it, nil when it
// names none of them.
func (conversion *databasePropertyConversion) listedValue(raw json.RawMessage) (json.RawMessage, error) {
	// An option's name is read whole, a comma of an older one too
	// (database_option_names.go); a text by its comma pieces.
	ids, seen := []string{}, map[string]bool{}
	take := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	byName := func(name string) {
		take(conversion.listedByName[strings.ToLower(strings.TrimSpace(name))])
	}
	if _, options := databasePropertyConversionOptionTypes[conversion.from]; options {
		held := []string{}
		if conversion.from != graphValueTypeMultiSelect {
			held = append(held, "")
			if json.Unmarshal(raw, &held[0]) != nil {
				return nil, errNotionDatabaseRowPageProjectionInvalid
			}
		} else if json.Unmarshal(raw, &held) != nil {
			return nil, errNotionDatabaseRowPageProjectionInvalid
		}
		// An option listed with the ID it has is that one, though another is
		// named as it in another case.
		for _, id := range held {
			if conversion.listedIDs[id] {
				take(id)
			} else {
				byName(conversion.sourceOptions[id])
			}
		}
	} else {
		text, err := conversion.sourceText(raw)
		if err != nil {
			return nil, err
		}
		for _, part := range strings.Split(text, ",") {
			byName(part)
		}
	}
	switch {
	case len(ids) == 0:
		return nil, nil
	case conversion.to == graphValueTypeMultiSelect:
		return json.Marshal(ids)
	default:
		return json.Marshal(ids[0])
	}
}

// databasePropertyConversionRulesFor are a recorded conversion's rules.
func databasePropertyConversionRulesFor(
	listed bool, from, to string, sourceConfig, targetConfig map[string]any, names databasePropertyConversionNames,
) (*databasePropertyConversion, error) {
	if listed {
		return newDatabasePropertyListedConversion(from, to, sourceConfig, targetConfig, names)
	}
	return newDatabasePropertyConversion(from, to, sourceConfig, targetConfig, names)
}

// notionDataSourceLendOptionIDs gives each listed option of a select or
// multi-select made from a type with options the ID of the option named
// alike, in any case: the cells that hold that one keep holding it, and it
// isn't one the request leaves out (database_option_removal.go).
func notionDataSourceLendOptionIDs(config map[string]any, former []map[string]any) {
	options, _ := config["options"].([]map[string]any)
	lent := map[string]bool{}
	for _, option := range options {
		name, _ := option["name"].(string)
		if earlier := notionStatusOptionNamed(former, name, lent); earlier != nil {
			id, _ := earlier["id"].(string)
			option["id"], lent[id] = id, true
		}
	}
}

// databasePropertyFormerStatusOptions are the options a property had when it
// was last a status, which a status the API makes of it again lends its IDs
// to by name, giving the rows their status back (a status made a select
// with no options and a status again has Done and In progress on the rows
// that had them).
func databasePropertyFormerStatusOptions(app core.App, propertyID string) []map[string]any {
	encoded := ""
	if app.DB().NewQuery(`SELECT [[from_config]] FROM {{leafen_database_property_conversions}}
		WHERE [[property_id]]={:propertyId} AND [[from_type]]={:status}
		ORDER BY [[created_at]] DESC,[[id]] DESC LIMIT 1`,
	).Bind(dbx.Params{"propertyId": propertyID, "status": graphValueTypeStatus}).Row(&encoded) != nil {
		return nil
	}
	config := map[string]any{}
	if json.Unmarshal([]byte(encoded), &config) != nil {
		return nil
	}
	return databasePropertyConversionOptions(config)
}

// markDatabasePropertyConversionListed records that a conversion's options are
// those listed.
func markDatabasePropertyConversionListed(app core.App, id string) error {
	result, err := app.DB().NewQuery(`UPDATE {{leafen_database_property_conversions}} SET [[listed_options]]=1
		WHERE [[id]]={:id}`).Bind(dbx.Params{"id": id}).Execute()
	return requireDatabaseMutationJobUpdate(result, err)
}
