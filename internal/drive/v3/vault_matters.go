package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// The administrators' legal matters, as Google's Vault API (v1) has them for
// Drive: a matter holds people's files, searches what the drive has of them —
// what they deleted too, while it is kept — and exports what it found. The
// routes and what they carry are contracts/drive-vault-wire.json's.

// VaultRoot is where the matters are.
const (
	VaultRoot = "/drive/admin/vault/v1/"
	// MatterSearchPath is a matter's search, and MatterDownloadPath asks for
	// the address an export is downloaded from: both read, by POST.
	MatterSearchPath   = mattersSearchPath
	MatterDownloadPath = exportsDownloadPath
)

func (api *API) vaultRoutes(handle func(string, func(http.ResponseWriter, *http.Request, member))) {
	handle(mattersListHTTPMethod+" "+mattersListPath, api.admin(api.listMatters))
	handle(mattersCreateHTTPMethod+" "+mattersCreatePath, api.admin(api.createMatter))
	handle(mattersGetHTTPMethod+" "+mattersGetPath, api.admin(api.getMatter))
	handle(mattersUpdateHTTPMethod+" "+mattersUpdatePath, api.admin(api.updateMatter))
	handle(mattersDeleteHTTPMethod+" "+mattersDeletePath, api.admin(api.deleteMatter))
	// A matter's own methods are named after a colon: close, reopen and
	// undelete, each matched by its segment whole. A search, which only
	// reads, has a path of its own.
	handle(mattersCloseHTTPMethod+" "+strings.TrimSuffix(mattersClosePath, ":close"), api.admin(api.matterMethod))
	handle(mattersSearchHTTPMethod+" "+MatterSearchPath, api.admin(api.searchMatter))
	handle(holdsListHTTPMethod+" "+holdsListPath, api.admin(api.listHolds))
	handle(holdsCreateHTTPMethod+" "+holdsCreatePath, api.admin(api.saveHold))
	handle(holdsUpdateHTTPMethod+" "+holdsUpdatePath, api.admin(api.saveHold))
	handle(holdsDeleteHTTPMethod+" "+holdsDeletePath, api.admin(api.deleteHold))
	handle(savedQueriesListHTTPMethod+" "+savedQueriesListPath, api.admin(api.listQueries))
	handle(savedQueriesCreateHTTPMethod+" "+savedQueriesCreatePath, api.admin(api.saveQuery))
	handle(savedQueriesDeleteHTTPMethod+" "+savedQueriesDeletePath, api.admin(api.deleteQuery))
	handle(exportsListHTTPMethod+" "+exportsListPath, api.admin(api.listExports))
	handle(exportsCreateHTTPMethod+" "+exportsCreatePath, api.admin(api.createExport))
	handle(exportsDeleteHTTPMethod+" "+exportsDeletePath, api.admin(api.deleteExport))
	handle(exportsDownloadHTTPMethod+" "+MatterDownloadPath, api.admin(api.prepareExport))
	handle(foundGetHTTPMethod+" "+foundGetPath, api.admin(api.readFound))
	handle(foundLinkHTTPMethod+" "+foundLinkPath, api.admin(api.linkFound))
}

const matterSelect = `SELECT m.id, m.name, m.description, m.state, m.created_time, COALESCE((SELECT COALESCE(NULLIF(p.email_address, ''), p.display_name)
	FROM members p WHERE p.user_id = m.created_by), ''), (SELECT COUNT(*) FROM vault_holds h WHERE h.matter_id = m.id) FROM vault_matters m`

func scanMatter(row scanner) (matterOut, error) {
	var one matterOut
	err := row.Scan(&one.ID, &one.Name, &one.Description, &one.State, &one.Created, &one.Creator, &one.Holds)
	return one, err
}

