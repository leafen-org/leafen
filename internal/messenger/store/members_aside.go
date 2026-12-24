package store

import (
	"context"
	"errors"
	"time"
)

// Whoever is taken out of a workspace is in none of its channels: a row of
// conversation_members is of someone who is in the conversation now, so
// whatever reads, tells, lists or counts by those rows has only them. Their
// rows of its channels are put aside as they stand — how far they had read,
// how they heard of it, a manager of it or not — and put back as an
// administrator has them back (EndMember, HaveBack); one who comes in again
// another way, by themselves in an open workspace too, is in none of them. What the whole organization shares, a channel another workspace of
// theirs has too, and direct messages keep them. Whoever leaves by themselves
// takes their rows with them (LeaveWorkspace).
//
// Someone back is in what lets them in then (Join's rules): not in a channel
// deleted meanwhile, moved to where they aren't, kept to groups they aren't
// in, or that its people took them out of while they were away (Leave). One
// back as a guest is where they are let into alone, and in none of those.
// Legal holds and what an administrator exports still have those put aside
// (heldMessage, ConversationsOf, MemberIDsKept).

// stepMembersAside keeps the rows put aside, and puts aside those of whoever
// was out already as it was made. (A step's SQL never changes.)
const stepMembersAside = `
CREATE TABLE IF NOT EXISTS conversation_members_aside (
	user INTEGER NOT NULL REFERENCES users(pk),
	conversation INTEGER NOT NULL REFERENCES conversations(pk),
	workspace TEXT NOT NULL REFERENCES workspaces(id),
	joined_at INTEGER NOT NULL,
	channel_manager INTEGER NOT NULL,
	manager_since INTEGER,
	last_read INTEGER NOT NULL,
	closed_ts INTEGER NOT NULL,
	leave_at INTEGER,
	notify TEXT NOT NULL,
	muted INTEGER NOT NULL,
	desktop_push INTEGER,
	mobile_push INTEGER,
	mobile_level TEXT NOT NULL,
	badge_all INTEGER NOT NULL,
	broadcasts INTEGER NOT NULL,
	follow_threads INTEGER NOT NULL,
	PRIMARY KEY (user, conversation)
) STRICT, WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS conversation_members_aside_conversation ON conversation_members_aside(conversation, user);
INSERT OR REPLACE INTO conversation_members_aside (user, conversation, workspace, joined_at, channel_manager, manager_since, last_read, closed_ts, leave_at,
		notify, muted, desktop_push, mobile_push, mobile_level, badge_all, broadcasts, follow_threads)
	SELECT cm.user, cm.conversation, gone.workspace, cm.joined_at, cm.channel_manager, cm.manager_since, cm.last_read, cm.closed_ts, cm.leave_at,
		cm.notify, cm.muted, cm.desktop_push, cm.mobile_push, cm.mobile_level, cm.badge_all, cm.broadcasts, cm.follow_threads
	FROM workspace_members AS gone CROSS JOIN conversation_members AS cm ON cm.user = gone.user
		CROSS JOIN conversation_workspaces AS cw ON cw.conversation = cm.conversation AND cw.workspace = gone.workspace
		CROSS JOIN conversations AS c ON c.pk = cm.conversation AND c.org_wide = 0 AND c.kind IN ('public', 'private')
	WHERE gone.left_at IS NOT NULL AND NOT EXISTS (SELECT 1 FROM conversation_workspaces AS other
		JOIN workspace_members AS here ON here.workspace = other.workspace AND here.user = cm.user AND here.left_at IS NULL WHERE other.conversation = cm.conversation)
	ORDER BY gone.left_at;
DELETE FROM conversation_members WHERE (conversation, user) IN (SELECT conversation, user FROM conversation_members_aside);
`

// keptColumns are what a row of conversation_members keeps of its person's
// place there; words follows their keywords by itself (members_words_join).
const keptColumns = `joined_at, channel_manager, manager_since, last_read, closed_ts, leave_at, notify, muted, desktop_push, mobile_push, mobile_level,
	badge_all, broadcasts, follow_threads`

// leftBehind are the channels of the workspace at ?2 that no other the person
// at ?1 stays in has; one the whole organization shares is none of them.
const leftBehind = `SELECT cw.conversation FROM conversation_workspaces AS cw JOIN conversations AS c ON c.pk = cw.conversation
	WHERE cw.workspace = ?2 AND c.org_wide = 0 AND NOT EXISTS (
		SELECT 1 FROM conversation_workspaces AS other JOIN workspace_members AS wm ON wm.workspace = other.workspace
		WHERE other.conversation = cw.conversation AND other.workspace != ?2 AND wm.user = ?1 AND wm.left_at IS NULL)`

// putAside takes someone out of the channels they leave behind in a workspace,
// keeping their place in each for when they are back (backIn).
func (w *Writer) putAside(workspace string, user int64) error {
	w.noticeTo(user)
	if _, err := w.exec(`INSERT OR REPLACE INTO conversation_members_aside (user, conversation, workspace, `+keptColumns+`)
		SELECT user, conversation, ?2, `+keptColumns+` FROM conversation_members WHERE user = ?1 AND conversation IN (`+leftBehind+`)`, user, workspace); err != nil {
		return err
	}
	_, err := w.exec(`DELETE FROM conversation_members WHERE user = ?1 AND conversation IN (`+leftBehind+`)`, user, workspace)
	return err
}

