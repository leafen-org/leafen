package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
)

// Approvals, in Google's approvals resource: an editor asks reviewers, who
// must all approve, to approve an item, with a message and a due time,
// locking it first if they wish; a change to its content while it is under
// review takes back the approvals given (RESET_APPROVAL, the default), and
// once all approve it is locked. A reviewer who declines ends it, and so
// does an editor who cancels it.

type approvalRow struct {
	id, fileID, initiator, status, behavior, created, modified string
	completed, due, approvedRevision                           sql.NullString
	lockFile                                                   bool
}

func (api *API) loadApproval(ctx context.Context, q querier, fileID, id string) (*approvalRow, error) {
	var a approvalRow
	err := q.QueryRowContext(ctx, `SELECT id, file_id, initiator_id, status, behavior, create_time, modify_time,
		complete_time, due_time, approved_revision_id, lock_file FROM approvals WHERE file_id = ? AND id = ?`, fileID, id).Scan(
		&a.id, &a.fileID, &a.initiator, &a.status, &a.behavior, &a.created, &a.modified, &a.completed, &a.due,
		&a.approvedRevision, &a.lockFile)
	return &a, err
}

// resource is the approval as Google's resource, with Leafen's log of what
// was said and done beside it (contracts/drive-approvals-wire.json).
func (api *API) approvalResource(ctx context.Context, q querier, person member, a *approvalRow) (approvalWire, error) {
	resource := approvalWire{Kind: "drive#approval", ApprovalID: a.id, TargetFileID: a.fileID,
		CreateTime: a.created, ModifyTime: a.modified, Status: a.status, FileContentChangeBehavior: a.behavior,
		Initiator: api.userRecordByID(ctx, q, a.initiator, person), CompleteTime: a.completed.String, DueTime: a.due.String,
		ApprovedRevisionID: a.approvedRevision.String}
	rows, err := q.QueryContext(ctx, `SELECT reviewer_id, response FROM approval_reviewers WHERE approval_id = ? ORDER BY rowid`, a.id)
	if err != nil {
		return resource, err
	}
	type pair struct{ id, response string }
	var reviewers []pair
	for rows.Next() {
		var p pair
		if err := rows.Scan(&p.id, &p.response); err != nil {
			rows.Close()
			return resource, err
		}
		reviewers = append(reviewers, p)
	}
	rows.Close()
	resource.ReviewerResponses = []reviewerResponseWire{}
	for _, p := range reviewers {
		resource.ReviewerResponses = append(resource.ReviewerResponses, reviewerResponseWire{Kind: "drive#reviewerResponse",
			Reviewer: api.userRecordByID(ctx, q, p.id, person), Response: p.response})
	}
	logRows, err := q.QueryContext(ctx, `SELECT time, user_id, kind, message, people, due_time FROM approval_log WHERE approval_id = ? ORDER BY id`, a.id)
	if err != nil {
		return resource, err
	}
	type entry struct{ when, who, kind, message, people, due string }
	var entries []entry
	for logRows.Next() {
		var e entry
		if err := logRows.Scan(&e.when, &e.who, &e.kind, &e.message, &e.people, &e.due); err != nil {
			logRows.Close()
			return resource, err
		}
		entries = append(entries, e)
	}
	logRows.Close()
	resource.Log = []approvalLogEntryWire{}
	for _, e := range entries {
		told := approvalLogEntryWire{Time: e.when, Kind: e.kind, Message: e.message, User: api.userRecordByID(ctx, q, e.who, person), DueTime: e.due}
		var asked []string
		if json.Unmarshal([]byte(e.people), &asked) == nil && len(asked) > 0 {
			for _, id := range asked {
				told.Reviewers = append(told.Reviewers, api.userRecordByID(ctx, q, id, person))
			}
		}
		resource.Log = append(resource.Log, told)
	}
	return resource, nil
}

// userRecordByID is an account as the API names one: by what the drive keeps
// of its members, or, for one who hasn't opened it, as the server knows them.
func (api *API) userRecordByID(ctx context.Context, q querier, id string, person member) driveUserWire {
	var name, email string
	_ = q.QueryRowContext(ctx, `SELECT display_name, email_address FROM members WHERE user_id = ?`, id).Scan(&name, &email)
	if name == "" && email == "" && api.checks.Accounts != nil {
		accounts, _ := api.checks.Accounts(ctx, account.AccountsWanted{IDs: []string{id}, Most: 1})
		for _, each := range accounts {
			name, email = each.Name, each.Email
		}
	}
	return user(id, name, email, person)
}

// reviewerShut is why someone who can't comment on a file isn't asked to
// approve it without a word: one who may only view it is asked of too, and who
// asks shares it with them, opens it wider or sends it as it is
// (leafenWithoutAccess).
const reviewerShut = "reviewerNeedsAccess"

