package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
)

// What an approval is answered with: approve, decline, cancel and comment, a
// change of who approves, and what becomes of it as the content changes.

// approvalAction answers GET for an approval and POST for its methods:
// {approvalId}:approve, :decline, :cancel, :comment and :reassign, and
// Leafen's :due, which puts a due time on one under way or takes it off.
func (api *API) approvalAction(response http.ResponseWriter, request *http.Request, person member) {
	name, method, _ := strings.Cut(request.PathValue("approvalId"), ":")
	if request.Method == http.MethodGet {
		if method != "" {
			writeError(response, http.StatusNotFound, "notFound", "Not found.")
			return
		}
		id := request.PathValue("fileId")
		if _, _, err := api.find(request.Context(), api.store.DB(), person, id, "reader"); !api.answerFind(response, id, err) {
			return
		}
		api.answerApproval(response, request, person, id, name)
		return
	}
	// A step says its message; reassigning and a due time change the fields an approval is asked with.
	var wanted approvalStartWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	api.approvalTx(response, request, person, func(ctx context.Context, tx *sql.Tx, item *file, role string) (string, error) {
		a, err := api.loadApproval(ctx, tx, item.ID, name)
		if err != nil {
			return "", err
		}
		var mine sql.NullString
		if err := tx.QueryRowContext(ctx, `SELECT response FROM approval_reviewers WHERE approval_id = ? AND reviewer_id = ?`,
			a.id, person.UserID).Scan(&mine); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
		reviewer := mine.Valid
		if method != "comment" && a.status != "IN_PROGRESS" {
			return "", invalid("The approval is no longer in progress.")
		}
		switch method {
		case "approve", "decline":
			if !reviewer {
				return "", forbidden("insufficientFilePermissions", "Only the approval's reviewers can answer it.")
			}
			return a.id, api.answer(ctx, tx, person, item, a, method, wanted.Message)
		case "cancel":
			if !atLeast(role, "writer") && a.initiator != person.UserID {
				return "", forbidden("insufficientFilePermissions", "Only editors can cancel an approval.")
			}
			if err := api.finish(ctx, tx, item, a, "CANCELLED"); err != nil {
				return "", err
			}
			return a.id, api.logApproval(ctx, tx, person, item, a.id, approvalStep{kind: "CANCEL", message: wanted.Message})
		case "comment":
			if strings.TrimSpace(wanted.Message) == "" {
				return "", invalid("A comment needs a message.")
			}
			if !reviewer && a.initiator != person.UserID && !atLeast(role, "commenter") {
				return "", forbidden("insufficientFilePermissions", "The user can't comment on this approval.")
			}
			return a.id, api.logApproval(ctx, tx, person, item, a.id, approvalStep{kind: "COMMENT", message: wanted.Message})
		case "due":
			if !atLeast(role, "writer") && a.initiator != person.UserID {
				return "", forbidden("insufficientFilePermissions", "Only editors can change when an approval is due.")
			}
			return a.id, api.changeDue(ctx, tx, person, item, a, wanted.DueTime)
		case "reassign":
			return a.id, api.reassign(ctx, tx, person, item, role, a, reviewer, wanted, wanted.Message)
		}
		return "", &apiError{status: http.StatusNotFound, reason: "notFound", message: "Not found."}
	})
}

