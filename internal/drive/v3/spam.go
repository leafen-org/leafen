package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"
)

// Blocking people and reporting what they share: for what comes from someone
// outside the organization, or to a guest from anyone — people of one
// organization settle it among themselves, or with its administrator, so
// neither is offered between them (apart).
//
// Reported, an item goes in the reporter's spam: it shows there alone, no
// more in any list, search or folder of theirs, until they say it isn't, and
// after spamKept it goes from their spam with the access they were given on
// it. Blocked, a person and who blocked them reach nothing of the other's
// and share nothing with each other (blockedBetween). What these take and
// answer, contracts/drive-spam-wire.json writes.

// spamKept is how long an item stays in someone's spam.
const spamKept = 30 * 24 * time.Hour

// reportReasons are what an item is reported for.
var reportReasons = map[string]bool{"spam": true, "intimate": true, "offensive": true, "harmful": true, "illegal": true}

// reportable is an item the person may report: someone's of theirs they see,
// who isn't of one organization with them.
func (api *API) reportable(ctx context.Context, q querier, person member, id string) (*file, error) {
	item, _, err := api.find(ctx, q, person, id, "reader")
	if err != nil {
		return nil, err
	}
	apart, err := api.apart(ctx, person.UserID, item.Owner.String)
	if err == nil && !apart {
		err = forbidden("insufficientFilePermissions", "Only an item someone outside the organization shared can be reported.")
	}
	return item, err
}

