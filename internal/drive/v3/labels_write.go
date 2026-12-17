package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
)

// Making and changing a label: everything an administrator changes goes to
// the label's draft, a new revision each time, and reaches files once it is
// published (labels.delta, labels.publish), as in Google's label manager.

// createLabel answers labels.create: a draft, with the fields given.
func (api *API) createLabel(response http.ResponseWriter, request *http.Request, person member) {
	var wanted struct {
		Type       string          `json:"labelType"`
		Properties labelProperties `json:"properties"`
		LearnMore  string          `json:"learnMoreUri"`
		Fields     []fieldInput    `json:"fields"`
		Apps       *appsInput      `json:"enabledAppSettings"`
	}
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	body := labelBody{Fields: []labelField{}}
	changes := []deltaRequest{{}}
	changes[0].UpdateLabel = &struct {
		Mask       string          `json:"updateMask"`
		Properties labelProperties `json:"properties"`
		LearnMore  *string         `json:"learnMoreUri"`
	}{Properties: wanted.Properties, LearnMore: &wanted.LearnMore}
	for _, field := range wanted.Fields {
		changes = append(changes, deltaRequest{CreateField: &struct {
			Field fieldInput `json:"field"`
		}{field}})
	}
	for _, change := range changes {
		if _, err := body.change(change); err != nil {
			writeFailure(response, err)
			return
		}
	}
	id, revision, now := shortID(), shortID(), Now()
	err := api.labelWrite(request.Context(), func(ctx context.Context, tx *sql.Tx) error {
		var count int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM labels`).Scan(&count); err != nil {
			return err
		}
		if count >= labelsMost {
			return invalid("An organization has at most " + itoa(labelsMost) + " labels.")
		}
		text, err := json.Marshal(body)
		if err != nil {
			return err
		}
		for _, step := range []struct {
			sql  string
			args []any
		}{
			{`INSERT INTO labels (id, organization_id, state, draft_revision, in_drive, rank, creator_id, created_time)
				VALUES (?, ?, 'UNPUBLISHED_DRAFT', ?, ?, (SELECT COALESCE(MAX(rank), 0) + 1 FROM labels), ?, ?)`,
				[]any{id, person.organizationID, revision, boolInt(wanted.Apps == nil || wanted.Apps.drive()), person.UserID, now}},
			{`INSERT INTO label_revisions (id, label_id, body, creator_id, created_time) VALUES (?, ?, ?, ?, ?)`,
				[]any{revision, id, string(text), person.UserID, now}},
			// Everyone in the organization applies a new label, until its permissions say otherwise.
			{`INSERT INTO label_permissions (id, label_id, type, principal, role, created_time) VALUES (?, ?, 'audience', 'default', 'APPLIER', ?)`,
				[]any{shortID(), id, now}},
		} {
			if _, err := tx.ExecContext(ctx, step.sql, step.args...); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		api.tellLog(request.Context(), "CREATE_LABEL", "LABEL_NAME", body.Title)
	}
	api.answerMade(response, request, person, id+"@latest", err)
}

// labelWrite makes a change to labels in one transaction.
func (api *API) labelWrite(ctx context.Context, change func(context.Context, *sql.Tx) error) error {
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := change(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// answerMade answers a change with the label as it now is.
func (api *API) answerMade(response http.ResponseWriter, request *http.Request, person member, name string, err error) {
	var one *label
	if err == nil {
		one, err = api.loadLabel(request.Context(), api.store.DB(), person, name)
	}
	if err == nil {
		err = api.lock(request.Context(), one)
	}
	if !answerLabel(response, err) {
		return
	}
	writeJSON(response, http.StatusOK, one.resource(true, "LABEL_VIEW_FULL"))
}

// changeLabel answers the label's custom methods, named after a colon.
func (api *API) changeLabel(response http.ResponseWriter, request *http.Request, person member) {
	id, method, _ := strings.Cut(request.PathValue("label"), ":")
	var wanted labelChange
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	answers, title := []any{}, ""
	err := api.labelWrite(request.Context(), func(ctx context.Context, tx *sql.Tx) error {
		one, err := api.loadLabel(ctx, tx, person, id+"@latest")
		if err != nil {
			return err
		}
		now := Now()
		title = one.body.Title
		if method != "leafenRank" {
			if err := api.refuseInUse(ctx, id); err != nil {
				return err
			}
		}
		switch method {
		case "delta":
			for _, each := range wanted.Requests {
				answer, err := one.body.change(each)
				if err != nil {
					return err
				}
				answers = append(answers, answer)
			}
			return api.keepDraft(ctx, tx, person, one, now)
		case "publish":
			for at := range one.body.Fields {
				field := &one.body.Fields[at]
				if field.Kind == "selection" && len(field.Choices) == 0 {
					return invalid("A list needs an option before the label is published.")
				}
				if field.State == "UNPUBLISHED_DRAFT" {
					field.State = "PUBLISHED"
				}
				for order := range field.Choices {
					if field.Choices[order].State == "UNPUBLISHED_DRAFT" {
						field.Choices[order].State = "PUBLISHED"
					}
				}
			}
			if err := api.labelFree(ctx, tx, id, &one.body); err != nil {
				return err
			}
			if err := api.keepDraft(ctx, tx, person, one, now); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, `UPDATE labels SET published_revision = draft_revision, publisher_id = ?, publish_time = ?,
				state = CASE state WHEN 'DISABLED' THEN state ELSE 'PUBLISHED' END WHERE id = ?`, person.UserID, now, id)
			return err
		case "disable":
			if one.State != "PUBLISHED" {
				return invalid("Only a published label can be disabled.")
			}
			if err := api.labelFree(ctx, tx, id, nil); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, `UPDATE labels SET state = 'DISABLED', hide_in_search = ?, show_in_apply = ?, disabler_id = ?, disable_time = ? WHERE id = ?`,
				boolInt(wanted.Policy.HideInSearch), boolInt(wanted.Policy.ShowInApply), person.UserID, now, id)
			return err
		case "enable":
			if one.State != "DISABLED" {
				return invalid("Only a disabled label can be enabled.")
			}
			_, err := tx.ExecContext(ctx, `UPDATE labels SET state = 'PUBLISHED', hide_in_search = 0, show_in_apply = 0 WHERE id = ?`, id)
			return err
		case "updateLabelCopyMode":
			if !slices.Contains([]string{"DO_NOT_COPY", "ALWAYS_COPY", "COPY_APPLIABLE"}, wanted.CopyMode) {
				return invalid("Invalid value for copyMode: " + wanted.CopyMode)
			}
			_, err := tx.ExecContext(ctx, `UPDATE labels SET copy_mode = ? WHERE id = ?`, wanted.CopyMode, id)
			return err
		case "updateLabelEnabledAppSettings":
			if wanted.Apps == nil {
				return invalid("Missing required field: enabledAppSettings")
			}
			_, err := tx.ExecContext(ctx, `UPDATE labels SET in_drive = ? WHERE id = ?`, boolInt(wanted.Apps.drive()), id)
			return err
		case "leafenRank":
			return rankLabel(ctx, tx, one, wanted.Rank)
		}
		return &apiError{status: http.StatusNotFound, reason: "notFound", message: "No such method: " + method}
	})
	if err == nil {
		api.tellLabel(request.Context(), method, title, wanted)
	}
	if method == "delta" && err == nil {
		one, err := api.loadLabel(request.Context(), api.store.DB(), person, id+"@latest")
		if !answerLabel(response, err) {
			return
		}
		writeJSON(response, http.StatusOK, map[string]any{"responses": answers, "updatedLabel": one.resource(true, "LABEL_VIEW_FULL")})
		return
	}
	api.answerMade(response, request, person, id+"@latest", err)
}

// rankLabel puts the label at a place among the labels, the first 1, and the
// others around it.
func rankLabel(ctx context.Context, tx *sql.Tx, one *label, rank int) error {
	if rank < 1 || rank > labelsMost {
		return invalid("Invalid value for rank: " + itoa(rank))
	}
	_, err := tx.ExecContext(ctx, `UPDATE labels SET rank = placed.place FROM (SELECT id, ROW_NUMBER() OVER (ORDER BY
		CASE WHEN id = ?1 THEN ?2 + CASE WHEN ?2 > rank THEN 0.5 ELSE -0.5 END ELSE rank END, created_time) AS place FROM labels) AS placed
		WHERE placed.id = labels.id`, one.ID, rank)
	return err
}

// keepDraft writes the label's draft as a new revision; revisions neither
// draft nor published go.
func (api *API) keepDraft(ctx context.Context, tx *sql.Tx, person member, one *label, now string) error {
	text, err := json.Marshal(one.body)
	if err != nil {
		return err
	}
	revision := shortID()
	if _, err := tx.ExecContext(ctx, `INSERT INTO label_revisions (id, label_id, body, creator_id, created_time) VALUES (?, ?, ?, ?, ?)`,
		revision, one.ID, string(text), person.UserID, now); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE labels SET draft_revision = ? WHERE id = ?`, revision, one.ID); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM label_revisions WHERE label_id = ?1 AND id NOT IN (
		SELECT draft_revision FROM labels WHERE id = ?1 UNION SELECT COALESCE(published_revision, '') FROM labels WHERE id = ?1)`, one.ID)
	return err
}

// deleteLabel answers labels.delete: a draft, or a disabled label with all
// files carry of it, for good.
func (api *API) deleteLabel(response http.ResponseWriter, request *http.Request, person member) {
	id, title := request.PathValue("label"), ""
	err := api.labelWrite(request.Context(), func(ctx context.Context, tx *sql.Tx) error {
		one, err := api.loadLabel(ctx, tx, person, id+"@latest")
		if err != nil {
			return err
		}
		if one.State == "PUBLISHED" {
			return invalid("A published label is disabled before it is deleted.")
		}
		if err := api.refuseInUse(ctx, id); err != nil {
			return err
		}
		if err := api.labelFree(ctx, tx, id, nil); err != nil {
			return err
		}
		title = one.body.Title
		_, err = tx.ExecContext(ctx, `DELETE FROM labels WHERE id = ?`, id)
		return err
	})
	if !answerLabel(response, err) {
		return
	}
	api.tellLog(request.Context(), "DELETE_LABEL", "LABEL_NAME", title)
	writeJSON(response, http.StatusOK, map[string]any{})
}