func shutOut(who string) error {
	return &apiError{status: http.StatusForbidden, reason: reviewerShut, message: who + " can't comment on this file; share it with them as a commenter first."}
}

// reviewerFor is the member an address, or an ID the drive suggested
// (personFor), names — with the refusal shutOut where they can't comment on
// the item.
func (api *API) reviewerFor(ctx context.Context, q querier, person member, item *file, email string) (string, error) {
	id, found, err := api.personFor(ctx, person, email)
	if err != nil {
		return "", err
	}
	if !found {
		return "", about(invalid("No one in the organization has the address "+email+"."), email)
	}
	reviewer := member{organizationID: person.organizationID}
	reviewer.UserID = id
	role, err := api.role(ctx, q, reviewer, item)
	if err != nil {
		return "", err
	}
	if !atLeast(role, "commenter") {
		return id, about(shutOut(email), email)
	}
	return id, nil
}

// approvalsTold are the steps of an approval the item's history tells too.
var approvalsTold = []string{"START", "APPROVE", "DECLINE", "CANCEL"}

// approvalStep is a step of an approval: its kind, what was said with it,
// whom it asked, and the due time it put on or took off.
type approvalStep struct {
	kind, message, due string
	people             []string
}

// logApproval writes a step of an approval in its log.
func (api *API) logApproval(ctx context.Context, q querier, person member, item *file, id string, step approvalStep) error {
	kind := step.kind
	if slices.Contains(approvalsTold, kind) {
		told := map[string]any{"event": kind}
		if kind == "APPROVE" {
			// The last one's approval completes it.
			var waiting bool
			if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM approval_reviewers WHERE approval_id = ? AND response <> 'APPROVED')`, id).
				Scan(&waiting); err != nil {
				return err
			}
			told["completed"] = !waiting
		}
		if err := api.record(ctx, q, person, item, "leafenApproval", told); err != nil {
			return err
		}
	}
	now := Now()
	if _, err := q.ExecContext(ctx, `INSERT INTO approval_log (approval_id, time, user_id, kind, message, people, due_time) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, now, person.UserID, kind, step.message, listed(step.people), step.due); err != nil {
		return err
	}
	_, err := q.ExecContext(ctx, `UPDATE approvals SET modify_time = ? WHERE id = ?`, now, id)
	return err
}

// startApproval answers approvals.start.
func (api *API) startApproval(response http.ResponseWriter, request *http.Request, person member) {
	var wanted approvalStartWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	api.approvalTx(response, request, person, func(ctx context.Context, tx *sql.Tx, item *file, role string) (string, error) {
		if !atLeast(role, "writer") {
			return "", forbidden("insufficientFilePermissions", "Only editors can ask for an approval.")
		}
		if item.isFolder() || item.isShortcut() {
			return "", invalid("Only files can be approved.")
		}
		if allowed, err := api.approvalsAllowed(ctx, person.UserID, item); err != nil {
			return "", err
		} else if !allowed {
			return "", forbidden("domainPolicy", "Approvals are turned off for this user.")
		}
		if len(wanted.ReviewerEmails) == 0 {
			return "", invalid("An approval needs at least one reviewer.")
		}
		var open bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM approvals WHERE file_id = ? AND status = 'IN_PROGRESS')`, item.ID).Scan(&open); err != nil {
			return "", err
		}
		if open {
			return "", invalid("The file already has an approval in progress.")
		}
		behavior := wanted.FileContentChangeBehavior
		switch behavior {
		case "", "FILE_CONTENT_CHANGE_BEHAVIOR_UNSPECIFIED":
			behavior = "RESET_APPROVAL"
		case "RESET_APPROVAL", "NO_APPROVAL_ACTION":
		default:
			return "", invalid("Invalid value for fileContentChangeBehavior.")
		}
		due, err := readDue(wanted.DueTime)
		if err != nil {
			return "", err
		}
		id, now := NewID(), Now()
		if _, err := tx.ExecContext(ctx, `INSERT INTO approvals (id, file_id, initiator_id, status, behavior, lock_file, create_time, modify_time, due_time)
			VALUES (?, ?, ?, 'IN_PROGRESS', ?, ?, ?, ?, ?)`, id, item.ID, person.UserID, behavior, boolInt(wanted.LockFile), now, now, nilIfEmpty(due)); err != nil {
			return "", err
		}
		reviewers := make([]string, 0, len(wanted.ReviewerEmails))
		shut := []string{}
		for _, email := range wanted.ReviewerEmails {
			reviewer, err := api.reviewerFor(ctx, tx, person, item, email)
			var refusal *apiError
			if errors.As(err, &refusal) && refusal.reason == reviewerShut {
				shut = append(shut, email)
			} else if err != nil {
				return "", err
			}
			reviewers = append(reviewers, reviewer)
		}
		if len(shut) > 0 && !wanted.WithoutAccess {
			// All of them at once, for who asks to settle once.
			return "", about(shutOut(strings.Join(shut, ", ")), shut...)
		}
		for _, reviewer := range reviewers {
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO approval_reviewers (approval_id, reviewer_id) VALUES (?, ?)`, id, reviewer); err != nil {
				return "", err
			}
			if err := tell(ctx, tx, notice{user: reviewer, kind: "approvalRequest", file: item.ID, actor: person.UserID,
				message: wanted.Message, ref: id}); err != nil {
				return "", err
			}
		}
		// Locked first, it is the asker's own lock: told in the item's history,
		// the item's last change, and kept however the approval ends.
		if wanted.LockFile {
			if err := setRestrictions(ctx, tx, item.ID, true, restriction{ReadOnly: true, User: person.UserID, Time: now}); err != nil {
				return "", err
			}
			if locked, _ := item.locked(); !locked {
				if err := api.record(ctx, tx, person, item, "leafenLock", map[string]any{"locked": true}); err != nil {
					return "", err
				}
			}
			if err := modifiedNow(ctx, tx, person, item); err != nil {
				return "", err
			}
		}
		return id, api.logApproval(ctx, tx, person, item, id, approvalStep{kind: "START", message: wanted.Message, due: due, people: reviewers})
	})
}

