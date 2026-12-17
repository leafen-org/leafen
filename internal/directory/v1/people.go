package v1

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/directory"
)

// People (Google's users): the server's accounts (account.Checks.Accounts),
// read here and moved from unit to unit. Making, suspending and deleting an
// account, its sign-in, its address and its place in the company are the
// server's, on its own administrator's pages or from the company's
// directory.

// errNoPerson is a userKey that names no one.
var errNoPerson = errors.New("directory: no such person")

func writePersonRefusal(response http.ResponseWriter, err error) {
	if errors.Is(err, errNoPerson) {
		writeError(response, http.StatusNotFound, "notFound", "Resource Not Found: userKey")
		return
	}
	writeRefusal(response, err)
}

// accounts reads the server's accounts; a server that gives none has no one.
func (api *API) accounts(ctx context.Context, wanted account.AccountsWanted) ([]account.Account, error) {
	if api.checks.Accounts == nil {
		return nil, nil
	}
	return api.checks.Accounts(ctx, wanted)
}

// person is the person a userKey names, as Google takes one: an account's
// ID, or an address the server has proven someone's — never one a person
// only claimed.
func (api *API) person(ctx context.Context, key string) (account.Account, error) {
	if strings.Contains(key, "@") {
		if api.checks.AccountByEmail == nil {
			return account.Account{}, errNoPerson
		}
		id, found, err := api.checks.AccountByEmail(ctx, strings.TrimSpace(key))
		if err != nil {
			return account.Account{}, err
		}
		if !found {
			return account.Account{}, errNoPerson
		}
		key = id
	}
	people, err := api.accounts(ctx, account.AccountsWanted{IDs: []string{key}, Most: 1})
	if err != nil {
		return account.Account{}, err
	}
	if len(people) == 0 {
		return account.Account{}, errNoPerson
	}
	return people[0], nil
}

// found gathers the accounts wanted that meet, up to size of them, going
// through the server's pages, and where the next page goes on from, "" at
// the end.
func (api *API) found(ctx context.Context, wanted account.AccountsWanted, size int, meets func(account.Account) (bool, error)) ([]account.Account, string, error) {
	found := []account.Account{}
	for {
		// One more than asked says whether there is another page.
		wanted.Most = account.MostAccounts
		if meets == nil {
			wanted.Most = min(size+1-len(found), account.MostAccounts)
		}
		people, err := api.accounts(ctx, wanted)
		if err != nil {
			return nil, "", err
		}
		for _, person := range people {
			met := true
			if meets != nil {
				if met, err = meets(person); err != nil {
					return nil, "", err
				}
			}
			if !met {
				continue
			}
			if len(found) == size {
				return found, found[size-1].After(), nil
			}
			found = append(found, person)
		}
		if len(people) < wanted.Most {
			return found, "", nil
		}
		wanted.After = people[len(people)-1].After()
	}
}

// emails are the addresses of accounts, by ID: the managers people's places
// name.
func (api *API) emails(ctx context.Context, people []account.Account) (map[string]string, error) {
	named, ids := map[string]string{}, []string{}
	for _, person := range people {
		if manager := person.Place.Manager; manager != "" && !slices.Contains(ids, manager) {
			ids = append(ids, manager)
		}
	}
	for some := range slices.Chunk(ids, account.MostAccounts) {
		managers, err := api.accounts(ctx, account.AccountsWanted{IDs: some, Most: len(some)})
		if err != nil {
			return nil, err
		}
		for _, manager := range managers {
			named[manager.UserID] = manager.Email
		}
	}
	return named, nil
}

