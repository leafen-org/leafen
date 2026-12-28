package app

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
)

// A database query that names its filter, sort or search otherwise than the
// query reads it is refused with the names it reads, whoever asks and however
// large it is: read without them it asks for every row, and answered so it
// looks as though every row had met the filter (2026-12-27: an app wrote a
// filter group's conditions under "conditions"). What a filter group, a
// condition and a sort hold is only theirs, so any other name in one is
// refused, but for what a view's own filter has beside them, sent as it was
// read (databaseQueryKeptBeside). Beside the three a query may carry what it
// doesn't read, unless it is plainly meant for what it does (misnamedField).
// A name held empty asks nothing, wherever it is (namesAsked).

// databaseQueryReads are the names a query and its parts read, by the record
// each is read into.
var databaseQueryReads = struct{ query, group, filter, sort []string }{
	query: jsonNamesOf(databaseQueryRequest{}), group: jsonNamesOf(databaseQueryFilterGroup{}),
	filter: jsonNamesOf(databaseQueryFilter{}), sort: jsonNamesOf(databaseQuerySort{}),
}

// databaseQueryKeptBeside are what a view keeps in its conditions for the
// screens alone (ViewFilter, web/src/lib/modelTypes/views.ts), and the id a
// program gives each of its own: none of them asks anything of a query.
var databaseQueryKeptBeside = []string{"id", "locked", "multiSource"}

func jsonNamesOf(record any) []string {
	names := []string{}
	for field := range reflect.TypeOf(record).Fields() {
		if name, _, _ := strings.Cut(field.Tag.Get("json"), ","); name != "" && name != "-" {
			names = append(names, name)
		}
	}
	return names
}

// databaseQueryNamesProblem is what a query's body names that the query
// doesn't read, or "" — for a body that is no JSON object too, which its own
// reading refuses.
func databaseQueryNamesProblem(body []byte) string {
	query := map[string]any{}
	if json.Unmarshal(body, &query) != nil {
		return ""
	}
	asked := namesAsked(query)
	given := func(read string) bool {
		return slices.ContainsFunc(asked, func(name string) bool { return strings.EqualFold(name, read) })
	}
	for _, name := range asked {
		if !jsonNameRead(name, databaseQueryReads.query) && misnamedField(name, databaseQueryReads.query, given) != "" {
			return databaseQueryNameUnread(name, "a query", databaseQueryReads.query)
		}
	}
	problem := ""
	databaseQueryPartsOf("", query, false, func(prefix string, reads []string, part map[string]any) {
		for _, name := range namesAsked(part) {
			if problem == "" && !jsonNameRead(name, reads) && !jsonNameRead(name, databaseQueryKeptBeside) {
				problem = databaseQueryNameUnread(prefix+name, "it", reads)
			}
		}
	})
	return problem
}

func databaseQueryNameUnread(name, reader string, reads []string) string {
	return fmt.Sprintf("%.200s is a name no database query reads: %s takes %s", name, reader, strings.Join(reads, ", "))
}

func jsonNameRead(name string, reads []string) bool {
	return slices.ContainsFunc(reads, func(read string) bool { return strings.EqualFold(name, read) })
}

// databaseQueryPartsOf shows each filter group, condition and sort of a
// query, or of a view's settings, with the place it is at and the names it
// reads. A nested group is looked into as deep as a query may nest them. A
// view is narrowed by two lists more, which no query reads: its conditions
// from before it had a group, and its quick filters, each a condition or a
// group (databaseViewQueryTerms).
func databaseQueryPartsOf(prefix string, held map[string]any, ofView bool, show func(prefix string, reads []string, part map[string]any)) {
	each := func(place string, value any, visit func(string, map[string]any)) {
		entries, _ := value.([]any)
		for _, entry := range entries {
			if object, isObject := entry.(map[string]any); isObject {
				visit(place+"[].", object)
			}
		}
	}
	condition := func(place string, filter map[string]any) { show(place, databaseQueryReads.filter, filter) }
	var group func(place string, object map[string]any, depth int)
	group = func(place string, object map[string]any, depth int) {
		show(place, databaseQueryReads.group, object)
		if depth > maxDatabaseQueryFilterDepth {
			return
		}
		for _, name := range slices.Sorted(maps.Keys(object)) {
			value := object[name]
			switch {
			case strings.EqualFold(name, "filters"):
				each(place+name, value, condition)
			case strings.EqualFold(name, "groups"):
				each(place+name, value, func(place string, nested map[string]any) { group(place, nested, depth+1) })
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(held)) {
		value := held[name]
		switch {
		case strings.EqualFold(name, "filterGroup"):
			if object, isObject := value.(map[string]any); isObject {
				group(prefix+name+".", object, 0)
			}
		case ofView && name == "filters":
			each(prefix+name, value, condition)
		case ofView && name == "quickFilters":
			each(prefix+name, value, func(place string, term map[string]any) {
				if term["conjunction"] != nil || term["filters"] != nil || term["conditions"] != nil {
					group(place, term, 0)
				} else {
					condition(place, term)
				}
			})
		case strings.EqualFold(name, "sorts"):
			each(prefix+name, value, func(place string, sort map[string]any) { show(place, databaseQueryReads.sort, sort) })
		}
	}
}
