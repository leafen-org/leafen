package v3

import (
	"context"
	"net/http"
)

// The admin console's API that is the drive's own, for the server's
// administrator, who is every organization's top administrator: moving all
// of a person's files to another as Google's Data Transfer API does, the
// shared drives (admin_drives.go) and bringing deleted items back
// (restore.go). The organization itself — its units, people, settings and
// allowlisted domains — is the family's (internal/directory/v1).
const TransferRoot = "/drive/admin/datatransfer/v1/"

func (api *API) adminRoutes(handle func(string, func(http.ResponseWriter, *http.Request, member))) {
	handle(transfersInsertHTTPMethod+" "+transfersInsertPath, api.admin(api.insertTransfer))
}

// administers says whether a person is the server's administrator, who runs
// the admin console.
func (api *API) administers(ctx context.Context, userID string) (bool, error) {
	if api.checks.Administrator == nil {
		return false, nil
	}
	return api.checks.Administrator(ctx, userID)
}

// admin runs a method for the server's administrator only, as Google's
// admin APIs refuse anyone else.
func (api *API) admin(method func(http.ResponseWriter, *http.Request, member)) func(http.ResponseWriter, *http.Request, member) {
	return func(response http.ResponseWriter, request *http.Request, person member) {
		allowed, err := api.administers(request.Context(), person.UserID)
		if err != nil {
			writeBackendError(response, err)
			return
		}
		if !allowed {
			writeError(response, http.StatusForbidden, "forbidden", "Not Authorized to access this resource/api")
			return
		}
		if !api.ConsoleLets(response, request) {
			return
		}
		method(response, request, person)
	}
}

// HoldsInUnit names what the drive still has in an organizational unit, ""
// for nothing: its shared drives, those waiting their days to be brought
// back too. The directory asks it before a unit goes.
func HoldsInUnit(ctx context.Context, q querier, unit string) (string, error) {
	for _, each := range []struct{ query, what string }{
		{`SELECT EXISTS (SELECT 1 FROM drives WHERE org_unit_id = ?)`, "shared drives"},
		{`SELECT EXISTS (SELECT 1 FROM vault_holds h JOIN vault_matters m ON m.id = h.matter_id WHERE h.unit_id = ? AND m.state <> 'DELETED')`, "a legal matter's hold"},
		{`SELECT EXISTS (SELECT 1 FROM vault_rules WHERE unit_id = ?)`, "a retention rule"},
	} {
		var holds bool
		if err := q.QueryRowContext(ctx, each.query, unit).Scan(&holds); err != nil || holds {
			return each.what, err
		}
	}
	return "", nil
}
