package v3

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
)

// inbox answers inbox.list, Leafen's inbox resource for the Activity page
// (contracts/drive-inbox-wire.json): what still asks the person's
// attention, newest first, in pages. The first page starts with every
// request still open — for access to their items, for their approval —
// however old; then the other notices, each page taking the next ones after
// the last it gave (pageToken), as many as fill it once those about items
// the person can no longer see are left out.
func (api *API) inbox(response http.ResponseWriter, request *http.Request, person member) {
	ctx := request.Context()
	db := api.store.DB()
	values := request.URL.Query()
	size := 100
	if text := values.Get("pageSize"); text != "" {
		parsed, err := strconv.Atoi(text)
		if err != nil || parsed < 1 || parsed > 200 {
			writeInvalid(response, "Invalid value for pageSize.")
			return
		}
		size = parsed
	}
	afterTime, afterID, paged := strings.Cut(values.Get("pageToken"), "|")
	if values.Get("pageToken") != "" && (!paged || afterTime == "" || afterID == "") {
		writeInvalid(response, "Invalid pageToken.")
		return
	}
	type row struct {
		id, kind, fileID, role, subject, message, when, name, email string
		ref, actor                                                  sql.NullString
	}
	// read is the person's notices that where says, newest first, at most limit of them (-1: all).
	read := func(where string, limit int, args ...any) ([]row, error) {
		rows, err := db.QueryContext(ctx, `SELECT n.id, n.kind, n.file_id, n.role, n.subject, n.message, n.ref_id, n.created_time, n.actor_id,
			COALESCE(m.display_name, ''), COALESCE(m.email_address, '')
			FROM notifications n LEFT JOIN members m ON m.user_id = n.actor_id
			WHERE n.user_id = ? AND `+where+` ORDER BY n.created_time DESC, n.id DESC LIMIT ?`, append(append([]any{person.UserID}, args...), limit)...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var all []row
		for rows.Next() {
			var r row
			if err := rows.Scan(&r.id, &r.kind, &r.fileID, &r.role, &r.subject, &r.message, &r.ref, &r.when, &r.actor, &r.name, &r.email); err != nil {
				return nil, err
			}
			all = append(all, r)
		}
		return all, rows.Err()
	}
	items, held := []inboxItemWire{}, api.rolesOf(db, person)
	add := func(r row) error {
		item, role, err := api.find(ctx, db, person, r.fileID, "reader")
		shut := errors.Is(err, errNotFound) || errors.Is(err, errInsufficient)
		if shut && (r.kind == "letter" || r.kind == "approvalRequest") {
			// Someone named this item to them, as the notice's mail does: its
			// name, and where to ask for access.
			item, err = loadFile(ctx, db, person, r.fileID)
			shut = errors.Is(err, sql.ErrNoRows)
		}
		if shut {
			return nil
		}
		if err != nil {
			return err
		}
		if item.SpamSince.Valid || role == "" && item.Trashed {
			return nil
		}
		// The page holds files, and what asks something of the person: a folder
		// shared with them, a shared drive they joined among them, is in Shared
		// with me alone; a comment naming someone who can only view asks
		// nothing of them there.
		if r.kind == "share" && item.MimeType == FolderType || r.kind == "comment" && !atLeast(role, "commenter") {
			return nil
		}
		var file any = item.named()
		if role != "" {
			if file, err = api.resourceOf(ctx, person, item, role, held); err != nil {
				return err
			}
		}
		one := inboxItemWire{ID: r.id, Kind: r.kind, RefID: r.ref.String, Role: r.role, Subject: r.subject, Message: r.message, Time: r.when,
			Actor: user(r.actor.String, r.name, r.email, person), File: file}
		if r.kind == "restore" {
			one.Message, one.Restored = "", restoredOf(r.message)
		}
		if r.kind == "accessRequest" {
			if proposal, err := api.loadProposal(ctx, db, r.ref.String); err == nil {
				one.For = proposal.forWhom()
			}
		}
		items = append(items, one)
		return nil
	}
	if !paged {
		open, err := read(`(n.kind = 'accessRequest' AND n.ref_id IN (SELECT id FROM access_proposals WHERE resolved_time IS NULL)
			OR n.kind = 'approvalRequest' AND n.ref_id IN (SELECT id FROM approvals WHERE status = 'IN_PROGRESS')
			OR n.kind = 'templateRequest' AND n.file_id IN (SELECT file_id FROM templates WHERE status = 'PENDING')
			OR n.kind = 'signatureRequest' AND EXISTS (SELECT 1 FROM signature_signers s JOIN signature_requests q ON q.file_id = s.file_id
				WHERE s.file_id = n.file_id AND q.status = 'PENDING' AND s.user_id = n.user_id AND s.status = 'PENDING'))`, -1)
		if err == nil {
			for _, r := range open {
				if err = add(r); err != nil {
					break
				}
			}
		}
		if err != nil {
			writeBackendError(response, err)
			return
		}
	}
	// The other notices, after the page token's, read a batch at a time until the page is full.
	var answer inboxWire
	for filled := 0; filled < size; {
		// A letter's copy to its writer is mail alone (letters.go), and so is
		// what tells a file was edited (edit_notices.go), and a request of
		// theirs turned down: the page lists none of them. Of comments, those
		// that ask something of the person and are still open: a comment they
		// are only told of isn't listed. An item shared with them is listed
		// once, by the latest share: shared again, or after it was taken back,
		// it doesn't show twice.
		batch, err := read(`n.kind NOT IN ('accessRequest', 'approvalRequest', 'templateRequest', 'signatureRequest', 'signatureReminder', 'edit', 'accessDenied')
			AND (n.kind <> 'letter' OR n.actor_id IS NOT NULL)
			AND (n.kind <> 'comment' OR n.role <> 'commented' AND n.ref_id IN (SELECT id FROM comments WHERE resolved = 0 AND deleted = 0))
			AND (n.kind <> 'share' OR NOT EXISTS (SELECT 1 FROM notifications l WHERE l.file_id = n.file_id AND l.user_id = n.user_id AND l.kind = 'share'
				AND (l.created_time > n.created_time OR l.created_time = n.created_time AND l.id > n.id)))
			AND (? = '' OR n.created_time < ? OR n.created_time = ? AND n.id < ?)`, size-filled+1,
			afterTime, afterTime, afterTime, afterID)
		if err != nil {
			writeBackendError(response, err)
			return
		}
		more := len(batch) > size-filled
		if more {
			batch = batch[:size-filled]
		}
		for _, r := range batch {
			before := len(items)
			if err := add(r); err != nil {
				writeBackendError(response, err)
				return
			}
			filled += len(items) - before
			afterTime, afterID = r.when, r.id
		}
		if !more {
			break
		}
		if filled >= size {
			answer.NextPageToken = afterTime + "|" + afterID
		}
	}
	answer.Items = items
	writeJSON(response, http.StatusOK, written(answer))
}
