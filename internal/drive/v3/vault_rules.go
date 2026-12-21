package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"leafen.org/leafen/internal/drive/dlp"
)

// Where the administrators keep the retention rules (vault_keep.go) and
// whether the rules of those a file is shared with lengthen its owner's; the
// routes and what they carry are contracts/drive-retention-wire.json's.
const RetentionRoot = "/drive/admin/leafen/v1/retention/"

func (api *API) retentionRoutes(handle func(string, func(http.ResponseWriter, *http.Request, member))) {
	handle(retentionRulesListHTTPMethod+" "+retentionRulesListPath, api.admin(api.listRetention))
	handle(retentionRulesCreateHTTPMethod+" "+retentionRulesCreatePath, api.admin(api.saveRetention))
	handle(retentionRulesUpdateHTTPMethod+" "+retentionRulesUpdatePath, api.admin(api.saveRetention))
	handle(retentionRulesDeleteHTTPMethod+" "+retentionRulesDeletePath, api.admin(api.deleteRetention))
	handle(retentionSettingsUpdateHTTPMethod+" "+retentionSettingsUpdatePath, api.admin(api.setRetention))
}

func (api *API) listRetention(response http.ResponseWriter, request *http.Request, _ member) {
	ctx, db := request.Context(), api.store.DB()
	rules, err := vaultRules(ctx, db)
	var collaborators bool
	if err == nil {
		err = db.QueryRowContext(ctx, `SELECT collaborators FROM vault_state WHERE id = 1`).Scan(&collaborators)
	}
	if err != nil {
		writeBackendError(response)
		return
	}
	writeJSON(response, http.StatusOK, retentionRuleListWire{Rules: rules, Collaborators: collaborators})
}

// saveRetention makes a rule, or puts one as it is sent. The default rule is
// one: another takes its place.
func (api *API) saveRetention(response http.ResponseWriter, request *http.Request, _ member) {
	wanted := &vaultRule{}
	if err := readJSON(request.Body, wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	ctx := request.Context()
	if err := api.checkRetention(ctx, wanted); err != nil {
		writeFailure(response, err)
		return
	}
	drives, _ := json.Marshal(orEmptyTexts(wanted.Drives))
	id, act := request.PathValue("id"), "CHANGE_RETENTION_RULE"
	err := api.changeVault(ctx, func(tx *sql.Tx) error {
		now := Now()
		if id == "" && wanted.Scope == ruleDefault {
			_ = tx.QueryRowContext(ctx, `SELECT id FROM vault_rules WHERE scope = 'DEFAULT'`).Scan(&id)
		}
		if id == "" {
			id, act = NewID(), "CREATE_RETENTION_RULE"
			if _, err := tx.ExecContext(ctx, `INSERT INTO vault_rules (id, scope, created_time, updated_time) VALUES (?, ?, ?, ?)`, id, wanted.Scope, now, now); err != nil {
				return err
			}
		}
		put, err := tx.ExecContext(ctx, `UPDATE vault_rules SET unit_id = ?, drives = ?, shared = ?, condition = ?, days = NULLIF(?, 0), starts = ?, label_field = ?,
			expire_all = ?, updated_time = ? WHERE id = ? AND scope = ?`, wanted.Unit, string(drives), wanted.Shared, wanted.Condition, wanted.Days, wanted.Starts,
			wanted.LabelField, wanted.ExpireAll, now, id, wanted.Scope)
		if err != nil {
			return err
		}
		if count, _ := put.RowsAffected(); count == 0 {
			return &apiError{status: http.StatusNotFound, reason: "notFound", message: "There is no such retention rule."}
		}
		return nil
	})
	if err != nil {
		writeFailure(response, err)
		return
	}
	api.tellLog(ctx, act, "RULE_SCOPE", wanted.Scope, "ORG_UNIT_NAME", api.unitNamed(ctx, wanted.Unit), "NEW_VALUE", itoa(wanted.Days))
	wanted.ID = id
	writeJSON(response, http.StatusOK, wanted)
}

func orEmptyTexts(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

// unitNamed is a unit's path, "" for none named.
func (api *API) unitNamed(ctx context.Context, id string) string {
	if id == "" {
		return ""
	}
	return api.unitPath(ctx, id)
}

func (api *API) deleteRetention(response http.ResponseWriter, request *http.Request, _ member) {
	ctx, id, scope, unit := request.Context(), request.PathValue("id"), "", ""
	if err := api.changeVault(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `SELECT scope, unit_id FROM vault_rules WHERE id = ?`, id).Scan(&scope, &unit); err != nil {
			return &apiError{status: http.StatusNotFound, reason: "notFound", message: "There is no such retention rule."}
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM vault_rules WHERE id = ?`, id)
		return err
	}); err != nil {
		writeFailure(response, err)
		return
	}
	api.tellLog(ctx, "DELETE_RETENTION_RULE", "RULE_SCOPE", scope, "ORG_UNIT_NAME", api.unitNamed(ctx, unit))
	response.WriteHeader(http.StatusNoContent)
}

func (api *API) setRetention(response http.ResponseWriter, request *http.Request, _ member) {
	var wanted retentionSettingsChangeWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	if wanted.Collaborators == nil {
		writeInvalid(response, "Say useCollaboratorsRules, true or false.")
		return
	}
	ctx := request.Context()
	if err := api.changeVault(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE vault_state SET collaborators = ? WHERE id = 1`, *wanted.Collaborators)
		return err
	}); err != nil {
		writeBackendError(response)
		return
	}
	api.tellLog(ctx, "CHANGE_RETENTION_SETTING", "SETTING_NAME", "useCollaboratorsRules", "NEW_VALUE", map[bool]string{true: "true", false: "false"}[*wanted.Collaborators])
	writeJSON(response, http.StatusOK, retentionSettingsWire{Collaborators: *wanted.Collaborators})
}

