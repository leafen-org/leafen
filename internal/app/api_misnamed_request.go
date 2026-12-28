package app

import (
	"maps"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What an app sends goes on with the names its operation doesn't read, as it
// always has: it may be someone else's, installed long before, and a name
// that asks nothing harms nothing. One plainly meant for a name the operation
// reads (misnamedField) is refused before anything is done, or asked of a
// person, wherever it is — in the body at any depth, among the query's names,
// in the settings of a view. Until 2026-12-27 such a query answered every row
// of a database, and such a change went further than the app meant.

// apiMisnamedFields are the names a request sent for others its operation
// reads.
func apiMisnamedFields(event *core.RequestEvent) []apiErrorField {
	input, known := apiOperationInputOf(event.Request)
	if !known {
		return nil
	}
	fields := []apiErrorField{}
	note := func(prefix string, reads []string, named []string, exact bool) {
		given := func(read string) bool {
			return slices.ContainsFunc(named, func(name string) bool { return apiNameReadAs(name, read, exact) })
		}
		for _, name := range named {
			if slices.ContainsFunc(reads, func(read string) bool { return apiNameReadAs(name, read, exact) }) || misnamedField(name, reads, given) == "" ||
				len(fields) >= apiErrorFieldsMax || slices.ContainsFunc(fields, func(field apiErrorField) bool { return field.Name == prefix+name }) {
				continue
			}
			allowed := slices.Sorted(slices.Values(reads))
			if len(allowed) > apiErrorFieldsMax {
				allowed = append(allowed[:apiErrorFieldsMax:apiErrorFieldsMax], "…")
			}
			fields = append(fields, apiErrorField{Name: prefix + name, Problem: apiErrorFieldUnknown, Allowed: allowed})
		}
	}
	if len(input.Query) > 0 && event.Request.URL.RawQuery != "" {
		sent := event.Request.URL.Query()
		note("?", apiInputNames(input.Query), slices.DeleteFunc(slices.Sorted(maps.Keys(sent)), func(name string) bool {
			return apiErrorQueryKept(name) || strings.Join(sent[name], "") == ""
		}), true)
	}
	if input.Record == "" || !apiErrorBodyRead(event.Request) {
		return fields
	}
	if body, read := apiErrorRequestBody(event); read {
		apiMisnamedIn(input, input.Record, "", body, note)
	}
	return fields
}

// apiNameReadAs tells whether a name sent is read as another: a body's
// whatever its capitals, as JSON is read into a record, a query's only as it is.
func apiNameReadAs(name, read string, exact bool) bool {
	return name == read || !exact && strings.EqualFold(name, read)
}

func apiInputNames(fields []nativeOperationInputField) []string {
	names := make([]string, 0, len(fields))
	for _, field := range fields {
		names = append(names, field.Name)
	}
	return names
}

// apiMisnamedIn looks through one object read as a record, and what its
// fields hold.
func apiMisnamedIn(input apiOperationInput, record, prefix string, body map[string]any, note func(string, []string, []string, bool)) {
	own := input.Records[record]
	if len(own) == 0 || len(prefix) > apiErrorPathBytes {
		return
	}
	reads := apiInputNames(own)
	if prefix == "" {
		for _, other := range input.Actions {
			reads = append(reads, apiInputNames(input.Records[other])...)
		}
	}
	note(prefix, reads, namesAsked(body), false)
	for _, field := range own {
		value, sent := body[field.Name]
		if !sent {
			continue
		}
		if record == "GraphView" && field.Name == "config" && !strings.HasSuffix(prefix, ".base.") {
			if config, isObject := value.(map[string]any); isObject {
				apiMisnamedInView(prefix+"config.", config, note)
			}
			continue
		}
		entries, isMap := strings.CutPrefix(field.Type, "map of ")
		nested := apiInputRecordOf(strings.TrimPrefix(entries, "[]"))
		if _, isRecord := input.Records[nested]; !isRecord {
			continue
		}
		if held, isObject := value.(map[string]any); isMap && isObject {
			for _, key := range slices.Sorted(maps.Keys(held)) {
				apiMisnamedHeld(input, nested, prefix+field.Name+"."+key, held[key], note)
			}
			continue
		}
		apiMisnamedHeld(input, nested, prefix+field.Name, value, note)
	}
}

// apiMisnamedHeld looks through the record or the list of them at a place.
func apiMisnamedHeld(input apiOperationInput, record, place string, value any, note func(string, []string, []string, bool)) {
	switch held := value.(type) {
	case map[string]any:
		apiMisnamedIn(input, record, place+".", held, note)
	case []any:
		for _, entry := range held {
			if object, isObject := entry.(map[string]any); isObject {
				apiMisnamedIn(input, record, place+"[].", object, note)
			}
		}
	}
}

// apiMisnamedInView looks through a view's settings, which its record says
// nothing of: they hold what the screens keep there, so only a name meant for
// what narrows, orders or groups the view is told.
func apiMisnamedInView(prefix string, config map[string]any, note func(string, []string, []string, bool)) {
	names := namesAsked(config)
	filters := func(name string) bool { return name == "filterGroup" || name == "filters" }
	// Either of these filters a view: the group, or the list it was before.
	narrowing := []string{"filterGroup", "filters", "quickFilters", "sorts", "search", "groupBy"}
	if slices.ContainsFunc(names, filters) {
		narrowing = narrowing[2:]
	}
	note(prefix, narrowing, slices.DeleteFunc(names, filters), false)
	databaseQueryPartsOf(prefix, config, true, func(prefix string, reads []string, object map[string]any) {
		note(prefix, reads, namesAsked(object), false)
	})
}
