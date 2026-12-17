package v1

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/account"
)

// Groups (Google's groups and members): the company's groups, which the
// server keeps — its directory sends them over SCIM, or its administrators
// make them under a sign-in connection (account.Checks.CompanyGroups) — read
// here and never changed here but for whether people find them
// (includeInGlobalAddressList). They have no address of their own, so a
// groupKey is a group's ID.

// groupsElsewhere refuses a change to a group, and says where it is made.
func (api *API) groupsElsewhere(response http.ResponseWriter, _ *http.Request) {
	writeError(response, http.StatusBadRequest, "failedPrecondition", "These are the server's company groups, not Drive and Office's own, and aren't changed here: the company's "+
		"directory sends them over SCIM, or a server administrator changes them in Server admin, SSO connections "+
		"(/server/sso), under the connection's company groups.")
}

// groupResource is a group as Google's groups resource, with whether people
// find it, which Google keeps in its Groups Settings API.
func (api *API) groupResource(ctx context.Context, group account.CompanyGroup) (map[string]any, error) {
	hidden, err := api.directory.IsGroupHidden(ctx, group.ID)
	return map[string]any{"kind": "admin#directory#group", "id": group.ID, "etag": `"` + group.ID + `"`, "name": group.Name,
		"description": "", "directMembersCount": strconv.Itoa(group.Members), "adminCreated": true,
		"includeInGlobalAddressList": !hidden}, err
}

// orderOfGroup is where a group goes in the list: by name, then by ID.
func orderOfGroup(group account.CompanyGroup) string {
	return strings.ToLower(group.Name) + " " + group.ID
}

// groups are the company's groups, in order.
func (api *API) groups(ctx context.Context) ([]account.CompanyGroup, error) {
	if api.checks.CompanyGroups == nil {
		return nil, nil
	}
	groups, err := api.checks.CompanyGroups(ctx)
	groups = slices.Clone(groups)
	slices.SortFunc(groups, func(a, b account.CompanyGroup) int { return strings.Compare(orderOfGroup(a), orderOfGroup(b)) })
	return groups, err
}

// groupsOf are the IDs of the groups a person is in.
func (api *API) groupsOf(ctx context.Context, person string) ([]string, error) {
	if api.checks.InCompanyGroups == nil {
		return nil, nil
	}
	return api.checks.InCompanyGroups(ctx, person)
}

// listGroups answers groups.list: the company's groups, those a person is
// in (userKey, or memberKey in query), or those a search finds by name.
func (api *API) listGroups(response http.ResponseWriter, request *http.Request) {
	ctx, query := request.Context(), request.URL.Query()
	size, after, ok := pageOf(response, request, 200, 200)
	if !ok {
		return
	}
	clauses, err := clausesOf(query.Get("query"))
	if err != nil {
		writeInvalid(response, err.Error())
		return
	}
	if key := query.Get("userKey"); key != "" {
		clauses = append(clauses, clause{field: "memberkey", value: key, whole: true})
	}
	groups, err := api.groups(ctx)
	if err != nil {
		writeBackendError(response)
		return
	}
	for _, clause := range clauses {
		keep := func(account.CompanyGroup) bool { return false }
		switch clause.field {
		case "", "name":
			keep = func(group account.CompanyGroup) bool { return clause.meets(group.Name) }
		case "email":
			// They have none.
		case "memberkey":
			person, err := api.person(ctx, clause.value)
			if err != nil {
				writePersonRefusal(response, err)
				return
			}
			in, err := api.groupsOf(ctx, person.UserID)
			if err != nil {
				writeBackendError(response)
				return
			}
			keep = func(group account.CompanyGroup) bool { return slices.Contains(in, group.ID) }
		default:
			writeInvalid(response, errQuery.Error())
			return
		}
		groups = slices.DeleteFunc(groups, func(group account.CompanyGroup) bool { return !keep(group) })
	}
	groups, next := turn(size, after, groups, orderOfGroup)
	listed := []map[string]any{}
	for _, group := range groups {
		resource, err := api.groupResource(ctx, group)
		if err != nil {
			writeBackendError(response)
			return
		}
		listed = append(listed, resource)
	}
	answer := map[string]any{"kind": "admin#directory#groups", "groups": listed}
	if next != "" {
		answer["nextPageToken"] = next
	}
	writeJSON(response, http.StatusOK, answer)
}