// personResources are people as Google's users resource, each with their
// unit and, where the company's directory sends it, their place: title,
// department, cost center and company in organizations, their manager's
// address in relations and their employee number in externalIds.
func (api *API) personResources(ctx context.Context, people []account.Account) ([]map[string]any, error) {
	organization, err := api.directory.Organization(ctx)
	if err != nil {
		return nil, err
	}
	units, err := api.directory.Units(ctx)
	if err != nil {
		return nil, err
	}
	managers, err := api.emails(ctx, people)
	if err != nil {
		return nil, err
	}
	resources := []map[string]any{}
	for _, person := range people {
		id, err := api.directory.UnitOfAccount(ctx, person)
		if err != nil {
			return nil, err
		}
		unit, found := units.Get(id)
		if !found {
			unit = units.Top()
		}
		resource := map[string]any{"kind": "admin#directory#user", "id": person.UserID, "primaryEmail": person.Email,
			"name": map[string]any{"fullName": person.Name}, "isAdmin": person.Administrator, "isDelegatedAdmin": false,
			"suspended": person.Suspended, "creationTime": person.Created.Format(time.RFC3339), "customerId": organization.ID, "orgUnitPath": unit.Path}
		if person.Email != "" {
			// Whether the server has proven each theirs is Leafen's beside
			// Google's, whose addresses are its own.
			emails := []any{map[string]any{"address": person.Email, "primary": true, "verified": person.Proven}}
			for _, address := range person.Addresses {
				emails = append(emails, map[string]any{"address": address, "verified": true})
			}
			resource["emails"] = emails
		}
		if person.Photo != "" {
			resource["thumbnailPhotoUrl"] = person.Photo
		}
		hidden, err := api.directory.IsHidden(ctx, person.UserID)
		if err != nil {
			return nil, err
		}
		resource["includeInGlobalAddressList"] = !hidden
		place := person.Place
		if work := given(map[string]string{"title": place.Title, "department": place.Department, "costCenter": place.CostCenter,
			"name": place.Organization}); len(work) > 0 {
			work["primary"], work["type"] = true, "work"
			resource["organizations"] = []any{work}
		}
		if email := managers[place.Manager]; email != "" {
			resource["relations"] = []any{map[string]any{"type": "manager", "value": email}}
		}
		if place.EmployeeNumber != "" {
			resource["externalIds"] = []any{map[string]any{"type": "organization", "value": place.EmployeeNumber}}
		}
		resources = append(resources, resource)
	}
	return resources, nil
}

// given are the fields that say something.
func given(fields map[string]string) map[string]any {
	said := map[string]any{}
	for field, value := range fields {
		if value != "" {
			said[field] = value
		}
	}
	return said
}

// peopleFields are the fields people are searched by.
var peopleFields = []string{"", "email", "name", "givenname", "familyname", "orgtitle", "orgdepartment", "orgcostcenter", "orgname",
	"externalid", "orgunitpath", "issuspended", "isadmin"}

// readable refuses a search people can't be searched by: a field they
// aren't, or an org unit that isn't there.
func readable(units directory.Units, clauses []clause) error {
	for _, clause := range clauses {
		if !slices.Contains(peopleFields, clause.field) {
			return errQuery
		}
		if _, found := units.Find(clause.value); clause.field == "orgunitpath" && !found {
			return errQueryUnit
		}
	}
	return nil
}

// meetsAll says whether a person meets every clause of a search.
func (api *API) meetsAll(ctx context.Context, units directory.Units, person account.Account, clauses []clause) (bool, error) {
	for _, clause := range clauses {
		met := false
		switch clause.field {
		case "":
			met = clause.meets(person.Name + " " + person.Email)
		case "email":
			met = clause.meets(person.Email)
		case "name", "givenname", "familyname":
			met = clause.meets(person.Name)
		case "orgtitle":
			met = clause.meets(person.Place.Title)
		case "orgdepartment":
			met = clause.meets(person.Place.Department)
		case "orgcostcenter":
			met = clause.meets(person.Place.CostCenter)
		case "orgname":
			met = clause.meets(person.Place.Organization)
		case "externalid":
			met = clause.meets(person.Place.EmployeeNumber)
		case "orgunitpath":
			wanted, _ := units.Find(clause.value)
			unit, err := api.directory.UnitOfAccount(ctx, person)
			if err != nil {
				return false, err
			}
			met = units.Under(unit, wanted.ID)
		case "issuspended":
			met = clause.value == "true" && person.Suspended || clause.value == "false" && !person.Suspended
		case "isadmin":
			met = clause.value == "true" && person.Administrator || clause.value == "false" && !person.Administrator
		}
		if !met {
			return false, nil
		}
	}
	return true, nil
}

