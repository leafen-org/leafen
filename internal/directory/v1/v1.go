// Package v1 answers the family's directory (internal/directory) over HTTP,
// in the shape of Google's Admin SDK Directory API v1 — the organization
// (customers) and the domains its people are at (domains), its
// organizational units (orgunits), people (users) and
// groups (groups, members) — with its settings as Cloud Identity's policies
// and, beside Google's, the mail domains it allowlists and the custom
// directories its units find people by. The admin console's
// screens, the services' agent tools and an administrator's own programs
// call it; where it answers is the service's that mounts it to say (Roots).
//
// The server's administrator, who is every organization's top
// administrator, reads and changes all of it, signed in or by a key they
// made. Anyone else is refused, as Google's admin APIs refuse them, and so
// is an app on the server (Identity.App), whoever uses it: the
// organization is Drive and Office's alone, and an app that needs one keeps
// its own.
package v1

import (
	"context"
	"net/http"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/directory"
)

// Roots are the addresses the directory answers at.
type Roots struct {
	// Directory is what the Directory API's paths come after, ending in a
	// slash; Policies, Domains, Custom and Services are the whole path of the
	// settings, of the allowlisted domains, of the custom directories and of
	// the target audiences (Audiences);
	// Reports is what the Reports API's paths come after, ending in a slash,
	// Overview is that of its counts, Priorities of the order of the groups a
	// setting is set on, and Effective of what one person goes by.
	Directory, Reports, Policies, Domains, Custom, Audiences, Overview, Priorities, Effective string
}

// Hold says whether a path is the directory's to answer.
func (roots Roots) Hold(path string) bool {
	for _, whole := range []string{roots.Policies, roots.Domains, roots.Custom, roots.Audiences, roots.Overview, roots.Priorities, roots.Effective} {
		if path == whole {
			return true
		}
	}
	for _, under := range []string{roots.Directory, roots.Reports, roots.Policies + "/", roots.Custom + "/", roots.Audiences + "/"} {
		if strings.HasPrefix(path, under) {
			return true
		}
	}
	return false
}

// API answers the directory's API.
type API struct {
	directory *directory.Directory
	checks    account.Checks
	mux       *http.ServeMux
	overview  countedOverview
}

// New makes the API on a directory, given the server's checks about a
// person, answering at roots.
func New(shared *directory.Directory, checks account.Checks, roots Roots) *API {
	api := &API{directory: shared, checks: checks, mux: http.NewServeMux()}
	handle := func(method, path string, answer http.HandlerFunc) {
		api.mux.HandleFunc(method+" "+path, api.administered(answer))
	}
	units := roots.Directory + "customer/{customer}/orgunits"
	handle("GET", roots.Directory+"customers/{customer}", api.getCustomer)
	handle("GET", roots.Directory+"customer/{customer}/domains", api.listOwnDomains)
	handle("GET", units, api.listUnits)
	handle("GET", units+"/{path...}", api.getUnit)
	handle("GET", roots.Directory+"users", api.listUsers)
	handle("GET", roots.Directory+"users/{userKey}", api.getUser)
	handle("GET", roots.Directory+"groups", api.listGroups)
	handle("GET", roots.Directory+"groups/{groupKey}", api.getGroup)
	handle("GET", roots.Directory+"groups/{groupKey}/members", api.listMembers)
	handle("GET", roots.Directory+"groups/{groupKey}/members/{memberKey}", api.getMember)
	handle("GET", roots.Directory+"groups/{groupKey}/hasMember/{memberKey}", api.hasMember)
	handle("PATCH", roots.Directory+"customers/{customer}", api.patchCustomer)
	handle("PUT", roots.Directory+"customers/{customer}", api.patchCustomer)
	handle("POST", units, api.insertUnit)
	handle("PATCH", units+"/{path...}", api.patchUnit)
	handle("PUT", units+"/{path...}", api.patchUnit)
	handle("DELETE", units+"/{path...}", api.deleteUnit)
	handle("PATCH", roots.Directory+"users/{userKey}", api.patchUser)
	handle("PUT", roots.Directory+"users/{userKey}", api.patchUser)
	handle("PATCH", roots.Directory+"groups/{groupKey}", api.patchGroup)
	for _, method := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		handle(method, roots.Directory+"groups", api.groupsElsewhere)
		handle(method, roots.Directory+"groups/{rest...}", api.groupsElsewhere)
	}
	handle("GET", roots.Policies, api.listPolicies)
	handle("POST", roots.Policies, api.setPolicy)
	handle("DELETE", roots.Policies+"/{name}", api.deletePolicy)
	handle("PUT", roots.Priorities, api.putPriorities)
	handle("GET", roots.Effective, api.getEffective)
	handle("GET", roots.Domains, api.getDomains)
	handle("PUT", roots.Domains, api.putDomains)
	handle("GET", roots.Reports+"users/{userKey}/applications/{application}", api.listActivities)
	handle("GET", roots.Overview, api.getOverview)
	handle("GET", roots.Custom, api.listCustom)
	handle("POST", roots.Custom, api.putCustom)
	handle("PUT", roots.Custom+"/{id}", api.putCustom)
	handle("DELETE", roots.Custom+"/{id}", api.deleteCustom)
	handle("GET", roots.Audiences, api.listAudiences)
	handle("GET", roots.Audiences+"/{id}", api.getAudience)
	handle("POST", roots.Audiences, api.putAudience)
	handle("PUT", roots.Audiences+"/{id}", api.putAudience)
	handle("DELETE", roots.Audiences+"/{id}", api.deleteAudience)
	notFound := func(response http.ResponseWriter, _ *http.Request) {
		writeError(response, http.StatusNotFound, "notFound", "Not Found")
	}
	for _, path := range []string{roots.Directory, roots.Reports, roots.Policies, roots.Policies + "/", roots.Domains, roots.Custom, roots.Custom + "/",
		roots.Audiences, roots.Audiences + "/", roots.Overview, roots.Priorities, roots.Effective} {
		api.mux.HandleFunc(path, notFound)
	}
	return api
}

// ServeHTTP answers a request under its roots.
func (api *API) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	api.mux.ServeHTTP(response, request)
}

// administered runs a method for the server's administrator only, never for
// an app's request, whoever it acts for.
func (api *API) administered(answer http.HandlerFunc) http.HandlerFunc {
	return func(response http.ResponseWriter, request *http.Request) {
		if identity, _ := account.FromRequest(request); identity.App.ID != "" {
			writeError(response, http.StatusForbidden, "insufficientPermissions", "Request had insufficient authentication scopes.")
			return
		}
		api.administrator(response, request, answer)
	}
}

func (api *API) administrator(response http.ResponseWriter, request *http.Request, answer http.HandlerFunc) {
	person, ok := account.FromRequest(request)
	if !ok {
		writeError(response, http.StatusUnauthorized, "required", "Request is missing required authentication credential.")
		return
	}
	allowed, err := api.administers(request.Context(), person.UserID)
	if err != nil {
		writeBackendError(response)
		return
	}
	if !allowed {
		writeError(response, http.StatusForbidden, "forbidden", "Not Authorized to access this resource/api")
		return
	}
	answer(response, request)
}

// administers says whether a person is the server's administrator, whose
// account may act.
func (api *API) administers(ctx context.Context, userID string) (bool, error) {
	if api.checks.Administrator == nil {
		return false, nil
	}
	if api.checks.MayAct != nil {
		if may, err := api.checks.MayAct(ctx, userID); err != nil || !may {
			return false, err
		}
	}
	return api.checks.Administrator(ctx, userID)
}