// group is the group a request's {groupKey} names.
func (api *API) group(response http.ResponseWriter, request *http.Request) (account.CompanyGroup, bool) {
	groups, err := api.groups(request.Context())
	if err != nil {
		writeBackendError(response)
		return account.CompanyGroup{}, false
	}
	at := slices.IndexFunc(groups, func(group account.CompanyGroup) bool { return group.ID == request.PathValue("groupKey") })
	if at < 0 {
		writeError(response, http.StatusNotFound, "notFound", "Resource Not Found: groupKey")
		return account.CompanyGroup{}, false
	}
	return groups[at], true
}

func (api *API) getGroup(response http.ResponseWriter, request *http.Request) {
	if group, ok := api.group(response, request); ok {
		api.answerGroup(response, request, group)
	}
}

func (api *API) answerGroup(response http.ResponseWriter, request *http.Request, group account.CompanyGroup) {
	resource, err := api.groupResource(request.Context(), group)
	if err != nil {
		writeBackendError(response)
		return
	}
	writeJSON(response, http.StatusOK, resource)
}

// patchGroup hides a group from what people find, or lets it be found;
// anything else of a group is changed elsewhere.
func (api *API) patchGroup(response http.ResponseWriter, request *http.Request) {
	group, ok := api.group(response, request)
	if !ok {
		return
	}
	var wanted map[string]any
	if !readJSON(response, request, &wanted) {
		return
	}
	found, given := wanted["includeInGlobalAddressList"].(bool)
	if !given || len(wanted) != 1 {
		api.groupsElsewhere(response, request)
		return
	}
	if err := api.directory.HideGroup(request.Context(), group.ID, !found); err != nil {
		writeRefusal(response, err)
		return
	}
	api.answerGroup(response, request, group)
}

// memberResource is a person as a member of a group, with their name, which
// Google's has not.
func memberResource(person account.Account) map[string]any {
	status := "ACTIVE"
	if person.Suspended {
		status = "SUSPENDED"
	}
	return map[string]any{"kind": "admin#directory#member", "id": person.UserID, "email": person.Email, "name": person.Name, "role": "MEMBER",
		"type": "USER", "status": status}
}

// listMembers answers members.list. Every member's role is MEMBER: the
// company's groups have no owners or managers.
func (api *API) listMembers(response http.ResponseWriter, request *http.Request) {
	size, after, ok := pageOf(response, request, 200, 200)
	if !ok {
		return
	}
	if _, _, read := account.AfterAccount(after); after != "" && !read {
		writeInvalid(response, "Invalid Input: pageToken")
		return
	}
	group, ok := api.group(response, request)
	if !ok {
		return
	}
	members, next := []account.Account{}, ""
	if roles := request.URL.Query().Get("roles"); roles == "" || slices.Contains(strings.Split(strings.ToUpper(roles), ","), "MEMBER") {
		var err error
		if members, next, err = api.found(request.Context(), account.AccountsWanted{Groups: []string{group.ID}, After: after}, size, nil); err != nil {
			writeBackendError(response)
			return
		}
	}
	listed := []map[string]any{}
	for _, person := range members {
		listed = append(listed, memberResource(person))
	}
	answer := map[string]any{"kind": "admin#directory#members", "members": listed}
	if next != "" {
		answer["nextPageToken"] = next
	}
	writeJSON(response, http.StatusOK, answer)
}

// memberOf is the person a request's {memberKey} names, and whether they
// are in the group its {groupKey} does.
func (api *API) memberOf(response http.ResponseWriter, request *http.Request) (account.Account, bool, bool) {
	group, ok := api.group(response, request)
	if !ok {
		return account.Account{}, false, false
	}
	person, err := api.person(request.Context(), request.PathValue("memberKey"))
	if errors.Is(err, errNoPerson) {
		writeError(response, http.StatusNotFound, "notFound", "Resource Not Found: memberKey")
		return person, false, false
	}
	var in []string
	if err == nil {
		in, err = api.groupsOf(request.Context(), person.UserID)
	}
	if err != nil {
		writeBackendError(response)
		return person, false, false
	}
	return person, slices.Contains(in, group.ID), true
}

func (api *API) getMember(response http.ResponseWriter, request *http.Request) {
	person, member, ok := api.memberOf(response, request)
	if !ok {
		return
	}
	if !member {
		writeError(response, http.StatusNotFound, "notFound", "Resource Not Found: memberKey")
		return
	}
	writeJSON(response, http.StatusOK, memberResource(person))
}

func (api *API) hasMember(response http.ResponseWriter, request *http.Request) {
	if _, member, ok := api.memberOf(response, request); ok {
		writeJSON(response, http.StatusOK, map[string]any{"isMember": member})
	}
}
