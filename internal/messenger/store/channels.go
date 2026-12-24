package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"
)

// Leave takes a person out of a conversation; false when they weren't in
// it. What they saved or pinned there stays; what waited for them there, or in
// what they opened by it, counts no more.
func (w *Writer) Leave(conversation, user int64) (bool, error) {
	w.noticeTo(user)
	aside, err := w.dropAside(conversation, user)
	if err != nil {
		return false, err
	}
	result, err := w.exec(`DELETE FROM conversation_members WHERE conversation = ? AND user = ?`, conversation, user)
	if err != nil {
		return false, err
	}
	left, err := result.RowsAffected()
	return left > 0 || aside, err
}

// Rename gives a channel a new name, keeping the one it had among its
// previous names.
func (w *Writer) Rename(conversation int64, name string) error {
	_, err := w.exec(`UPDATE conversations SET name = ?1, previous_names = CASE WHEN name = ?1 THEN previous_names
		ELSE json_insert(previous_names, '$[#]', name) END WHERE pk = ?2 AND name IS NOT NULL`, name, conversation)
	return err
}

// PlaceChannel puts a channel in some workspaces of its organization, out
// of the others — or, orgWide, in all of them, those made later too.
func (w *Writer) PlaceChannel(conversation int64, workspaces []string, orgWide bool) error {
	if _, err := w.exec(`DELETE FROM conversation_workspaces WHERE conversation = ?`, conversation); err != nil {
		return err
	}
	for _, workspace := range workspaces {
		if _, err := w.exec(`INSERT INTO conversation_workspaces (conversation, workspace) VALUES (?, ?)`, conversation, workspace); err != nil {
			return err
		}
	}
	_, err := w.exec(`UPDATE conversations SET org_wide = ? WHERE pk = ?`, orgWide, conversation)
	return err
}

// SetArchived archives a channel at a time, or brings it back.
func (w *Writer) SetArchived(conversation int64, archived bool, at time.Time) error {
	var when any
	if archived {
		when = seconds(at)
	}
	_, err := w.exec(`UPDATE conversations SET archived_at = ? WHERE pk = ?`, when, conversation)
	return err
}

// stepGroupNames gives a group direct message a name its people may set: none
// until someone names it, and named it shows by that name before its people's.
// A channel's name stays in name, which a group direct message never has.
const stepGroupNames = `
ALTER TABLE conversations ADD COLUMN group_name TEXT NOT NULL DEFAULT '';
`

// NameGroup names a group direct message, or takes its name away ("").
func (w *Writer) NameGroup(conversation int64, name string) error {
	_, err := w.exec(`UPDATE conversations SET group_name = ? WHERE pk = ? AND kind = 'mpim'`, name, conversation)
	return err
}

// MakePrivate turns a public channel private: its people and history stay,
// and only its people read it from now on.
func (w *Writer) MakePrivate(conversation int64) error {
	_, err := w.exec(`UPDATE conversations SET kind = 'private' WHERE pk = ? AND kind = 'public'`, conversation)
	return err
}

// SetTopic sets a channel's topic, and who set it when.
func (w *Writer) SetTopic(conversation int64, topic string, by int64, at time.Time) error {
	_, err := w.exec(`UPDATE conversations SET topic = ?, topic_by = nullif(?, 0), topic_at = ? WHERE pk = ?`,
		topic, by, seconds(at), conversation)
	return err
}

// SetPurpose sets a channel's purpose — its description on the screens — and
// who set it when.
func (w *Writer) SetPurpose(conversation int64, purpose string, by int64, at time.Time) error {
	_, err := w.exec(`UPDATE conversations SET purpose = ?, purpose_by = nullif(?, 0), purpose_at = ? WHERE pk = ?`,
		purpose, by, seconds(at), conversation)
	return err
}