// matterOf is a matter by its ID; open asks that it be open, as what adds to
// one does.
func (api *API) matterOf(ctx context.Context, id string, open bool) (matterOut, error) {
	one, err := scanMatter(api.store.DB().QueryRowContext(ctx, matterSelect+` WHERE m.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return one, &apiError{status: http.StatusNotFound, reason: "notFound", message: "There is no such matter."}
	}
	if err == nil && open && one.State != "OPEN" {
		err = &apiError{status: http.StatusBadRequest, reason: "matterNotOpen", message: "The matter isn't open. Open it again first."}
	}
	return one, err
}

func (api *API) listMatters(response http.ResponseWriter, request *http.Request, _ member) {
	state := request.URL.Query().Get("state")
	rows, err := api.store.DB().QueryContext(request.Context(), matterSelect+` WHERE (? = '' AND m.state <> 'DELETED' OR m.state = ?) ORDER BY m.created_time DESC`, state, state)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	defer rows.Close()
	matters := []matterOut{}
	for rows.Next() {
		one, err := scanMatter(rows)
		if err != nil {
			writeBackendError(response, err)
			return
		}
		matters = append(matters, one)
	}
	writeJSON(response, http.StatusOK, matterListWire{Matters: matters})
}

// matterInput reads a matter's name and description as they are sent.
func matterInput(request *http.Request) (name, description string, err error) {
	var wanted matterChangeWire
	if err := readJSON(request.Body, &wanted); err != nil {
		return "", "", invalid("Invalid JSON payload received.")
	}
	name, description = strings.TrimSpace(wanted.Name), strings.TrimSpace(wanted.Description)
	if name == "" || utf8.RuneCountInString(name) > ruleNameMost || utf8.RuneCountInString(description) > ruleDescriptionMost {
		return "", "", invalid("A matter needs a name of up to 100 characters, and a description of up to 1,000.")
	}
	return name, description, nil
}

func (api *API) createMatter(response http.ResponseWriter, request *http.Request, person member) {
	name, description, err := matterInput(request)
	ctx, id := request.Context(), NewID()
	if err == nil {
		_, err = api.store.DB().ExecContext(ctx, `INSERT INTO vault_matters (id, name, description, created_by, created_time) VALUES (?, ?, ?, ?, ?)`,
			id, name, description, person.UserID, Now())
	}
	if err != nil {
		writeFailure(response, err)
		return
	}
	api.tellLog(ctx, "CREATE_MATTER", "MATTER_NAME", name)
	api.answerMatter(response, request, id)
}

func (api *API) answerMatter(response http.ResponseWriter, request *http.Request, id string) {
	one, err := api.matterOf(request.Context(), id, false)
	if err != nil {
		writeFailure(response, err)
		return
	}
	writeJSON(response, http.StatusOK, one)
}

func (api *API) getMatter(response http.ResponseWriter, request *http.Request, _ member) {
	api.answerMatter(response, request, request.PathValue("matter"))
}

func (api *API) updateMatter(response http.ResponseWriter, request *http.Request, _ member) {
	ctx, id := request.Context(), request.PathValue("matter")
	name, description, err := matterInput(request)
	if err == nil {
		_, err = api.matterOf(ctx, id, true)
	}
	if err == nil {
		_, err = api.store.DB().ExecContext(ctx, `UPDATE vault_matters SET name = ?, description = ? WHERE id = ?`, name, description, id)
	}
	if err != nil {
		writeFailure(response, err)
		return
	}
	api.answerMatter(response, request, id)
}

// deleteMatter puts a closed matter away: its holds keep nothing any more,
// and it can be brought back.
func (api *API) deleteMatter(response http.ResponseWriter, request *http.Request, _ member) {
	api.turnMatter(response, request, request.PathValue("matter"), "DELETE_MATTER", []string{"CLOSED"}, "DELETED")
}

func (api *API) matterMethod(response http.ResponseWriter, request *http.Request, _ member) {
	id, method, _ := strings.Cut(request.PathValue("matter"), ":")
	switch method {
	case "close":
		api.closeMatter(response, request, id)
	case "reopen":
		api.turnMatter(response, request, id, "REOPEN_MATTER", []string{"CLOSED"}, "OPEN")
	case "undelete":
		api.turnMatter(response, request, id, "UNDELETE_MATTER", []string{"DELETED"}, "CLOSED")
	default:
		http.NotFound(response, request)
	}
}

// closeMatter closes a matter with no hold left: one with a hold on it is
// closed only once the hold is taken off.
func (api *API) closeMatter(response http.ResponseWriter, request *http.Request, id string) {
	one, err := api.matterOf(request.Context(), id, true)
	if err == nil && one.Holds > 0 {
		err = &apiError{status: http.StatusBadRequest, reason: "matterHolds", message: "The matter has holds. Delete them before closing it."}
	}
	if err != nil {
		writeFailure(response, err)
		return
	}
	api.turnMatter(response, request, id, "CLOSE_MATTER", []string{"OPEN"}, "CLOSED")
}

// turnMatter changes what state a matter is in.
func (api *API) turnMatter(response http.ResponseWriter, request *http.Request, id, act string, from []string, to string) {
	ctx := request.Context()
	one, err := api.matterOf(ctx, id, false)
	if err == nil && !slices.Contains(from, one.State) {
		err = &apiError{status: http.StatusBadRequest, reason: "matterState", message: "A matter that is " + one.State + " can't be made " + to + "."}
	}
	if err == nil {
		err = api.changeVault(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `UPDATE vault_matters SET state = ?, deleted_time = CASE WHEN ? = 'DELETED' THEN ? END WHERE id = ?`, to, to, Now(), id)
			return err
		})
	}
	if err != nil {
		writeFailure(response, err)
		return
	}
	api.tellLog(ctx, act, "MATTER_NAME", one.Name)
	api.answerMatter(response, request, id)
}

// matterGoes is how long a matter deleted stays to be brought back.
const matterGoes = 30 * 24 * time.Hour

// forgetMatters lets go of the matters deleted long enough ago.
func (api *API) forgetMatters(ctx context.Context, now time.Time) error {
	_, err := api.store.DB().ExecContext(ctx, `DELETE FROM vault_matters WHERE state = 'DELETED' AND deleted_time < ?`, now.Add(-matterGoes).UTC().Format(timeLayout))
	return err
}

func (api *API) listHolds(response http.ResponseWriter, request *http.Request, person member) {
	ctx, db := request.Context(), api.store.DB()
	rows, err := db.QueryContext(ctx, `SELECT id, name, accounts, unit_id, shared, updated_time FROM vault_holds WHERE matter_id = ? ORDER BY created_time`, request.PathValue("matter"))
	if err != nil {
		writeBackendError(response, err)
		return
	}
	holds := []holdOut{}
	var named [][]string
	for rows.Next() {
		one, accounts, unit := holdOut{Corpus: "DRIVE"}, "", ""
		if err := rows.Scan(&one.ID, &one.Name, &accounts, &unit, &one.Query.Drive.Shared, &one.Updated); err != nil {
			rows.Close()
			writeBackendError(response, err)
			return
		}
		var ids []string
		_ = json.Unmarshal([]byte(accounts), &ids)
		if unit != "" {
			one.Unit = &heldUnit{unit}
		}
		holds, named = append(holds, one), append(named, ids)
	}
	rows.Close()
	for at, ids := range named {
		for _, id := range ids {
			known := api.userRecordByID(ctx, db, id, person)
			holds[at].Accounts = append(holds[at].Accounts, heldAccount{ID: id, Email: known.EmailAddress, Name: known.DisplayName})
		}
	}
	writeJSON(response, http.StatusOK, holdListWire{Holds: holds})
}

// saveHold places a hold, or puts one as it is sent: on people by their
// addresses or IDs, or on a unit.
func (api *API) saveHold(response http.ResponseWriter, request *http.Request, _ member) {
	var wanted holdOut
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	ctx := request.Context()
	matter, err := api.matterOf(ctx, request.PathValue("matter"), true)
	if err != nil {
		writeFailure(response, err)
		return
	}
	accounts, unit, err := api.heldBy(ctx, &wanted)
	if err != nil {
		writeFailure(response, err)
		return
	}
	id, act := request.PathValue("hold"), "CHANGE_HOLD"
	if err := api.changeVault(ctx, func(tx *sql.Tx) error {
		now := Now()
		if id == "" {
			id, act = NewID(), "CREATE_HOLD"
			_, err := tx.ExecContext(ctx, `INSERT INTO vault_holds (id, matter_id, name, accounts, unit_id, shared, created_time, updated_time) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
				id, matter.ID, wanted.Name, listed(accounts), unit, wanted.Query.Drive.Shared, now, now)
			return err
		}
		put, err := tx.ExecContext(ctx, `UPDATE vault_holds SET name = ?, accounts = ?, unit_id = ?, shared = ?, updated_time = ? WHERE id = ? AND matter_id = ?`,
			wanted.Name, listed(accounts), unit, wanted.Query.Drive.Shared, now, id, matter.ID)
		if err != nil {
			return err
		}
		if count, _ := put.RowsAffected(); count == 0 {
			return &apiError{status: http.StatusNotFound, reason: "notFound", message: "There is no such hold."}
		}
		return nil
	}); err != nil {
		writeFailure(response, err)
		return
	}
	api.tellLog(ctx, act, "HOLD_NAME", wanted.Name, "MATTER_NAME", matter.Name)
	wanted.ID, wanted.Corpus = id, "DRIVE"
	writeJSON(response, http.StatusOK, wanted)
}

