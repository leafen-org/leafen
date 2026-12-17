package v3

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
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
		writeBackendError(response)
		return
	}
	defer rows.Close()
	list := []any{}
	for rows.Next() {
		var permission, kind, principal, email, name, role string
		if err := rows.Scan(&permission, &kind, &principal, &email, &name, &role); err != nil {
			writeBackendError(response)
			return
		}
		one := map[string]any{"name": "labels/" + id + "/permissions/" + permission, "role": role}
		switch kind {
		case "audience":
			one["audience"] = "audiences/default"
		case "user":
			one["person"], one["email"], one["leafenName"] = "people/"+principal, email, name
		case "group":
			one["group"] = "groups/" + principal
		}
		list = append(list, one)
	}
	if rows.Err() != nil {
		writeBackendError(response)
		return
	}
	writeJSON(response, http.StatusOK, map[string]any{"labelPermissions": list})
}

// setLabelPermission answers labels.permissions.create, which also changes
// the role of who has one, as labels.updatePermissions does.
func (api *API) setLabelPermission(response http.ResponseWriter, request *http.Request, person member) {
	var wanted struct {
		Role     string `json:"role"`
		Audience string `json:"audience"`
		Email    string `json:"email"`
		Group    string `json:"group"`
	}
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
			writeBackendError(response)
			return
		}
		if !known {
			writeInvalid(response, "No such group: "+group)
			return
		}
		kind, principal = "group", group
	} else if wanted.Audience == "" {
		found := false
		var err error
		if principal, found, err = api.accountOf(ctx, wanted.Email); err != nil {
			writeBackendError(response)
			return
		}
		if !found {
			writeInvalid(response, "No such person: "+wanted.Email)
			return
		}
		kind = "user"
	}
	if _, err := api.loadLabel(ctx, api.store.DB(), person, id+"@latest"); !answerLabel(response, err) {
		return
	}
	if _, err := api.store.DB().ExecContext(ctx, `INSERT INTO label_permissions (id, label_id, type, principal, email, role, created_time) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (label_id, type, principal) DO UPDATE SET role = excluded.role`, shortID(), id, kind, principal, wanted.Email, wanted.Role, Now()); err != nil {
		writeBackendError(response)
		return
	}
	api.tellLabelRole(ctx, person, id, kind, principal, wanted.Role)
	api.labelPermissions(response, request, person)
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
		writeBackendError(response)
		return
	}
	api.tellLabelRole(request.Context(), person, request.PathValue("label"), kind, principal, "")
	writeJSON(response, http.StatusOK, map[string]any{})
}
