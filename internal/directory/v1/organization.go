package v1

import (
	"errors"
	"net/http"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/directory"
)

// The organization (Google's customers) and its organizational units
// (orgunits).

// organization is the organization a request's {customer} names: the
// server's one, as my_customer or by its ID.
func (api *API) organization(response http.ResponseWriter, request *http.Request) (directory.Organization, bool) {
	organization, err := api.directory.Organization(request.Context())
	if err != nil {
		writeBackendError(response)
		return organization, false
	}
	if key := request.PathValue("customer"); key != "my_customer" && key != organization.ID {
		writeError(response, http.StatusNotFound, "notFound", "Resource Not Found: customerKey")
		return organization, false
	}
	return organization, true
}

// customerResource is the organization as Google's customer, named as the
// person asking reads the server's name (directory.OrganizationName).
func (api *API) customerResource(response http.ResponseWriter, request *http.Request, organization directory.Organization) {
	person, _ := account.FromRequest(request)
	name, err := api.directory.OrganizationName(request.Context(), person.UserID)
	if err != nil {
		writeBackendError(response)
		return
	}
	writeJSON(response, http.StatusOK, map[string]any{"kind": "admin#directory#customer", "id": organization.ID,
		"customerCreationTime": organization.Created, "postalAddress": map[string]any{"organizationName": name}})
}

func (api *API) getCustomer(response http.ResponseWriter, request *http.Request) {
	if organization, ok := api.organization(response, request); ok {
		api.customerResource(response, request, organization)
	}
}

func (api *API) patchCustomer(response http.ResponseWriter, request *http.Request) {
	organization, ok := api.organization(response, request)
	if !ok {
		return
	}
	var wanted struct {
		PostalAddress *struct {
			OrganizationName *string `json:"organizationName"`
		} `json:"postalAddress"`
	}
	if !readJSON(response, request, &wanted) {
		return
	}
	if wanted.PostalAddress != nil && wanted.PostalAddress.OrganizationName != nil {
		var err error
		if organization, err = api.directory.RenameOrganization(request.Context(), strings.TrimSpace(*wanted.PostalAddress.OrganizationName)); err != nil {
			// The organization's name is the server's (directory.OrganizationName).
			switch {
			case errors.Is(err, account.ErrServerNameInvalid):
				writeInvalid(response, "An organization's name is one line of at most 40 characters.")
			case errors.Is(err, account.ErrNotServerAdministrator):
				writeError(response, http.StatusForbidden, "forbidden", "Not Authorized to access this resource/api")
			default:
				writeRefusal(response, err)
			}
			return
		}
	}
	api.customerResource(response, request, organization)
}

// units are the organization's units, for a request that names it.
func (api *API) units(response http.ResponseWriter, request *http.Request) (directory.Units, bool) {
	if _, ok := api.organization(response, request); !ok {
		return directory.Units{}, false
	}
	units, err := api.directory.Units(request.Context())
	if err != nil {
		writeBackendError(response)
		return units, false
	}
	return units, true
}

func unitResource(units directory.Units, unit directory.Unit) map[string]any {
	resource := map[string]any{
		"kind": "admin#directory#orgUnit", "etag": `"` + unit.ID + `"`, "name": unit.Name, "description": unit.Description,
		"orgUnitPath": unit.Path, "orgUnitId": "id:" + unit.ID, "blockInheritance": false,
	}
	if parent, found := units.Get(unit.Parent); found {
		resource["parentOrgUnitPath"] = parent.Path
		resource["parentOrgUnitId"] = "id:" + parent.ID
	}
	return resource
}

// listUnits answers orgunits.list: the units right under orgUnitPath — the
// top one without it — or, by type, all below it, with it or without.
func (api *API) listUnits(response http.ResponseWriter, request *http.Request) {
	units, ok := api.units(response, request)
	if !ok {
		return
	}
	from := units.Top()
	if key := request.URL.Query().Get("orgUnitPath"); key != "" && key != "/" {
		found := false
		if from, found = units.Find(key); !found {
			writeRefusal(response, directory.ErrNoUnit)
			return
		}
	}
	listed := []map[string]any{}
	kind := strings.ToLower(strings.ReplaceAll(request.URL.Query().Get("type"), "_", ""))
	for _, unit := range units.All() {
		var wanted bool
		switch kind {
		case "", "children":
			wanted = unit.Parent == from.ID
		case "all":
			wanted = unit.ID != from.ID && units.Under(unit.ID, from.ID)
		case "allincludingparent":
			wanted = units.Under(unit.ID, from.ID)
		default:
			writeInvalid(response, "Invalid value for type: "+request.URL.Query().Get("type"))
			return
		}
		if wanted {
			listed = append(listed, unitResource(units, unit))
		}
	}
	writeJSON(response, http.StatusOK, map[string]any{"kind": "admin#directory#orgUnits", "organizationUnits": listed})
}