// heldBy is whom a hold as it is sent names.
func (api *API) heldBy(ctx context.Context, wanted *holdOut) (accounts []string, unit string, err error) {
	if wanted.Name = strings.TrimSpace(wanted.Name); wanted.Name == "" || utf8.RuneCountInString(wanted.Name) > ruleNameMost {
		return nil, "", invalid("A hold needs a name of up to 100 characters.")
	}
	if wanted.Corpus != "" && wanted.Corpus != "DRIVE" {
		return nil, "", invalid("A hold here is of Drive's files: corpus is DRIVE.")
	}
	if (wanted.Unit == nil) == (len(wanted.Accounts) == 0) {
		return nil, "", invalid("A hold names people, accounts, or an org unit, orgUnit.")
	}
	if wanted.Unit != nil {
		return nil, wanted.Unit.ID, api.checkPlaces(ctx, []string{wanted.Unit.ID}, nil)
	}
	for at, each := range wanted.Accounts {
		key := each.ID
		if key == "" {
			key = each.Email
		}
		id, err := api.userKey(ctx, key)
		if err != nil {
			return nil, "", err
		}
		if id == "" || api.addressOf(ctx, id) == "" {
			return nil, "", invalid("There is no person " + key + " in the drive.")
		}
		wanted.Accounts[at].ID = id
		if !slices.Contains(accounts, id) {
			accounts = append(accounts, id)
		}
	}
	return accounts, "", nil
}

func (api *API) deleteHold(response http.ResponseWriter, request *http.Request, _ member) {
	ctx, name := request.Context(), ""
	matter, err := api.matterOf(ctx, request.PathValue("matter"), true)
	if err == nil {
		err = api.changeVault(ctx, func(tx *sql.Tx) error {
			if err := tx.QueryRowContext(ctx, `SELECT name FROM vault_holds WHERE id = ? AND matter_id = ?`, request.PathValue("hold"), matter.ID).Scan(&name); err != nil {
				return &apiError{status: http.StatusNotFound, reason: "notFound", message: "There is no such hold."}
			}
			_, err := tx.ExecContext(ctx, `DELETE FROM vault_holds WHERE id = ?`, request.PathValue("hold"))
			return err
		})
	}
	if err != nil {
		writeFailure(response, err)
		return
	}
	api.tellLog(ctx, "DELETE_HOLD", "HOLD_NAME", name, "MATTER_NAME", matter.Name)
	response.WriteHeader(http.StatusNoContent)
}
