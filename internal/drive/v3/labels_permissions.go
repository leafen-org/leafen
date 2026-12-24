package v3

import (
	"cmp"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/account"
)

func itoa(number int) string { return strconv.Itoa(number) }

// shortID is a label's, a field's or an option's ID: random, of letters and
// digits alone, so it stands in a query (labels/ID.FIELD) as a word.
func shortID() string {
	for {
		bytes := make([]byte, 12)
		if _, err := rand.Read(bytes); err != nil {
			panic(err)
		}
		if id := base64.RawURLEncoding.EncodeToString(bytes); !strings.ContainsAny(id, "-_") {
			return id
		}
	}
}

func readLabelBody(text string) (*labelBody, error) {
	body := &labelBody{}
	return body, json.Unmarshal([]byte(text), body)
}

// labelPermissions answers labels.permissions.list.
func (api *API) labelPermissions(response http.ResponseWriter, request *http.Request, person member) {
	ctx, id := request.Context(), request.PathValue("label")
	rows, err := api.store.DB().QueryContext(ctx, `SELECT p.id, p.type, p.principal, COALESCE(NULLIF(m.email_address, ''), p.email), COALESCE(m.display_name, ''), p.role
		FROM label_permissions p LEFT JOIN members m ON p.type = 'user' AND m.user_id = p.principal WHERE p.label_id = ? ORDER BY p.created_time, p.id`, id)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	defer rows.Close()
	list := []labelPermissionWire{}
	for rows.Next() {
		var permission, kind, principal, email, name, role string
		if err := rows.Scan(&permission, &kind, &principal, &email, &name, &role); err != nil {
			writeBackendError(response, err)
			return
		}
		one := labelPermissionWire{Name: "labels/" + id + "/permissions/" + permission, Role: role}
		switch kind {
		case "audience":
			one.Audience = "audiences/default"
		case "user":
			one.Person, one.Email, one.LeafenName = "people/"+principal, &email, &name
		case "group":
			one.Group = "groups/" + principal
		}
		list = append(list, one)
	}
	if err := errors.Join(rows.Err(), api.nameGiven(ctx, list)); err != nil {
		writeBackendError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, written(listLabelPermissionsResponseWire{LabelPermissions: list}))
}

// nameGiven names the people given a label who haven't opened the drive
// yet, as the console lists them.
func (api *API) nameGiven(ctx context.Context, list []labelPermissionWire) error {
	unnamed := map[string]*labelPermissionWire{}
	for at := range list {
		if one := &list[at]; one.Person != "" && *one.LeafenName == "" {
			unnamed[strings.TrimPrefix(one.Person, "people/")] = one
		}
	}
	if len(unnamed) == 0 || api.checks.Accounts == nil {
		return nil
	}
	for asked := range slices.Chunk(slices.Collect(maps.Keys(unnamed)), account.MostAccounts) {
		found, err := api.checks.Accounts(ctx, account.AccountsWanted{IDs: asked, Most: len(asked)})
		if err != nil {
			return err
		}
		for _, each := range found {
			name, email := each.Name, cmp.Or(*unnamed[each.UserID].Email, each.Email)
			unnamed[each.UserID].LeafenName, unnamed[each.UserID].Email = &name, &email
		}
	}
	return nil
}

// setLabelPermission answers labels.permissions.create, which also changes
// the role of who has one, as labels.updatePermissions does.
func (api *API) setLabelPermission(response http.ResponseWriter, request *http.Request, person member) {
	var wanted labelPermissionInputWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	if wanted.Role != "READER" && wanted.Role != "APPLIER" {
		writeInvalid(response, "A label's role is READER or APPLIER.")
		return
	}
	ctx, id := request.Context(), request.PathValue("label")
	kind, principal := "audience", everyoneLabelled
	if group := strings.TrimPrefix(wanted.Group, "groups/"); group != "" {
		known, err := api.companyGroup(ctx, group)
		if err != nil {
			writeBackendError(response, err)
			return
		}
		if !known {
			writeFailure(response, about(invalid("No such group: "+group), wanted.Group))
			return
		}
		kind, principal = "group", group
	} else if wanted.Audience == "" {
		given, err := api.labelPerson(ctx, wanted)
		if err != nil {
			writeFailure(response, err)
			return
		}
		kind, principal, wanted.Email = "user", given.UserID, given.Email
	}
	if _, err := api.loadLabel(ctx, api.store.DB(), person, id+"@latest"); !answerLabel(response, err) {
		return
	}
	if _, err := api.store.DB().ExecContext(ctx, `INSERT INTO label_permissions (id, label_id, type, principal, email, role, created_time) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (label_id, type, principal) DO UPDATE SET role = excluded.role, email = excluded.email`, shortID(), id, kind, principal, wanted.Email, wanted.Role, Now()); err != nil {
		writeBackendError(response, err)
		return
	}
	api.tellLabelRole(ctx, person, id, kind, principal, wanted.Role)
	api.labelPermissions(response, request, person)
}

// labelPerson is the person a label is given to: one the console's list of
// people names (people/ID), or an address the server has proven an
// account's — of an account that may act either way, as the console offers
// them. An account is named by its ID because the address it was made with
// may be one nobody has proven, and naming it takes nobody's word for that
// address. With the account comes the address it is shown by. Anyone else
// is refused with whom the request named.
func (api *API) labelPerson(ctx context.Context, wanted labelPermissionInputWire) (account.Identity, error) {
	if key := strings.TrimSpace(wanted.Person); key != "" {
		id := strings.TrimPrefix(key, "people/")
		var people []account.Account
		if api.checks.Accounts != nil && id != "" {
			var err error
			if people, err = api.checks.Accounts(ctx, account.AccountsWanted{IDs: []string{id}, Most: 1}); err != nil {
				return account.Identity{}, err
			}
		}
		if len(people) == 0 || people[0].Suspended {
			return account.Identity{}, about(invalid("No such person: "+key), key)
		}
		return account.Identity{UserID: people[0].UserID, Email: people[0].Email}, nil
	}
	address := strings.TrimSpace(wanted.Email)
	if address == "" {
		return account.Identity{}, invalid("A label is given to an audience, a person, an address or a group.")
	}
	id, found, err := api.accountOf(ctx, address)
	if err != nil || !found {
		return account.Identity{}, cmp.Or(err, about(invalid("No such person: "+address), address))
	}
	return account.Identity{UserID: id, Email: address}, nil
}

// companyGroup says whether the company has a group.
func (api *API) companyGroup(ctx context.Context, id string) (bool, error) {
	if api.checks.CompanyGroups == nil {
		return false, nil
	}
	groups, err := api.checks.CompanyGroups(ctx)
	return slices.ContainsFunc(groups, func(one account.CompanyGroup) bool { return one.ID == id }), err
}

// dropLabelPermission answers labels.permissions.delete.
func (api *API) dropLabelPermission(response http.ResponseWriter, request *http.Request, person member) {
	var kind, principal string
	err := api.store.DB().ChangeRowContext(request.Context(), `DELETE FROM label_permissions WHERE label_id = ? AND id = ? RETURNING type, principal`,
		request.PathValue("label"), request.PathValue("permission")).Scan(&kind, &principal)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(response, http.StatusNotFound, "notFound", "The permission was not found.")
		return
	}
	if err != nil {
		writeBackendError(response, err)
		return
	}
	api.tellLabelRole(request.Context(), person, request.PathValue("label"), kind, principal, "")
	writeJSON(response, http.StatusOK, map[string]any{})
}
