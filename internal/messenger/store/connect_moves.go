package store

import (
	"database/sql"
	"errors"
	"time"
)

// ErrMoved is an invitation that moved on since it was read: decided by
// another administrator, taken by someone else, or revoked as its
// organization was cut off.
var ErrMoved = errors.New("messenger store: the invitation moved on since it was read")

// ErrCut is what a server sent before its organizations were last cut off
// here: it connects nothing.
var ErrCut = errors.New("messenger store: sent before its organization was cut off")

// DecideConnectInvite moves an invitation on from the status it was read
// in: accepted by a server's person, approved, declined or revoked. One
// that moved on meanwhile stays as it is (ErrMoved), so what another
// administrator did in between — cut its organization off, decided it — is
// never undone.
func (w *Writer) DecideConnectInvite(id, from, status, server, team, accepting string, at time.Time) error {
	return moved(w.exec(`UPDATE connect_invites SET status = ?, server = coalesce(nullif(?, ''), server), external_team = coalesce(nullif(?, ''), external_team),
		accepting = CASE WHEN ? = '' THEN accepting ELSE ? END, decided_at = ? WHERE id = ? AND status = ?`, status, server, team, accepting, accepting, at.Unix(), id, from))
}

// DecideRequest moves an invite request on: approved (2), its limit and its
// note as the administrator set them, or denied (3). One another administrator decided
// meanwhile stays as they did (ErrMoved).
func (w *Writer) DecideRequest(id string, approved, limited bool, note string, at time.Time) error {
	if approved {
		return moved(w.exec(`UPDATE connect_invites SET requested = 2, limited = ?, note = ?, decided_at = ? WHERE id = ? AND requested = 1`, limited, note, at.Unix(), id))
	}
	return moved(w.exec(`UPDATE connect_invites SET requested = 3, status = 'declined', decided_at = ? WHERE id = ? AND requested = 1`, at.Unix(), id))
}

func moved(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrMoved)
	}
	return nil
}
