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

// HandleFunc registers a route.
func (made *routes) HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request)) {
	made.patterns = append(made.patterns, pattern)
	made.ServeMux.HandleFunc(pattern, handler)
}

// Routes are the patterns of every route the API answers, as its mux takes them.
func (api *API) Routes() []string { return slices.Clone(api.mux.patterns) }
