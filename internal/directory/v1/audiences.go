package v1

import (
	"context"
	"net/http"
	"slices"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/directory"
)

// Target audiences are Leafen's here beside Google's, whose API has none:
// an ID, a name, what it is for, the domain a permission names it by, and
// its members, people of the server and company groups.

func (api *API) audienceResource(ctx context.Context, audience directory.TargetAudience) (map[string]any, error) {
	organization, err := api.directory.Organization(ctx)
	if err != nil {
		return nil, err
	}
	members, name := len(audience.Users)+len(audience.Groups), audience.Name
	if audience.ID == directory.Everyone {
		counted, err := api.count(ctx)
		if err != nil {
			return nil, err
		}
		// The whole organization's is called what the organization is.
		person, _ := account.FromContext(ctx)
		if name, err = api.directory.OrganizationName(ctx, person.UserID); err != nil {
			return nil, err
		}
		members = counted.Users
	}
	return map[string]any{"id": audience.ID, "name": name, "description": audience.Description, "domain": audience.Domain(organization.ID),
		"everyone": audience.ID == directory.Everyone, "directMembersCount": members}, nil
}

func (api *API) listAudiences(response http.ResponseWriter, request *http.Request) {
	all, err := api.directory.Audiences(request.Context())
	if err != nil {
		writeBackendError(response)
		return
	}
	listed := []map[string]any{}
	for _, audience := range all {
		resource, err := api.audienceResource(request.Context(), audience)
		if err != nil {
			writeBackendError(response)
			return
		}
		listed = append(listed, resource)
	}
	writeJSON(response, http.StatusOK, map[string]any{"targetAudiences": listed})
}

// getAudience answers one target audience with its members, groups first:
// those the server still has.
func (api *API) getAudience(response http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	all, err := api.directory.Audiences(ctx)
	if err != nil {
		writeBackendError(response)
		return
	}
	at := slices.IndexFunc(all, func(audience directory.TargetAudience) bool { return audience.ID == request.PathValue("id") })
	if at < 0 {
		writeRefusal(response, directory.ErrNoAudience)
		return
	}
	api.writeAudience(response, ctx, all[at])
}

func (api *API) writeAudience(response http.ResponseWriter, ctx context.Context, audience directory.TargetAudience) {
	resource, err := api.audienceResource(ctx, audience)
	if err != nil {
		writeBackendError(response)
		return
	}
	members := []map[string]any{}
	groups, err := api.groups(ctx)
	if err != nil {
		writeBackendError(response)
		return
	}
	for _, group := range groups {
		if slices.Contains(audience.Groups, group.ID) {
			members = append(members, map[string]any{"type": "GROUP", "id": group.ID, "name": group.Name})
		}
	}
	for ids := range slices.Chunk(audience.Users, account.MostAccounts) {
		people, err := api.accounts(ctx, account.AccountsWanted{IDs: ids, Most: len(ids)})
		if err != nil {
			writeBackendError(response)
			return
		}
		for _, person := range people {
			members = append(members, map[string]any{"type": "USER", "id": person.UserID, "name": person.Name, "email": person.Email})
		}
	}
	resource["members"] = members
	writeJSON(response, http.StatusOK, resource)
}

// putAudience makes a target audience, or writes the whole of one: its
// people by their IDs or addresses, its groups by their IDs.
func (api *API) putAudience(response http.ResponseWriter, request *http.Request) {
	var wanted struct {
		Name        string   `json:"name"`
		Description string   `json:"description"`
		UserKeys    []string `json:"userKeys"`
		GroupIDs    []string `json:"groupIds"`
	}
	if !readJSON(response, request, &wanted) {
		return
	}
	ctx := request.Context()
	audience := directory.TargetAudience{ID: request.PathValue("id"), Name: wanted.Name, Description: wanted.Description, Groups: wanted.GroupIDs}
	groups, err := api.groups(ctx)
	if err != nil {
		writeBackendError(response)
		return
	}
	for _, id := range wanted.GroupIDs {
		if !slices.ContainsFunc(groups, func(group account.CompanyGroup) bool { return group.ID == id }) {
			writeInvalid(response, "Not one of the server's company groups: "+id)
			return
		}
	}
	for _, key := range wanted.UserKeys {
		person, err := api.person(ctx, key)
		if err != nil {
			writePersonRefusal(response, err)
			return
		}
		audience.Users = append(audience.Users, person.UserID)
	}
	kept, err := api.directory.PutAudience(ctx, audience)
	if err != nil {
		writeRefusal(response, err)
		return
	}
	api.writeAudience(response, ctx, kept)
}

func (api *API) deleteAudience(response http.ResponseWriter, request *http.Request) {
	if err := api.directory.RemoveAudience(request.Context(), request.PathValue("id")); err != nil {
		writeRefusal(response, err)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}
