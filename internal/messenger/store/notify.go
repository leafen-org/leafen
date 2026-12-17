package store

import (
	"context"
	"time"
)

// NotifyPref is how a person hears of one conversation, as Slack's channel
// notification menu sets it: Notify "default" (as their global setting),
// "all" (every new post), "mentions" or "nothing"; MutedUntil 0 when not
// muted, 1 when muted until they unmute it, else the unix second a
// short mute ends.
type NotifyPref struct {
	Conversation int64
	ID           string
	Notify       string
	MutedUntil   int64
}

// Muted says whether a pref mutes its conversation at a time.
func (pref NotifyPref) Muted(now time.Time) bool {
	return pref.MutedUntil == 1 || pref.MutedUntil > now.Unix()
}

// mutedNow is the SQL for a membership muted at ?: always, or until later.
const mutedNow = `(cm.muted = 1 OR cm.muted > ?)`

// SetNotify keeps how a person hears of a conversation they are in: notify
// as NotifyPref's, or "" to keep it; muted as MutedUntil, or -1 to keep it.
func (w *Writer) SetNotify(conversation, user int64, notify string, muted int64) error {
	result, err := w.exec(`UPDATE conversation_members SET notify = CASE WHEN ?1 = '' THEN notify ELSE ?1 END,
		muted = CASE WHEN ?2 < 0 THEN muted ELSE ?2 END WHERE conversation = ?3 AND user = ?4`, notify, muted, conversation, user)
	if err != nil {
		return err
	}
	if changed, _ := result.RowsAffected(); changed == 0 {
		return ErrNotFound
	}
	return nil
}

// NotifyPrefs are the conversations a person hears of otherwise than by
// default: set to something, or muted.
func (store *Store) NotifyPrefs(ctx context.Context, user int64) ([]NotifyPref, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT cm.conversation, c.id, cm.notify, cm.muted
		FROM conversation_members AS cm JOIN conversations AS c ON c.pk = cm.conversation
		WHERE cm.user = ? AND (cm.notify != 'default' OR cm.muted != 0)`, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	prefs := []NotifyPref{}
	for rows.Next() {
		pref := NotifyPref{}
		if err := rows.Scan(&pref.Conversation, &pref.ID, &pref.Notify, &pref.MutedUntil); err != nil {
			return nil, err
		}
		prefs = append(prefs, pref)
	}
	return prefs, rows.Err()
}