// GroupMessage is the group direct message of exactly these people in an
// organization, ErrNotFound when they have none.
func (store *Store) GroupMessage(ctx context.Context, org string, members []int64) (string, error) {
	set := slices.Clone(members)
	slices.Sort(set)
	set = slices.Compact(set)
	fingerprint, _ := json.Marshal(set)
	var id string
	err := store.db.QueryRowContext(ctx, `SELECT c.id FROM mpim_sets AS s JOIN conversations AS c ON c.pk = s.conversation
		WHERE s.org = ? AND s.fingerprint = ?`, org, string(fingerprint)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

// stepManagerSince keeps when a channel manager was made one, as Slack's
// admin.roles.listAssignments tells it.
const stepManagerSince = `
ALTER TABLE conversation_members ADD COLUMN manager_since INTEGER;
CREATE INDEX conversation_members_managers ON conversation_members(conversation, user) WHERE channel_manager = 1;
`

// SetManager makes a channel's member one of its channel managers at now,
// or no longer one. Leaving a channel ends it. One whose place is put aside
// is no longer one when they are back either.
func (w *Writer) SetManager(conversation, user int64, manager bool, now int64) error {
	if !manager {
		if _, err := w.exec(`UPDATE conversation_members_aside SET channel_manager = 0, manager_since = NULL WHERE conversation = ? AND user = ?`, conversation, user); err != nil {
			return err
		}
	}
	_, err := w.exec(`UPDATE conversation_members SET channel_manager = ?1,
		manager_since = CASE WHEN ?1 THEN ifnull(manager_since, ?4) END WHERE conversation = ?2 AND user = ?3`,
		manager, conversation, user, now)
	return err
}

// ManagerAssignment is one person made a channel's manager, and when (0 for
// one made before that was kept).
type ManagerAssignment struct {
	Channel, User string
	Since         int64
	// Place is where it is in the list after its time: the channel's and the
	// person's keys.
	Place [2]int64
}

// ManagerAssignments are the channel managers of an organization's
// channels — of the channels named, when any are —, by when they were made
// (the latest first, or the earliest when ascending), after a place (a time
// and the keys; all zero for the start), at most limit.
func (store *Store) ManagerAssignments(ctx context.Context, org string, channels []string, ascending bool, after ManagerAssignment, start bool, limit int) ([]ManagerAssignment, error) {
	named, err := json.Marshal(channels)
	if err != nil {
		return nil, err
	}
	order, past := "DESC", "<"
	if ascending {
		order, past = "ASC", ">"
	}
	rows, err := store.db.QueryContext(ctx, `SELECT c.id, u.id, ifnull(cm.manager_since, 0) AS since, cm.conversation, cm.user
		FROM conversation_members AS cm JOIN conversations AS c ON c.pk = cm.conversation JOIN users AS u ON u.pk = cm.user
		WHERE cm.channel_manager = 1 AND c.org = ?1
			AND (?6 OR since `+past+` ?2 OR since = ?2 AND (cm.conversation > ?3 OR cm.conversation = ?3 AND cm.user > ?4))
			AND (json_array_length(?5) = 0 OR c.id IN (SELECT value FROM json_each(?5)))
		ORDER BY since `+order+`, cm.conversation, cm.user LIMIT ?7`,
		org, after.Since, after.Place[0], after.Place[1], string(named), start, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []ManagerAssignment{}
	for rows.Next() {
		one := ManagerAssignment{}
		if err := rows.Scan(&one.Channel, &one.User, &one.Since, &one.Place[0], &one.Place[1]); err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}

// Managers are a channel's channel managers' Slack-shaped IDs.
func (store *Store) Managers(ctx context.Context, conversation int64) ([]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT u.id FROM conversation_members AS cm JOIN users AS u ON u.pk = cm.user
		WHERE cm.conversation = ? AND cm.channel_manager = 1 ORDER BY cm.joined_at, u.pk`, conversation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	managers := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		managers = append(managers, id)
	}
	return managers, rows.Err()
}
