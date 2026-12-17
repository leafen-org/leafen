package v3

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/drive/dlp"
)

// The administrators' own detectors, which the conditions of the data
// protection rules name (protection_admin.go).

func (api *API) listProtectionDetectors(response http.ResponseWriter, request *http.Request, _ member) {
	if _, _, err := api.protections(request.Context()); err != nil {
		writeBackendError(response)
		return
	}
	api.protection.RLock()
	detectors := api.protection.detectors
	api.protection.RUnlock()
	writeJSON(response, http.StatusOK, map[string]any{"detectors": detectors})
}

// wordsMost and wordMost are how many words a detector's list has, and how
// long one is.
const (
	wordsMost = 2000
	wordMost  = 100
)

// saveProtectionDetector makes a detector, or puts one as it is sent: a
// regular expression or a list of words.
func (api *API) saveProtectionDetector(response http.ResponseWriter, request *http.Request, _ member) {
	var wanted protectionDetector
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	wanted.Name, wanted.Description = strings.TrimSpace(wanted.Name), strings.TrimSpace(wanted.Description)
	if err := checkDetector(&wanted); err != nil {
		writeFailure(response, err)
		return
	}
	var words any
	if wanted.Words != nil {
		text, _ := json.Marshal(wanted.Words)
		words = string(text)
	}
	ctx := request.Context()
	id, act := request.PathValue("id"), "CHANGE_DATA_PROTECTION_DETECTOR"
	if err := api.changeProtections(ctx, id != "", func(tx *sql.Tx) error {
		now := Now()
		if id == "" {
			id, act = NewID(), "CREATE_DATA_PROTECTION_DETECTOR"
			_, err := tx.ExecContext(ctx, `INSERT INTO protection_detectors (id, name, description, expression, words, created_time, updated_time) VALUES (?, ?, ?, ?, ?, ?, ?)`,
				id, wanted.Name, wanted.Description, nilIfEmpty(wanted.Expression), words, now, now)
			return err
		}
		put, err := tx.ExecContext(ctx, `UPDATE protection_detectors SET name = ?, description = ?, expression = ?, words = ?, updated_time = ? WHERE id = ?`,
			wanted.Name, wanted.Description, nilIfEmpty(wanted.Expression), words, now, id)
		if err != nil {
			return err
		}
		if count, _ := put.RowsAffected(); count == 0 {
			return noDetector(id)
		}
		return nil
	}); err != nil {
		writeFailure(response, err)
		return
	}
	api.tellLog(ctx, act, "DETECTOR_NAME", wanted.Name)
	wanted.ID = id
	writeJSON(response, http.StatusOK, wanted)
}

func noDetector(id string) error {
	return &apiError{status: http.StatusNotFound, reason: "notFound", message: "There is no detector " + id + "."}
}

func checkDetector(wanted *protectionDetector) error {
	if wanted.Name == "" || utf8.RuneCountInString(wanted.Name) > ruleNameMost || utf8.RuneCountInString(wanted.Description) > ruleDescriptionMost {
		return invalid("A detector needs a name of up to 100 characters, and a description of up to 1,000.")
	}
	if (wanted.Expression == "") == (len(wanted.Words) == 0) {
		return invalid("A detector is a regular expression or a list of words.")
	}
	if wanted.Expression != "" {
		wanted.Words = nil
		if _, err := dlp.NewExpression(wanted.Expression); err != nil {
			return invalid(err.Error())
		}
		return nil
	}
	if len(wanted.Words) > wordsMost {
		return invalid("A word list has up to 2,000 words.")
	}
	for at, word := range wanted.Words {
		wanted.Words[at] = strings.TrimSpace(word)
		if length := utf8.RuneCountInString(wanted.Words[at]); length < 2 || length > wordMost {
			return invalid("Each word of a list has from 2 to 100 characters.")
		}
	}
	return nil
}

func (api *API) deleteProtectionDetector(response http.ResponseWriter, request *http.Request, _ member) {
	ctx, id, name := request.Context(), request.PathValue("id"), ""
	rules, _, err := api.protections(ctx)
	if err != nil {
		writeBackendError(response)
		return
	}
	for _, rule := range rules {
		if slices.Contains(rule.condition.Detectors(), id) {
			writeFailure(response, &apiError{status: http.StatusConflict, reason: "conflict", message: "The rule " + rule.Name + " uses this detector. Change the rule first."})
			return
		}
	}
	if err := api.changeProtections(ctx, false, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `SELECT name FROM protection_detectors WHERE id = ?`, id).Scan(&name); err != nil {
			return noDetector(id)
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM protection_detectors WHERE id = ?`, id)
		return err
	}); err != nil {
		writeFailure(response, err)
		return
	}
	api.tellLog(ctx, "DELETE_DATA_PROTECTION_DETECTOR", "DETECTOR_NAME", name)
	response.WriteHeader(http.StatusNoContent)
}

// testProtectionDetector tries a regular expression on a text, as the
// original's dialog does, telling what it finds in it.
func (api *API) testProtectionDetector(response http.ResponseWriter, request *http.Request, _ member) {
	var wanted struct {
		Expression string `json:"regularExpression"`
		Text       string `json:"text"`
	}
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	expression, err := dlp.NewExpression(wanted.Expression)
	if err != nil {
		writeInvalid(response, err.Error())
		return
	}
	found := expression.FindAllString(wanted.Text, 100)
	writeJSON(response, http.StatusOK, map[string]any{"count": len(found), "found": found[:min(len(found), 10)]})
}