// reportFile puts an item in the person's spam, keeping what they reported
// it for, and blocks its owner when they ask that too.
func (api *API) reportFile(response http.ResponseWriter, request *http.Request, person member) {
	var wanted reportWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	if !reportReasons[wanted.Reason] {
		writeInvalid(response, "A report needs its reason: spam, intimate, offensive, harmful or illegal.")
		return
	}
	id := request.PathValue("fileId")
	ctx := request.Context()
	err := inTransaction(ctx, api.store.DB(), func(tx querier) error {
		item, err := api.reportable(ctx, tx, person, id)
		if err != nil {
			return err
		}
		now := Now()
		if _, err := tx.ExecContext(ctx, `INSERT INTO spam_reports (id, file_id, title, owner_id, reporter_id, reason, reported_time) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			NewID(), item.ID, item.Name, item.Owner, person.UserID, wanted.Reason, now); err != nil {
			return err
		}
		if err := keepState(ctx, tx, item.ID, person.UserID, "spam_time", now); err != nil {
			return err
		}
		if wanted.Block {
			return block(ctx, tx, person.UserID, item.Owner.String)
		}
		return nil
	})
	if !api.answerRefused(response, id, err) {
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

// block keeps that a person blocked someone, whose open requests to them, and
// theirs to the other, end with it.
func block(ctx context.Context, q querier, userID, other string) error {
	now := Now()
	if _, err := q.ExecContext(ctx, `INSERT OR IGNORE INTO blocked_people (user_id, blocked_id, blocked_time) VALUES (?, ?, ?)`, userID, other, now); err != nil {
		return err
	}
	_, err := q.ExecContext(ctx, `UPDATE access_proposals SET resolved_time = ?1, resolution = 'denied' WHERE resolved_time IS NULL AND EXISTS (
		SELECT 1 FROM files f WHERE f.id = access_proposals.file_id AND (f.owner_id = ?2 AND requester_id = ?3 OR f.owner_id = ?3 AND requester_id = ?2))`,
		now, userID, other)
	return err
}

// listBlocked answers whom the person blocked.
func (api *API) listBlocked(response http.ResponseWriter, request *http.Request, person member) {
	rows, err := api.store.DB().QueryContext(request.Context(), `SELECT b.blocked_id, COALESCE(m.display_name, ''), COALESCE(m.email_address, '')
		FROM blocked_people b LEFT JOIN members m ON m.user_id = b.blocked_id WHERE b.user_id = ? ORDER BY b.blocked_time DESC`, person.UserID)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	defer rows.Close()
	list := []driveUserWire{}
	for rows.Next() {
		var id, name, email string
		if err := rows.Scan(&id, &name, &email); err != nil {
			writeBackendError(response, err)
			return
		}
		list = append(list, user(id, name, email, person))
	}
	writeJSON(response, http.StatusOK, written(blockedListWire{Kind: "drive#blockedList", People: list}))
}

// blockPerson blocks the owner of an item someone shared with the person.
func (api *API) blockPerson(response http.ResponseWriter, request *http.Request, person member) {
	var wanted blockWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	if wanted.FileID == "" {
		writeInvalid(response, "Blocking someone needs fileId, an item of theirs.")
		return
	}
	ctx := request.Context()
	err := inTransaction(ctx, api.store.DB(), func(tx querier) error {
		item, err := api.reportable(ctx, tx, person, wanted.FileID)
		if err != nil {
			return err
		}
		return block(ctx, tx, person.UserID, item.Owner.String)
	})
	if !api.answerRefused(response, wanted.FileID, err) {
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

func (api *API) unblockPerson(response http.ResponseWriter, request *http.Request, person member) {
	if _, err := api.store.DB().ExecContext(request.Context(), `DELETE FROM blocked_people WHERE user_id = ? AND blocked_id = ?`,
		person.UserID, request.PathValue("personId")); err != nil {
		writeBackendError(response, err)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

// deleteSpam takes an item out of the person's spam for good — every one,
// with none named: what they were given on it goes, and it shows nowhere of theirs
// unless it is shared with them again. The item itself is its owner's.
func (api *API) deleteSpam(response http.ResponseWriter, request *http.Request, person member) {
	ctx := request.Context()
	which, args := ``, []any{person.UserID}
	if id := request.PathValue("fileId"); id != "" {
		which, args = ` AND file_id = ?`, append(args, id)
	}
	err := inTransaction(ctx, api.store.DB(), func(tx querier) error {
		ids, err := idsOf(ctx, tx, `SELECT file_id FROM file_user_state WHERE user_id = ? AND spam_time IS NOT NULL`+which, args...)
		if err != nil {
			return err
		}
		if len(ids) == 0 && which != "" {
			return errNotFound
		}
		return letSpamGo(ctx, tx, `s.user_id = ?`, person.UserID, listed(ids))
	})
	if !api.answerRefused(response, request.PathValue("fileId"), err) {
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

// letSpamGo lets the items with these IDs out of the spam of those whose
// spam s the condition picks by its one value: their own permissions on
// them, and what they kept of them but that they removed it.
func letSpamGo(ctx context.Context, q querier, which, value, ids string) error {
	if _, err := q.ExecContext(ctx, `DELETE FROM permissions WHERE type = 'user' AND file_id IN (SELECT value FROM json_each(?)) AND EXISTS (
		SELECT 1 FROM file_user_state s WHERE s.file_id = permissions.file_id AND s.user_id = permissions.user_id AND s.spam_time IS NOT NULL AND `+which+`)`,
		ids, value); err != nil {
		return err
	}
	_, err := q.ExecContext(ctx, `UPDATE file_user_state AS s SET spam_time = NULL, starred = 0, shared_with_me_time = NULL, removed = 1
		WHERE s.spam_time IS NOT NULL AND s.file_id IN (SELECT value FROM json_each(?)) AND `+which, ids, value)
	return err
}

// purgeSpam lets go what has been in someone's spam its thirty days.
func (api *API) purgeSpam(ctx context.Context, now time.Time) error {
	before := now.Add(-spamKept).UTC().Format(timeLayout)
	return api.inWrites(ctx, func(size int) ([]string, error) {
		return idsOf(ctx, api.store.DB(), `SELECT DISTINCT file_id FROM file_user_state WHERE spam_time IS NOT NULL AND spam_time < ? LIMIT ?`, before, size)
	}, func(tx *sql.Tx, ids string) error {
		return letSpamGo(ctx, tx, `s.spam_time < ?`, before, ids)
	})
}

// fromOutside marks, in an item's resource, one whose owner the person may
// block and that they may report, and one whose owner, someone else, is
// outside the organization.
func (api *API) fromOutside(ctx context.Context, person member, item *file, resource *fileWire) (err error) {
	if resource.LeafenFromOutside, err = api.apart(ctx, person.UserID, item.Owner.String); err != nil || item.Owner.String == person.UserID {
		return err
	}
	resource.LeafenOwnerOutside, err = api.isOutside(ctx, item.Owner.String)
	return err
}

// namedOnly says whether a person sees an item's name and no more: a folder
// whose access is limited, in a folder they see, shown there greyed, with the
// way to ask for access.
func (api *API) namedOnly(ctx context.Context, held *roles, item *file) (bool, error) {
	if !item.isFolder() || !item.InheritedOff || !item.Parent.Valid || item.Trashed {
		return false, nil
	}
	// An app's folder shows its name to those it is given to alone.
	if placed, _, err := held.api.placeRole(ctx, held.q, held.person, item); err != nil || placed {
		return false, err
	}
	above, err := held.on(ctx, item.Parent.String)
	return above.role != "", err
}

// loadNamed is an item a person sees the name of alone, for the one method
// that answers with it.
func (api *API) loadNamed(ctx context.Context, q querier, person member, id string) (*file, error) {
	item, err := loadFile(ctx, q, person, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	named, err := api.namedOnly(ctx, api.rolesOf(q, person), item)
	if err == nil && !named {
		err = errNotFound
	}
	return item, err
}
