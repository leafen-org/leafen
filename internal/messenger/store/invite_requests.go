package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// InviteRequest is someone a member asks the administrators to invite.
type InviteRequest struct {
	ID, Workspace, Email, Role string
	Channels                   []int64
	Reason                     string
	RequestedBy, CreatedAt     int64
	// GuestUntil is when a guest it asks for stops being one (0 for good).
	GuestUntil int64
	// Decision is "approved", "denied" or "" while it waits.
	Decision             string
	DecidedBy, DecidedAt int64
}

// AskInvite keeps a request; one that waits for the same address is asked
// anew as it says now.
func (w *Writer) AskInvite(one InviteRequest) error {
	channels, err := json.Marshal(append([]int64{}, one.Channels...))
	if err != nil {
		return err
	}
	if _, err := w.exec(`DELETE FROM invite_requests WHERE workspace = ? AND email = ? AND decision IS NULL`, one.Workspace, one.Email); err != nil {
		return err
	}
	_, err = w.exec(`INSERT INTO invite_requests (id, workspace, email, role, channels, reason, requested_by, created_at, guest_until)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, one.ID, one.Workspace, one.Email, one.Role, string(channels), one.Reason, one.RequestedBy, one.CreatedAt, one.GuestUntil)
	return err
}

// DecideInvite notes what became of one that waits, ErrNotFound for none.
func (w *Writer) DecideInvite(workspace, id, decision string, by int64, at time.Time) error {
	result, err := w.exec(`UPDATE invite_requests SET decision = ?, decided_by = ?, decided_at = ? WHERE workspace = ? AND id = ? AND decision IS NULL`, decision, by, at.Unix(), workspace, id)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrNotFound)
	}
	return nil
}

const inviteRequestColumns = `SELECT id, workspace, email, role, channels, reason, ifnull(requested_by, 0), created_at,
	ifnull(decision, ''), ifnull(decided_by, 0), ifnull(decided_at, 0), guest_until FROM invite_requests`

func scanInviteRequest(scan func(...any) error) (InviteRequest, error) {
	one, channels := InviteRequest{}, ""
	if err := scan(&one.ID, &one.Workspace, &one.Email, &one.Role, &channels, &one.Reason, &one.RequestedBy, &one.CreatedAt, &one.Decision, &one.DecidedBy, &one.DecidedAt,
		&one.GuestUntil); err != nil {
		return one, err
	}
	return one, json.Unmarshal([]byte(channels), &one.Channels)
}

// InviteRequests are a workspace's of a decision ("" for those that wait),
// the latest first.
func (store *Store) InviteRequests(ctx context.Context, workspace, decision string, after, limit int) ([]InviteRequest, error) {
	rows, err := store.db.QueryContext(ctx, inviteRequestColumns+` WHERE workspace = ? AND ifnull(decision, '') = ? ORDER BY created_at DESC, id LIMIT ? OFFSET ?`, workspace, decision, limit, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []InviteRequest{}
	for rows.Next() {
		one, err := scanInviteRequest(rows.Scan)
		if err != nil {
			return nil, err
		}
		list = append(list, one)
	}
	return list, rows.Err()
}

// InviteRequestByID is one, ErrNotFound for none.
func (store *Store) InviteRequestByID(ctx context.Context, workspace, id string) (InviteRequest, error) {
	one, err := scanInviteRequest(store.db.QueryRowContext(ctx, inviteRequestColumns+` WHERE workspace = ? AND id = ?`, workspace, id).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return one, err
}

// RequestCard is a line that told an administrator of a request: a message.
type RequestCard struct {
	Conversation int64 `json:"conversation"`
	TS           int64 `json:"ts"`
}

// KeepRequestCards notes the lines that told of a request.
func (w *Writer) KeepRequestCards(workspace, id string, cards []RequestCard) error {
	raw, err := json.Marshal(append([]RequestCard{}, cards...))
	if err != nil {
		return err
	}
	_, err = w.exec(`UPDATE invite_requests SET cards = ? WHERE workspace = ? AND id = ?`, string(raw), workspace, id)
	return err
}

// RequestCards are the lines that told of a request.
func (store *Store) RequestCards(ctx context.Context, workspace, id string) ([]RequestCard, error) {
	raw := ""
	err := store.db.QueryRowContext(ctx, `SELECT cards FROM invite_requests WHERE workspace = ? AND id = ?`, workspace, id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	cards := []RequestCard{}
	if err == nil {
		err = json.Unmarshal([]byte(raw), &cards)
	}
	return cards, err
}
