// Package v1 answers the family's directory (internal/directory) over HTTP,
// in the shape of Google's Admin SDK Directory API v1 — the organization
// (customers) and the domains its people are at (domains), its
// organizational units (orgunits), people (users) and
// groups (groups, members) — with its settings as Cloud Identity's policies
// and, of Leafen's own, the mail domains it allowlists and the custom
// directories its units find people by. The admin console's screens, the
// services' agent tools and an administrator's own programs call it; where it
// answers is the service's that mounts it to say (Roots).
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

// Contracted are the roots the directory's contracts write
// (contracts/directory-*-wire.json), where the drive mounts it.
var Contracted = Roots{
	Directory:  strings.TrimSuffix(customersGetPath, "customers/{customerKey}"),
	Reports:    strings.TrimSuffix(activitiesListPath, "users/{userKey}/applications/{applicationName}"),
	Policies:   policiesListPath,
	Domains:    allowlistedDomainsGetPath,
	Custom:     customDirectoriesListPath,
	Audiences:  targetAudiencesListPath,
	Overview:   overviewGetPath,
	Priorities: groupPrioritiesPutPath,
	Effective:  effectiveSettingsGetPath,
}

// route is a contract's route (its HTTP method and path) under roots: the
// path with the root of Contracted it is under put for the one roots give.
func (roots Roots) route(method, path string) string {
	for _, root := range [][2]string{{Contracted.Directory, roots.Directory}, {Contracted.Reports, roots.Reports},
		{Contracted.Policies, roots.Policies}, {Contracted.Domains, roots.Domains}, {Contracted.Custom, roots.Custom},
		{Contracted.Audiences, roots.Audiences}, {Contracted.Overview, roots.Overview}, {Contracted.Priorities, roots.Priorities},
		{Contracted.Effective, roots.Effective}} {
		if rest, under := strings.CutPrefix(path, root[0]); under {
			return method + " " + root[1] + rest
		}
	}
	panic("directory: a contract's path under no root: " + path)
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
	contracted := func(method, path string, answer http.HandlerFunc) {
		api.mux.HandleFunc(roots.route(method, path), api.administered(answer))
	}
	contracted(customersGetHTTPMethod, customersGetPath, api.getCustomer)
	contracted(domainsListHTTPMethod, domainsListPath, api.listOwnDomains)
	contracted(orgunitsListHTTPMethod, orgunitsListPath, api.listUnits)
	contracted(orgunitsGetHTTPMethod, orgunitsGetPath, api.getUnit)
	contracted(usersListHTTPMethod, usersListPath, api.listUsers)
	contracted(usersGetHTTPMethod, usersGetPath, api.getUser)
	contracted(groupsListHTTPMethod, groupsListPath, api.listGroups)
	contracted(groupsGetHTTPMethod, groupsGetPath, api.getGroup)
	contracted(membersListHTTPMethod, membersListPath, api.listMembers)
	contracted(membersGetHTTPMethod, membersGetPath, api.getMember)
	contracted(membersHasMemberHTTPMethod, membersHasMemberPath, api.hasMember)
	contracted(customersPatchHTTPMethod, customersPatchPath, api.patchCustomer)
	contracted(customersUpdateHTTPMethod, customersUpdatePath, api.patchCustomer)
	contracted(orgunitsInsertHTTPMethod, orgunitsInsertPath, api.insertUnit)
	contracted(orgunitsPatchHTTPMethod, orgunitsPatchPath, api.patchUnit)
	contracted(orgunitsUpdateHTTPMethod, orgunitsUpdatePath, api.patchUnit)
	contracted(orgunitsDeleteHTTPMethod, orgunitsDeletePath, api.deleteUnit)
	contracted(usersPatchHTTPMethod, usersPatchPath, api.patchUser)
	contracted(usersUpdateHTTPMethod, usersUpdatePath, api.patchUser)
	contracted(groupsPatchHTTPMethod, groupsPatchPath, api.patchGroup)
	// A group is made, changed and deleted elsewhere, and its members too
	// (groups.insert, update, delete and members.*): refused, saying where.
	for _, method := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		handle(method, roots.Directory+"groups", api.groupsElsewhere)
		handle(method, roots.Directory+"groups/{rest...}", api.groupsElsewhere)
	}
	contracted(policiesListHTTPMethod, policiesListPath, api.listPolicies)
	contracted(policiesSetHTTPMethod, policiesSetPath, api.setPolicy)
	contracted(policiesDeleteHTTPMethod, policiesDeletePath, api.deletePolicy)
	contracted(groupPrioritiesPutHTTPMethod, groupPrioritiesPutPath, api.putPriorities)
	contracted(effectiveSettingsGetHTTPMethod, effectiveSettingsGetPath, api.getEffective)
	contracted(allowlistedDomainsGetHTTPMethod, allowlistedDomainsGetPath, api.getDomains)
	contracted(allowlistedDomainsPutHTTPMethod, allowlistedDomainsPutPath, api.putDomains)
	contracted(activitiesListHTTPMethod, activitiesListPath, api.listActivities)
	contracted(overviewGetHTTPMethod, overviewGetPath, api.getOverview)
	contracted(customDirectoriesListHTTPMethod, customDirectoriesListPath, api.listCustom)
	contracted(customDirectoriesInsertHTTPMethod, customDirectoriesInsertPath, api.putCustom)
	contracted(customDirectoriesUpdateHTTPMethod, customDirectoriesUpdatePath, api.putCustom)
	contracted(customDirectoriesDeleteHTTPMethod, customDirectoriesDeletePath, api.deleteCustom)
	contracted(targetAudiencesListHTTPMethod, targetAudiencesListPath, api.listAudiences)
	contracted(targetAudiencesGetHTTPMethod, targetAudiencesGetPath, api.getAudience)
	contracted(targetAudiencesInsertHTTPMethod, targetAudiencesInsertPath, api.putAudience)
	contracted(targetAudiencesUpdateHTTPMethod, targetAudiencesUpdatePath, api.putAudience)
	contracted(targetAudiencesDeleteHTTPMethod, targetAudiencesDeletePath, api.deleteAudience)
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
		writeBackendError(response, err)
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
