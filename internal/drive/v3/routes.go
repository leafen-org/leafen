package v3

import (
	"net/http"
	"slices"
)

// routes is the API's mux, which also says what it answers.
type routes struct {
	http.ServeMux
	patterns []string
}

// HandleFunc registers a route, whose requests carry what it is to an
// installed app's place (place_routes.go).
func (made *routes) HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request)) {
	made.patterns = append(made.patterns, pattern)
	made.ServeMux.HandleFunc(pattern, onPlaceRoute(pattern, handler))
}

// Routes are the patterns of every route the API answers, as its mux takes them.
func (api *API) Routes() []string { return slices.Clone(api.mux.patterns) }

// answered runs a method, with the drive's upkeep before it where that is due
// and what follows a change after it.
func (api *API) answered(method func(http.ResponseWriter, *http.Request, member), response http.ResponseWriter, request *http.Request, person member) {
	api.tendIfDue()
	method(response, request, person)
	if request.Method != http.MethodGet {
		api.indexSoon()
	}
}