// answer writes a reviewer's approval or refusal: a refusal ends the
// approval, and the last approval completes it and locks the item.
func (api *API) answer(ctx context.Context, tx *sql.Tx, person member, item *file, a *approvalRow, method, message string) error {
	response, kind := "APPROVED", "APPROVE"
	if method == "decline" {
		response, kind = "DECLINED", "DECLINE"
	}
	if _, err := tx.ExecContext(ctx, `UPDATE approval_reviewers SET response = ? WHERE approval_id = ? AND reviewer_id = ?`,
		response, a.id, person.UserID); err != nil {
		return err
	}
	if err := api.logApproval(ctx, tx, person, item, a.id, approvalStep{kind: kind, message: message}); err != nil {
		return err
	}
	if method == "decline" {
		return api.finish(ctx, tx, item, a, "DECLINED")
	}
	var waiting bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM approval_reviewers WHERE approval_id = ? AND response <> 'APPROVED')`,
		a.id).Scan(&waiting); err != nil || waiting {
		return err
	}
	return api.finish(ctx, tx, item, a, "APPROVED")
}

// finish ends an approval: approved, the item is locked on the version
// approved. A lock its asker put on first stays however it ends: it is theirs
// to lift.
func (api *API) finish(ctx context.Context, tx querier, item *file, a *approvalRow, status string) error {
	now := Now()
	if _, err := tx.ExecContext(ctx, `UPDATE approvals SET status = ?, complete_time = ?, modify_time = ?,
		approved_revision_id = CASE WHEN ? = 'APPROVED' THEN (SELECT head_revision_id FROM files WHERE id = ?) END WHERE id = ?`,
		status, now, now, status, item.ID, a.id); err != nil {
		return err
	}
	if err := tell(ctx, tx, notice{user: a.initiator, kind: "approvalResult", file: item.ID, role: status, ref: a.id}); err != nil {
		return err
	}
	if status == "APPROVED" && a.behavior == "RESET_APPROVAL" {
		return setRestrictions(ctx, tx, item.ID, true, restriction{ReadOnly: true, Reason: "approval", User: a.initiator, Time: now})
	}
	return nil
}

func (api *API) reassign(ctx context.Context, tx *sql.Tx, person member, item *file, role string, a *approvalRow,
	reviewer bool, wanted approvalStartWire, message string) error {
	writer := atLeast(role, "writer")
	asked, kind := []string{}, "ADD"
	// Who can't comment on the item is asked of as when it was requested:
	// all of them refused at once, or sent as it is (leafenWithoutAccess).
	shut := []string{}
	pick := func(email string) (string, error) {
		id, err := api.reviewerFor(ctx, tx, person, item, email)
		var refusal *apiError
		if errors.As(err, &refusal) && refusal.reason == reviewerShut {
			shut = append(shut, email)
			return id, nil
		}
		return id, err
	}
	for _, add := range wanted.AddReviewers {
		if !writer {
			return forbidden("insufficientFilePermissions", "Only editors can add reviewers.")
		}
		id, err := pick(add.AddedReviewerEmail)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO approval_reviewers (approval_id, reviewer_id) VALUES (?, ?)`, a.id, id); err != nil {
			return err
		}
		asked = append(asked, id)
	}
	for _, swap := range wanted.ReplaceReviewers {
		added, err := pick(swap.AddedReviewerEmail)
		if err != nil {
			return err
		}
		// Whom the approval names is told by their ID as well as their address.
		removed, known := swap.RemovedReviewerEmail, true
		if strings.Contains(removed, "@") {
			var err error
			if removed, known, err = api.accountOf(ctx, removed); err != nil {
				return err
			}
		}
		if known {
			err = tx.QueryRowContext(ctx, `SELECT reviewer_id FROM approval_reviewers WHERE approval_id = ? AND reviewer_id = ?
				AND response = 'NO_RESPONSE'`, a.id, removed).Scan(&removed)
		} else {
			err = sql.ErrNoRows
		}
		if errors.Is(err, sql.ErrNoRows) {
			return invalid(swap.RemovedReviewerEmail + " isn't a reviewer still to answer.")
		}
		if err != nil {
			return err
		}
		if !writer && !(reviewer && removed == person.UserID) {
			return forbidden("insufficientFilePermissions", "Only editors can reassign another reviewer.")
		}
		if _, err := tx.ExecContext(ctx, `UPDATE approval_reviewers SET reviewer_id = ? WHERE approval_id = ? AND reviewer_id = ?`,
			added, a.id, removed); err != nil {
			return err
		}
		asked, kind = append(asked, added), "REASSIGN"
	}
	if len(shut) > 0 && !wanted.WithoutAccess {
		return about(shutOut(strings.Join(shut, ", ")), shut...)
	}
	// Asked now, they are told as those asked at first were.
	for _, reviewer := range asked {
		if err := tell(ctx, tx, notice{user: reviewer, kind: "approvalRequest", file: item.ID, actor: person.UserID, message: message, ref: a.id}); err != nil {
			return err
		}
	}
	return api.logApproval(ctx, tx, person, item, a.id, approvalStep{kind: kind, message: message, people: asked})
}

// changeDue puts a due time on an approval, or takes it off with none, and
// tells everyone in it.
func (api *API) changeDue(ctx context.Context, tx *sql.Tx, person member, item *file, a *approvalRow, wanted string) error {
	due, err := readDue(wanted)
	if err != nil || due == a.due.String {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE approvals SET due_time = ? WHERE id = ?`, nilIfEmpty(due), a.id); err != nil {
		return err
	}
	step, role := approvalStep{kind: "DUE", due: due}, "DUE"
	if due == "" {
		step, role = approvalStep{kind: "DUE_GONE", due: a.due.String}, "DUEGONE"
	}
	people, err := idsOf(ctx, tx, `SELECT reviewer_id FROM approval_reviewers WHERE approval_id = ? UNION SELECT initiator_id FROM approvals WHERE id = ?`, a.id, a.id)
	if err != nil {
		return err
	}
	for _, one := range people {
		if err := tell(ctx, tx, notice{user: one, kind: "approvalResult", file: item.ID, actor: person.UserID, role: role, ref: a.id}); err != nil {
			return err
		}
	}
	return api.logApproval(ctx, tx, person, item, a.id, step)
}

// contentChanged takes back the approvals given on an item under review
// whose content changed, when its approval asks that.
func (api *API) contentChanged(ctx context.Context, q querier, item *file) error {
	_, err := q.ExecContext(ctx, `UPDATE approval_reviewers SET response = 'NO_RESPONSE' WHERE response = 'APPROVED'
		AND approval_id IN (SELECT id FROM approvals WHERE file_id = ? AND status = 'IN_PROGRESS' AND behavior = 'RESET_APPROVAL')`, item.ID)
	return err
}
