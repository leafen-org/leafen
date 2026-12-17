package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// Barrier keeps a group's people from speaking with those of some others:
// in direct messages, group direct messages and huddles between them.
type Barrier struct {
	ID, Org, Primary string
	// Others are the groups it keeps them from, Subjects what is kept ("im",
	// "mpim", "call").
	Others, Subjects []string
	CreatedBy        int64
	UpdatedAt        int64
}

// KeepBarrier makes one or changes one.
func (w *Writer) KeepBarrier(one Barrier, at time.Time) error {
	subjects, err := json.Marshal(one.Subjects)
	if err != nil {
		return err
	}
	if _, err := w.exec(`INSERT INTO information_barriers (id, org, primary_usergroup, restricted_subjects, created_by, created_at, updated_at) VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?6)
		ON CONFLICT (id) DO UPDATE SET primary_usergroup = ?3, restricted_subjects = ?4, updated_at = ?6`, one.ID, one.Org, one.Primary, string(subjects), one.CreatedBy, at.Unix()); err != nil {
		return err
	}
	if _, err := w.exec(`DELETE FROM information_barrier_groups WHERE barrier = ?`, one.ID); err != nil {
		return err
	}
	for _, group := range one.Others {
		if _, err := w.exec(`INSERT INTO information_barrier_groups (barrier, usergroup) VALUES (?, ?) ON CONFLICT DO NOTHING`, one.ID, group); err != nil {
			return err
		}
	}
	return nil
}

// DropBarrier takes one away.
func (w *Writer) DropBarrier(org, id string) error {
	result, err := w.exec(`DELETE FROM information_barriers WHERE org = ? AND id = ?`, org, id)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrNotFound)
	}
	return nil
}

// Barriers are an organization's.
func (store *Store) Barriers(ctx context.Context, org string) ([]Barrier, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT b.id, b.org, b.primary_usergroup, b.restricted_subjects, ifnull(b.created_by, 0), b.updated_at,
			(SELECT json_group_array(usergroup) FROM information_barrier_groups WHERE barrier = b.id)
		FROM information_barriers AS b WHERE b.org = ? ORDER BY b.created_at, b.id`, org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Barrier{}
	for rows.Next() {
		one, subjects, others := Barrier{}, "", ""
		if err := rows.Scan(&one.ID, &one.Org, &one.Primary, &subjects, &one.CreatedBy, &one.UpdatedAt, &others); err != nil {
			return nil, err
		}
		if err := errors.Join(json.Unmarshal([]byte(subjects), &one.Subjects), json.Unmarshal([]byte(others), &one.Others)); err != nil {
			return nil, err
		}
		list = append(list, one)
	}
	return list, rows.Err()
}

// Parted says whether a barrier keeps any two of some people from speaking
// in a kind of place.
func (store *Store) Parted(ctx context.Context, org, subject string, people []int64) (bool, error) {
	given, err := json.Marshal(people)
	if err != nil {
		return false, err
	}
	var parted bool
	err = store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM information_barriers AS b JOIN information_barrier_groups AS g ON g.barrier = b.id
		JOIN usergroup_users AS one ON one.usergroup = b.primary_usergroup JOIN usergroup_users AS other ON other.usergroup = g.usergroup AND other.user != one.user
		WHERE b.org = ?1 AND EXISTS (SELECT 1 FROM json_each(b.restricted_subjects) WHERE value = ?2)
			AND one.user IN (SELECT value FROM json_each(?3)) AND other.user IN (SELECT value FROM json_each(?3)))`, org, subject, string(given)).Scan(&parted)
	return parted, err
}