// readDue reads when an approval is asked for by, "" for no such time.
func readDue(text string) (string, error) {
	if text == "" {
		return "", nil
	}
	when, err := time.Parse(time.RFC3339, text)
	if err != nil || when.Before(time.Now()) {
		return "", invalid("The due time must be a time to come.")
	}
	return when.UTC().Format(timeLayout), nil
}

// approvalTx runs an approval's change in one transaction on the item the
// request names, and answers the approval after it.
func (api *API) approvalTx(response http.ResponseWriter, request *http.Request, person member,
	work func(context.Context, *sql.Tx, *file, string) (string, error)) {
	id := request.PathValue("fileId")
	ctx := request.Context()
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	defer tx.Rollback()
	item, role, err := api.find(ctx, tx, person, id, "reader")
	if !api.answerFind(response, id, err) {
		return
	}
	approvalID, err := work(ctx, tx, item, role)
	if err == nil {
		err = noteChange(ctx, tx, item.ID)
	}
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			err = &apiError{status: http.StatusNotFound, reason: "notFound", message: "Approval not found."}
		}
		writeFailure(response, err)
		return
	}
	if err := tx.Commit(); err != nil {
		writeBackendError(response, err)
		return
	}
	api.answerApproval(response, request, person, item.ID, approvalID)
}

func (api *API) answerApproval(response http.ResponseWriter, request *http.Request, person member, fileID, id string) {
	ctx := request.Context()
	db := api.store.DB()
	a, err := api.loadApproval(ctx, db, fileID, id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(response, http.StatusNotFound, "notFound", "Approval not found: "+id+".")
		return
	}
	var resource approvalWire
	if err == nil {
		resource, err = api.approvalResource(ctx, db, person, a)
	}
	if err != nil {
		writeBackendError(response, err)
		return
	}
	writeFields(response, fieldsOr(request, "*"), resource)
}

// fieldsOr is the fields a request asks for, or all when it names none.
func fieldsOr(request *http.Request, all string) string {
	if fields := request.URL.Query().Get("fields"); fields != "" {
		return fields
	}
	return all
}

func (api *API) listApprovals(response http.ResponseWriter, request *http.Request, person member) {
	size, offset, ok := pageOf(response, request, 100)
	if !ok {
		return
	}
	id := request.PathValue("fileId")
	ctx := request.Context()
	db := api.store.DB()
	item, _, err := api.find(ctx, db, person, id, "reader")
	if !api.answerFind(response, id, err) {
		return
	}
	rows, err := db.QueryContext(ctx, `SELECT id FROM approvals WHERE file_id = ? ORDER BY create_time DESC LIMIT ? OFFSET ?`, item.ID, size+1, offset)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	var ids []string
	for rows.Next() {
		var next string
		if err := rows.Scan(&next); err != nil {
			rows.Close()
			writeBackendError(response, err)
			return
		}
		ids = append(ids, next)
	}
	rows.Close()
	answer := approvalListWire{Kind: "drive#approvalList", Items: []approvalWire{}}
	if len(ids) > size {
		ids = ids[:size]
		answer.NextPageToken = strconv.Itoa(offset + size)
	}
	for _, approvalID := range ids {
		a, err := api.loadApproval(ctx, db, item.ID, approvalID)
		var resource approvalWire
		if err == nil {
			resource, err = api.approvalResource(ctx, db, person, a)
		}
		if err != nil {
			writeBackendError(response, err)
			return
		}
		answer.Items = append(answer.Items, resource)
	}
	writeFields(response, fieldsOr(request, "*"), answer)
}