// outOf are the workspaces someone was in and is no more.
func (w *Writer) outOf(user int64) ([]string, error) {
	return w.named(outOfQuery, user)
}

// HaveBack is JoinWorkspace as an administrator puts someone in: one taken out
// before is in its channels again as they were, but as a guest, who is where
// they are let into alone.
func (w *Writer) HaveBack(workspace string, user int64, role string, at time.Time) error {
	if role == "multi_channel_guest" || role == "single_channel_guest" {
		return w.JoinWorkspace(workspace, user, role, at)
	}
	if err := w.comesIn(workspace, user, role, at); err != nil {
		return err
	}
	return w.backIn(workspace, user, at)
}

// backIn puts someone back in a workspace's channels as they were in them,
// those that let them in now; what doesn't is let go.
func (w *Writer) backIn(workspace string, user int64, at time.Time) error {
	rows, err := w.tx.QueryContext(w.ctx, `SELECT a.conversation FROM conversation_members_aside AS a JOIN conversations AS c ON c.pk = a.conversation
		WHERE a.user = ?1 AND c.erased_at IS NULL AND (a.leave_at IS NULL OR a.leave_at > ?3)
			AND (a.workspace = ?2 OR EXISTS (SELECT 1 FROM conversation_workspaces AS cw WHERE cw.conversation = a.conversation AND cw.workspace = ?2))`,
		user, workspace, seconds(at))
	if err != nil {
		return err
	}
	channels := []int64{}
	for rows.Next() {
		var channel int64
		if err := rows.Scan(&channel); err != nil {
			rows.Close()
			return err
		}
		channels = append(channels, channel)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	for _, channel := range channels {
		if err := w.letsIn(channel, user); errors.Is(err, ErrNotInPlaces) || errors.Is(err, ErrRestricted) {
			continue
		} else if err != nil {
			return err
		}
		if _, err := w.exec(`INSERT INTO conversation_members (conversation, user, `+keptColumns+`)
			SELECT conversation, user, `+keptColumns+` FROM conversation_members_aside WHERE user = ?1 AND conversation = ?2
			ON CONFLICT (conversation, user) DO NOTHING`, user, channel); err != nil {
			return err
		}
		if _, err := w.dropAside(channel, user); err != nil {
			return err
		}
	}
	w.noticeTo(user)
	return w.forgetAside(workspace, user)
}

// forgetAside lets go of someone's places in a workspace's channels.
func (w *Writer) forgetAside(workspace string, user int64) error {
	_, err := w.exec(`DELETE FROM conversation_members_aside WHERE user = ? AND workspace = ?`, user, workspace)
	return err
}

// dropAside lets go of someone's place in one channel, and says whether one
// was kept.
func (w *Writer) dropAside(conversation, user int64) (bool, error) {
	result, err := w.exec(`DELETE FROM conversation_members_aside WHERE user = ? AND conversation = ?`, user, conversation)
	if err != nil {
		return false, err
	}
	gone, err := result.RowsAffected()
	return gone > 0, err
}

// claimAside gives a person the places put aside of someone brought over whom
// they are (Claim): they are in those of the workspaces they are in.
func (w *Writer) claimAside(imported, person int64, at time.Time) error {
	if _, err := w.exec(`UPDATE OR IGNORE conversation_members_aside SET user = ?2 WHERE user = ?1`, imported, person); err != nil {
		return err
	}
	if _, err := w.exec(`DELETE FROM conversation_members_aside WHERE user = ?`, imported); err != nil {
		return err
	}
	places, err := w.named(`SELECT workspace FROM workspace_members WHERE user = ? AND left_at IS NULL ORDER BY workspace`, person)
	for _, place := range places {
		err = errors.Join(err, w.backIn(place, person, at))
	}
	return err
}

// named are the IDs a query finds.
func (w *Writer) named(query string, args ...any) ([]string, error) {
	rows, err := w.tx.QueryContext(w.ctx, query, args...)
	if err != nil {
		return nil, err
	}
	found := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		found = append(found, id)
	}
	return found, errors.Join(rows.Err(), rows.Close())
}

// Aside says whether someone's place in a channel is kept for when they are
// back.
func (store *Store) Aside(ctx context.Context, conversation, user int64) (bool, error) {
	var kept bool
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM conversation_members_aside WHERE user = ? AND conversation = ?)`, user, conversation).Scan(&kept)
	return kept, err
}

// MemberIDsKept are MemberIDs with those whose place is put aside, for what an
// administrator takes out of a conversation: who was in it as they were taken
// out is of what it holds.
func (store *Store) MemberIDsKept(ctx context.Context, conversation int64) ([]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT u.id FROM (SELECT user, joined_at FROM conversation_members WHERE conversation = ?1
			UNION SELECT user, joined_at FROM conversation_members_aside WHERE conversation = ?1) AS m JOIN users AS u ON u.pk = m.user
		ORDER BY m.joined_at, u.pk`, conversation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	members := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		members = append(members, id)
	}
	return members, rows.Err()
}
