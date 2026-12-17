package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// AppPolicy is what the administrators of a workspace said of an app, or a
// member's asking them for it.
type AppPolicy struct {
	ID                  int64
	Org, Workspace, App string
	// Scopes are those the app was asked, or said yes to, with.
	Scopes []string
	// Status is "requested", "approved", "restricted" or "canceled".
	Status                 string
	RequestedBy, CreatedAt int64
	Reason                 string
	DecidedBy, DecidedAt   int64
}

// AskApp keeps a member's request for an app, in place of one of theirs
// that waits.
func (w *Writer) AskApp(one AppPolicy) error {
	scopes, err := json.Marshal(append([]string{}, one.Scopes...))
	if err != nil {
		return err
	}
	if _, err := w.exec(`DELETE FROM app_policies WHERE workspace = ? AND app = ? AND requested_by = ? AND status = 'requested'`, one.Workspace, one.App, one.RequestedBy); err != nil {
		return err
	}
	_, err = w.exec(`INSERT INTO app_policies (org, workspace, app, scopes, status, requested_by, request_reason, created_at) VALUES (?, ?, ?, ?, 'requested', ?, ?, ?)`,
		one.Org, one.Workspace, one.App, string(scopes), one.RequestedBy, one.Reason, one.CreatedAt)
	return err
}

// DecideApp notes what the administrators say of an app from now on, in
// place of what they said before, and answers whoever asked; "" is nothing,
// as before they said any.
func (w *Writer) DecideApp(one AppPolicy) error {
	if _, err := w.exec(`DELETE FROM app_policies WHERE workspace = ? AND app = ? AND status != 'canceled'`, one.Workspace, one.App); err != nil || one.Status == "" {
		return err
	}
	scopes, err := json.Marshal(append([]string{}, one.Scopes...))
	if err != nil {
		return err
	}
	var asked any
	if one.RequestedBy != 0 {
		asked = one.RequestedBy
	}
	_, err = w.exec(`INSERT INTO app_policies (org, workspace, app, scopes, status, requested_by, request_reason, decided_by, decided_at, created_at) VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?9)`,
		one.Org, one.Workspace, one.App, string(scopes), one.Status, asked, one.Reason, one.DecidedBy, one.DecidedAt)
	return err
}

// CancelApp takes a request back, ErrNotFound for none that waits.
func (w *Writer) CancelApp(workspace string, id, by int64, at time.Time) error {
	result, err := w.exec(`UPDATE app_policies SET status = 'canceled', decided_by = ?, decided_at = ? WHERE workspace = ? AND id = ? AND status = 'requested'`, by, at.Unix(), workspace, id)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrNotFound)
	}
	return nil
}

const appPolicyColumns = `SELECT id, org, ifnull(workspace, ''), app, scopes, status, ifnull(requested_by, 0), created_at,
	request_reason, ifnull(decided_by, 0), ifnull(decided_at, 0) FROM app_policies`

func scanAppPolicy(scan func(...any) error) (AppPolicy, error) {
	one, scopes := AppPolicy{}, ""
	if err := scan(&one.ID, &one.Org, &one.Workspace, &one.App, &scopes, &one.Status, &one.RequestedBy, &one.CreatedAt, &one.Reason, &one.DecidedBy, &one.DecidedAt); err != nil {
		return one, err
	}
	if scopes == "" {
		return one, nil
	}
	return one, json.Unmarshal([]byte(scopes), &one.Scopes)
}

// AppPolicyOf is what the administrators said of an app, its Status "" when
// they said nothing.
func (store *Store) AppPolicyOf(ctx context.Context, workspace, app string) (AppPolicy, error) {
	one, err := scanAppPolicy(store.db.QueryRowContext(ctx, appPolicyColumns+` WHERE workspace = ? AND app = ? AND status IN ('approved', 'restricted') ORDER BY id DESC LIMIT 1`, workspace, app).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return AppPolicy{}, nil
	}
	return one, err
}

// AppRequest is a request that waits, ErrNotFound for none.
func (store *Store) AppRequest(ctx context.Context, workspace string, id int64) (AppPolicy, error) {
	one, err := scanAppPolicy(store.db.QueryRowContext(ctx, appPolicyColumns+` WHERE workspace = ? AND id = ? AND status = 'requested'`, workspace, id).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return one, err
}

// AppRequestOf is whether someone's request for an app waits.
func (store *Store) AppRequestOf(ctx context.Context, workspace, app string, user int64) (bool, error) {
	var waits bool
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM app_policies WHERE workspace = ? AND app = ? AND requested_by = ? AND status = 'requested')`, workspace, app, user).Scan(&waits)
	return waits, err
}

// AppPolicies are a workspace's of one status, the latest first.
func (store *Store) AppPolicies(ctx context.Context, workspace, status string, after, limit int) ([]AppPolicy, error) {
	rows, err := store.db.QueryContext(ctx, appPolicyColumns+` WHERE workspace = ? AND status = ? ORDER BY id DESC LIMIT ? OFFSET ?`, workspace, status, limit, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []AppPolicy{}
	for rows.Next() {
		one, err := scanAppPolicy(rows.Scan)
		if err != nil {
			return nil, err
		}
		list = append(list, one)
	}
	return list, rows.Err()
}
