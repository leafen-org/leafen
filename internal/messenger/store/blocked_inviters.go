package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
)

// BlockedInviter is someone of another organization whose invitations to
// shared channels a person takes no more: their server, the ID they have
// there, and the names they and their organization went by.
type BlockedInviter struct {
	Server string `json:"server"`
	ID     string `json:"id"`
	Name   string `json:"name"`
	Team   string `json:"team"`
}

// blockedInviters is where a person's are kept: among their preferences, of
// the messenger's own (its key starts with "_"), so no preference read or
// set by name is it.
const blockedInviters = "_blocked_inviters"

// BlockedInviters are those a person blocked, the last one first.
func (store *Store) BlockedInviters(ctx context.Context, user int64) ([]BlockedInviter, error) {
	raw := ""
	err := store.db.QueryRowContext(ctx, `SELECT value FROM user_prefs WHERE user = ? AND key = ?`, user, blockedInviters).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	blocked := []BlockedInviter{}
	if err == nil {
		err = json.Unmarshal([]byte(raw), &blocked)
	}
	return blocked, err
}

// IgnoreIncomingInvite puts one that waits away unanswered; one taken
// meanwhile stays taken.
func (w *Writer) IgnoreIncomingInvite(id string) error {
	_, err := w.exec(`UPDATE incoming_invites SET status = 'ignored' WHERE id = ? AND status = 'pending'`, id)
	return err
}

// BlockInviter blocks someone's invitations for a person, or lets them
// again.
func (w *Writer) BlockInviter(user int64, one BlockedInviter, on bool) error {
	raw, err := w.Pref(user, blockedInviters)
	if err != nil {
		return err
	}
	blocked := []BlockedInviter{}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &blocked); err != nil {
			return err
		}
	}
	blocked = slices.DeleteFunc(blocked, func(had BlockedInviter) bool { return had.Server == one.Server && had.ID == one.ID })
	if on {
		blocked = append([]BlockedInviter{one}, blocked...)
	}
	if len(blocked) == 0 {
		return w.SetPref(user, blockedInviters, "")
	}
	kept, err := json.Marshal(blocked)
	if err != nil {
		return err
	}
	return w.SetPref(user, blockedInviters, string(kept))
}
