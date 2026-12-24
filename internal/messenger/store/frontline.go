package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Frontline members: people of an organization whose access to all of it an
// administrator pauses and resumes (off their shift, say), while the
// organization has frontline access on.

// stepFrontline keeps who is a frontline member, and since when and why
// their access is paused.
const stepFrontline = `
ALTER TABLE org_members ADD COLUMN frontline INTEGER NOT NULL DEFAULT 0;
ALTER TABLE org_members ADD COLUMN paused_at INTEGER;
ALTER TABLE org_members ADD COLUMN paused_why TEXT NOT NULL DEFAULT '';
`

// FrontlineMember is a person marked a frontline member, and since when
// (unix seconds) their access is paused, 0 while it isn't.
type FrontlineMember struct {
	PausedAt int64
	Why      string
}

// FrontlineOn says whether an organization manages frontline access.
func (store *Store) FrontlineOn(ctx context.Context, org string) (bool, error) {
	var on bool
	err := store.db.QueryRowContext(ctx, `SELECT ifnull(json_extract(settings, '$.frontline_access'), 0) FROM organizations WHERE id = ?`, org).Scan(&on)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return on, err
}

// Frontline are an organization's frontline members.
func (store *Store) Frontline(ctx context.Context, org string) (map[int64]FrontlineMember, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT user, ifnull(paused_at, 0), paused_why FROM org_members WHERE org = ? AND frontline = 1`, org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[int64]FrontlineMember{}
	for rows.Next() {
		var user int64
		var one FrontlineMember
		if err := rows.Scan(&user, &one.PausedAt, &one.Why); err != nil {
			return nil, err
		}
		found[user] = one
	}
	return found, rows.Err()
}

// frontlineNow says that the user a column names is one of the
// organization's (a column too) frontline members now: marked one while it
// manages frontline access (off, they are as everyone is). The one rule,
// for a person asked of (IsFrontline) and for which conversations they read
// (readableSet).
func frontlineNow(user, org string) string {
	return `EXISTS (SELECT 1 FROM org_members AS fl JOIN organizations AS flo ON flo.id = fl.org
		WHERE fl.org = ` + org + ` AND fl.user = ` + user + ` AND fl.frontline = 1 AND json_extract(flo.settings, '$.frontline_access') = 1)`
}

// IsFrontline says whether a person is one of an organization's frontline
// members now (frontlineNow).
func (store *Store) IsFrontline(ctx context.Context, org string, user int64) (bool, error) {
	var marked bool
	err := store.db.QueryRowContext(ctx, `SELECT `+frontlineNow("?2", "?1"), org, user).Scan(&marked)
	return marked, err
}

// AccessPaused says whether a person's access to an organization is paused
// now.
func (store *Store) AccessPaused(ctx context.Context, org string, user int64) (bool, error) {
	var paused bool
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM org_members AS om JOIN organizations AS o ON o.id = om.org
		WHERE om.org = ? AND om.user = ? AND om.frontline = 1 AND om.paused_at IS NOT NULL AND json_extract(o.settings, '$.frontline_access') = 1)`,
		org, user).Scan(&paused)
	return paused, err
}

// SetFrontlineOn has an organization manage frontline access, or not: off,
// no one's is paused.
func (w *Writer) SetFrontlineOn(org string, on bool) error {
	if _, err := w.exec(`UPDATE organizations SET settings = json_set(settings, '$.frontline_access', ?) WHERE id = ?`, on, org); err != nil || on {
		return err
	}
	_, err := w.exec(`UPDATE org_members SET paused_at = NULL, paused_why = '' WHERE org = ? AND paused_at IS NOT NULL`, org)
	return err
}

// SetFrontline makes a person a frontline member, or one no longer, whose
// access is then as everyone's.
func (w *Writer) SetFrontline(org string, user int64, on bool) error {
	_, err := w.exec(`UPDATE org_members SET frontline = ?1, paused_at = CASE WHEN ?1 THEN paused_at END, paused_why = CASE WHEN ?1 THEN paused_why ELSE '' END
		WHERE org = ?2 AND user = ?3`, on, org, user)
	return err
}

// PauseAccess pauses a frontline member's access, since the time it was
// first paused, or resumes it (back).
func (w *Writer) PauseAccess(org string, user int64, at time.Time, why string, back bool) error {
	if back {
		_, err := w.exec(`UPDATE org_members SET paused_at = NULL, paused_why = '' WHERE org = ? AND user = ? AND frontline = 1`, org, user)
		return err
	}
	_, err := w.exec(`UPDATE org_members SET paused_why = CASE WHEN paused_at IS NULL THEN ? ELSE paused_why END, paused_at = ifnull(paused_at, ?)
		WHERE org = ? AND user = ? AND frontline = 1`, why, at.Unix(), org, user)
	return err
}