type unitInput struct {
	Name              *string `json:"name"`
	Description       *string `json:"description"`
	ParentOrgUnitPath *string `json:"parentOrgUnitPath"`
	ParentOrgUnitID   *string `json:"parentOrgUnitId"`
}

// parent is the unit the request puts one under, nil when it names none.
func (wanted unitInput) parent(units directory.Units) (*string, error) {
	var parent directory.Unit
	found := false
	switch {
	case wanted.ParentOrgUnitID != nil:
		parent, found = units.Find(*wanted.ParentOrgUnitID)
	case wanted.ParentOrgUnitPath != nil:
		parent, found = units.Find(*wanted.ParentOrgUnitPath)
	default:
		return nil, nil
	}
	if !found {
		return nil, directory.ErrParent
	}
	return &parent.ID, nil
}

func (api *API) insertUnit(response http.ResponseWriter, request *http.Request) {
	units, ok := api.units(response, request)
	if !ok {
		return
	}
	var wanted unitInput
	if !readJSON(response, request, &wanted) {
		return
	}
	if wanted.Name == nil {
		writeRefusal(response, directory.ErrUnitName)
		return
	}
	parent, err := wanted.parent(units)
	if err == nil && parent == nil {
		err = directory.ErrParent
	}
	if err != nil {
		writeRefusal(response, err)
		return
	}
	description := ""
	if wanted.Description != nil {
		description = *wanted.Description
	}
	made, err := api.directory.AddUnit(request.Context(), *parent, *wanted.Name, description)
	if err != nil {
		writeRefusal(response, err)
		return
	}
	api.answerUnit(response, request, made.ID)
}

// unitOf is the unit a request's path names.
func (api *API) unitOf(response http.ResponseWriter, request *http.Request) (directory.Units, directory.Unit, bool) {
	units, ok := api.units(response, request)
	if !ok {
		return units, directory.Unit{}, false
	}
	unit, found := units.Find(request.PathValue("path"))
	if !found {
		writeRefusal(response, directory.ErrNoUnit)
		return units, unit, false
	}
	return units, unit, true
}

func (api *API) getUnit(response http.ResponseWriter, request *http.Request) {
	if units, unit, ok := api.unitOf(response, request); ok {
		writeJSON(response, http.StatusOK, unitResource(units, unit))
	}
}

func (api *API) answerUnit(response http.ResponseWriter, request *http.Request, id string) {
	units, err := api.directory.Units(request.Context())
	if err != nil {
		writeBackendError(response)
		return
	}
	unit, found := units.Get(id)
	if !found {
		writeRefusal(response, directory.ErrNoUnit)
		return
	}
	writeJSON(response, http.StatusOK, unitResource(units, unit))
}

func (api *API) patchUnit(response http.ResponseWriter, request *http.Request) {
	units, unit, ok := api.unitOf(response, request)
	if !ok {
		return
	}
	var wanted unitInput
	if !readJSON(response, request, &wanted) {
		return
	}
	parent, err := wanted.parent(units)
	if err == nil {
		_, err = api.directory.ChangeUnit(request.Context(), unit.ID, directory.UnitChange{Name: wanted.Name, Description: wanted.Description, Parent: parent})
	}
	if err != nil {
		writeRefusal(response, err)
		return
	}
	api.answerUnit(response, request, unit.ID)
}

// deleteUnit removes an empty unit, as Google refuses one that still holds
// people, units or shared drives.
func (api *API) deleteUnit(response http.ResponseWriter, request *http.Request) {
	_, unit, ok := api.unitOf(response, request)
	if !ok {
		return
	}
	if err := api.directory.RemoveUnit(request.Context(), unit.ID); err != nil {
		writeRefusal(response, err)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}
