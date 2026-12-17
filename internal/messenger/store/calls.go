package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Call is a meeting an app holds elsewhere and says of here: where to join
// it and who is in it.
type Call struct {
	ID, App, External, Title, JoinURL string
	CreatedBy                         int64
	StartedAt, EndedAt                int64
}

// CallPerson is someone in a call: one of the messenger's people, or a name
// the app gives.
type CallPerson struct {
	User           int64
	External, Name string
}

// AddCall notes one; ErrTaken when its app already has one of that ID.
func (w *Writer) AddCall(one Call) error {
	result, err := w.exec(`INSERT INTO calls (id, kind, created_by, title, app, external_id, join_url, started_at)
		VALUES (?, 'call', ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		one.ID, one.CreatedBy, one.Title, one.App, one.External, one.JoinURL, one.StartedAt)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n > 0 {
		return err
	}
	return ErrTaken
}

// ChangeCall writes its title and address anew.
func (w *Writer) ChangeCall(id, title, join string) error {
	_, err := w.exec(`UPDATE calls SET title = ?, join_url = ? WHERE id = ?`, title, join, id)
	return err
}

// EndCall ends one at a time.
func (w *Writer) EndCall(id string, at time.Time) error {
	_, err := w.exec(`UPDATE calls SET ended_at = ? WHERE id = ? AND kind = 'call' AND ended_at IS NULL`, at.Unix(), id)
	return err
}

// PutCallPeople adds people to a call, or takes them out.
func (w *Writer) PutCallPeople(id string, people []CallPerson, in bool, at time.Time) error {
	for _, one := range people {
		var user, external any
		if one.User != 0 {
			user = one.User
		} else {
			external = one.External
		}
		if !in {
			if _, err := w.exec(`DELETE FROM call_participants WHERE call = ? AND (user = ? OR external_id = ?)`, id, user, external); err != nil {
				return err
			}
			continue
		}
		if _, err := w.exec(`INSERT INTO call_participants (call, user, external_id, display_name, joined_at)
			SELECT ?1, ?2, ?3, ?4, ?5 WHERE NOT EXISTS (SELECT 1 FROM call_participants WHERE call = ?1 AND (user = ?2 OR external_id = ?3))`, id, user, external, one.Name, at.Unix()); err != nil {
			return err
		}
	}
	return nil
}

// CallByID is an app's call with who is in it, ErrNotFound for none.
func (store *Store) CallByID(ctx context.Context, id string) (Call, []CallPerson, error) {
	one := Call{}
	err := store.db.QueryRowContext(ctx, `SELECT id, ifnull(app, ''), ifnull(external_id, ''), title, join_url, ifnull(created_by, 0), started_at, ifnull(ended_at, 0)
		FROM calls WHERE id = ? AND kind = 'call'`, id).
		Scan(&one.ID, &one.App, &one.External, &one.Title, &one.JoinURL, &one.CreatedBy, &one.StartedAt, &one.EndedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return one, nil, ErrNotFound
	} else if err != nil {
		return one, nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT ifnull(user, 0), ifnull(external_id, ''), display_name FROM call_participants WHERE call = ? ORDER BY id`, id)
	if err != nil {
		return one, nil, err
	}
	defer rows.Close()
	people := []CallPerson{}
	for rows.Next() {
		person := CallPerson{}
		if err := rows.Scan(&person.User, &person.External, &person.Name); err != nil {
			return one, nil, err
		}
		people = append(people, person)
	}
	return one, people, rows.Err()
}
