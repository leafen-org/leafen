package app

import (
	"bytes"
	"maps"
	"net/http"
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

// apiNamesLookedKey keeps that a request's body was looked through already.
const apiNamesLookedKey = "leafenAPINamesLooked"

func apiNamesLookedThrough(event *core.RequestEvent) bool {
	looked, _ := event.Get(apiNamesLookedKey).(bool)
	return looked
}

// apiMisnamedFields are the names an app's request sent for others its
// operation reads, told before its person is asked about it: in what was
// read of its body to check its key, or in a short one. Any other body is
// looked through once its operation's limit is on it
// (api_agent_unknown_fields.go), its person asked nothing by then.
func apiMisnamedFields(event *core.RequestEvent, read []byte) []apiErrorField {
	input, known := apiOperationInputOf(event.Request)
	if !known {
		return nil
	}
	names := newAPIUnreadNames(input, false)
	names.query(event.Request)
	if short, held := apiShortBody(event); held {
		read = short
	}
	if apiBodyHoldsNames(event.Request) && len(read) > 0 {
		event.Set(apiNamesLookedKey, names.body(bytes.NewReader(read)))
	}
	return names.fields()
}

// query looks through the names of a request's query.
func (names *apiUnreadNames) query(request *http.Request) {
	if len(names.input.Query) == 0 || request.URL.RawQuery == "" {
		return
	}
	sent := request.URL.Query()
	names.note("?", apiInputNames(names.input.Query), slices.DeleteFunc(slices.Sorted(maps.Keys(sent)), func(name string) bool {
		return apiErrorQueryKept(name) || strings.Join(sent[name], "") == ""
	}), true)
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