// changeVault changes the holds or the rules, and has what they keep asked
// again (vault_kept).
func (api *API) changeVault(ctx context.Context, change func(*sql.Tx) error) error {
	return api.labelWrite(ctx, func(ctx context.Context, tx *sql.Tx) error {
		if err := change(tx); err != nil {
			return err
		}
		return vaultChanged(ctx, tx)
	})
}

// retentionMost is the most days a rule keeps, as Google's: a hundred years.
const retentionMost = 36500

// checkRetention says what is wrong with a rule as it is sent, and leaves out
// of it what its scope and its days have no use for.
func (api *API) checkRetention(ctx context.Context, wanted *vaultRule) error {
	if !slices.Contains([]string{ruleDefault, ruleOfUnit, ruleOfDrives, ruleOfSome}, wanted.Scope) {
		return invalid("scope is one of DEFAULT, ORG_UNIT, ALL_SHARED_DRIVES, SHARED_DRIVES.")
	}
	if wanted.Scope != ruleOfUnit {
		wanted.Unit, wanted.Shared = "", false
	} else if wanted.Unit == "" {
		return invalid("Say the org unit the rule is for, orgUnitId.")
	} else if err := api.checkPlaces(ctx, []string{wanted.Unit}, nil); err != nil {
		return err
	}
	if wanted.Scope != ruleOfSome {
		wanted.Drives = nil
	} else if len(wanted.Drives) == 0 {
		return invalid("Say the shared drives the rule is for, sharedDriveIds.")
	}
	for _, id := range wanted.Drives {
		if api.driveName(ctx, id) == "" {
			return invalid("There is no shared drive " + id + ".")
		}
	}
	if wanted.Days < 0 || wanted.Days > retentionMost {
		return invalid("A retention period is from 1 to 36,500 days, or none, to keep without end.")
	}
	if wanted.Days == 0 {
		wanted.Starts, wanted.LabelField, wanted.ExpireAll = startsModified, "", false
	}
	if wanted.Starts == "" {
		wanted.Starts = startsModified
	}
	if !slices.Contains([]string{startsCreated, startsModified, startsTrashed, startsLabel}, wanted.Starts) {
		return invalid("startOfPeriod is one of CREATED, MODIFIED, TRASHED, LABEL.")
	}
	if wanted.Scope == ruleDefault {
		wanted.Condition = ""
	}
	condition, err := dlp.Parse(wanted.Condition)
	if err != nil {
		return invalid(err.Error())
	}
	if condition.Reads("all_content", "body", "title", "suggestion", "file_name", "file_extension", "file_type") {
		return invalid("A retention rule's condition asks for labels only.")
	}
	if err := api.checkRuleLabels(ctx, &protectionRule{condition: condition}); err != nil {
		return err
	}
	if wanted.Starts != startsLabel {
		wanted.LabelField = ""
		return nil
	}
	id, field, _ := strings.Cut(wanted.LabelField, "/")
	body, err := publishedLabel(ctx, api.store.DB(), id)
	if err != nil {
		return err
	}
	if body == nil || body.field(field) == nil || body.field(field).Kind != "date" {
		return invalid("labelDateField is a date of a published label, as label/field.")
	}
	return nil
}