// listUsers answers users.list: the organization's people, by address, the
// ones a search finds (query), as many as maxResults at a time.
func (api *API) listUsers(response http.ResponseWriter, request *http.Request) {
	ctx, query := request.Context(), request.URL.Query()
	size, after, ok := pageOf(response, request, 100, 500)
	if !ok {
		return
	}
	if _, _, read := account.AfterAccount(after); after != "" && !read {
		writeInvalid(response, "Invalid Input: pageToken")
		return
	}
	organization, err := api.directory.Organization(ctx)
	if err != nil {
		writeBackendError(response)
		return
	}
	if customer := query.Get("customer"); customer != "" && customer != "my_customer" && customer != organization.ID {
		writeError(response, http.StatusNotFound, "notFound", "Resource Not Found: customer")
		return
	}
	clauses, err := clausesOf(query.Get("query"))
	if err != nil {
		writeInvalid(response, err.Error())
		return
	}
	units, err := api.directory.Units(ctx)
	if err != nil {
		writeBackendError(response)
		return
	}
	if err := readable(units, clauses); err != nil {
		writeInvalid(response, err.Error())
		return
	}
	var meets func(account.Account) (bool, error)
	domain := strings.ToLower(query.Get("domain"))
	if len(clauses) > 0 || domain != "" {
		meets = func(person account.Account) (bool, error) {
			if domain != "" && !strings.HasSuffix(strings.ToLower(person.Email), "@"+domain) {
				return false, nil
			}
			return api.meetsAll(ctx, units, person, clauses)
		}
	}
	people, next, err := api.found(ctx, account.AccountsWanted{After: after}, size, meets)
	if err != nil {
		writeBackendError(response)
		return
	}
	users, err := api.personResources(ctx, people)
	if err != nil {
		writeBackendError(response)
		return
	}
	answer := map[string]any{"kind": "admin#directory#users", "users": users}
	if next != "" {
		answer["nextPageToken"] = next
	}
	writeJSON(response, http.StatusOK, answer)
}

func (api *API) answerPerson(response http.ResponseWriter, request *http.Request, person account.Account) {
	resources, err := api.personResources(request.Context(), []account.Account{person})
	if err != nil {
		writeBackendError(response)
		return
	}
	writeJSON(response, http.StatusOK, resources[0])
}

func (api *API) getUser(response http.ResponseWriter, request *http.Request) {
	person, err := api.person(request.Context(), request.PathValue("userKey"))
	if err != nil {
		writePersonRefusal(response, err)
		return
	}
	api.answerPerson(response, request, person)
}

// patchUser moves a person to another unit, or hides them from what others
// find, by their ID or address.
func (api *API) patchUser(response http.ResponseWriter, request *http.Request) {
	var wanted struct {
		OrgUnitPath *string `json:"orgUnitPath"`
		Found       *bool   `json:"includeInGlobalAddressList"`
	}
	if !readJSON(response, request, &wanted) {
		return
	}
	if wanted.OrgUnitPath == nil && wanted.Found == nil {
		writeInvalid(response, "Only a person's orgUnitPath and includeInGlobalAddressList can be changed here.")
		return
	}
	ctx := request.Context()
	units, err := api.directory.Units(ctx)
	if err != nil {
		writeBackendError(response)
		return
	}
	unit := directory.Unit{}
	if wanted.OrgUnitPath != nil {
		found := false
		if unit, found = units.Find(*wanted.OrgUnitPath); !found {
			writeInvalid(response, "Invalid Input: Org unit not found")
			return
		}
	}
	person, err := api.person(ctx, request.PathValue("userKey"))
	if err == nil && wanted.OrgUnitPath != nil {
		err = api.directory.MovePerson(ctx, person.UserID, unit.ID)
	}
	if err == nil && wanted.Found != nil {
		err = api.directory.Hide(ctx, person.UserID, !*wanted.Found)
	}
	if err != nil {
		writePersonRefusal(response, err)
		return
	}
	api.answerPerson(response, request, person)
}
