package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"
)

// A conversation a person starred sits in their sidebar's starred section
// (sidebar_sections of kind stars, made as it is first needed): stars.add and
// stars.remove given a channel alone.

// starredSection is a person's starred section in an organization, made when
// create asks and there is none; "" when there is none and none was asked for.
func (w *Writer) starredSection(user int64, org string, create bool, at time.Time) (string, error) {
	var id string
	err := w.row(`SELECT id FROM sidebar_sections WHERE user = ? AND org = ? AND kind = 'stars'`, user, org).Scan(&id)
	if err == nil || !errors.Is(err, sql.ErrNoRows) || !create {
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		return id, err
	}
	random := make([]byte, 8)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	id = "L" + hex.EncodeToString(random)
	_, err = w.exec(`INSERT INTO sidebar_sections (id, user, org, kind, position, created_at)
		VALUES (?, ?, ?, 'stars', (SELECT ifnull(min(position), 1) - 1 FROM sidebar_sections WHERE user = ? AND org = ?), ?)`,
		id, user, org, user, org, seconds(at))
	return id, err
}

// StarConversation puts a conversation in a person's starred section, last;
// ErrExists when it is there already.
func (w *Writer) StarConversation(user int64, org string, conversation int64, at time.Time) error {
	section, err := w.starredSection(user, org, true, at)
	if err != nil {
		return err
	}
	// Starred moves it: out of a section of the person's own.
	if _, err := w.exec(`DELETE FROM sidebar_items WHERE conversation = ? AND section IN
		(SELECT id FROM sidebar_sections WHERE user = ? AND org = ? AND kind = 'custom')`, conversation, user, org); err != nil {
		return err
	}
	result, err := w.exec(`INSERT INTO sidebar_items (section, conversation, position)
		VALUES (?1, ?2, (SELECT ifnull(max(position), 0) + 1 FROM sidebar_items WHERE section = ?1)) ON CONFLICT DO NOTHING`, section, conversation)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrExists
	}
	return nil
}

// UnstarConversation takes a conversation out of a person's starred
// section; ErrNotFound when it isn't there.
func (w *Writer) UnstarConversation(user int64, org string, conversation int64) error {
	section, err := w.starredSection(user, org, false, time.Time{})
	if err != nil {
		return err
	}
	if section == "" {
		return ErrNotFound
	}
	result, err := w.exec(`DELETE FROM sidebar_items WHERE section = ? AND conversation = ?`, section, conversation)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}

// Starred is a conversation that was in a person's starred section: its ID
// and kind.
type Starred struct{ ID, Kind string }

// DeleteStarredSection removes a person's starred section, every
// conversation in it unstarred; those it held.
func (w *Writer) DeleteStarredSection(user int64, id string) ([]Starred, error) {
	rows, err := w.tx.QueryContext(w.ctx, `SELECT c.id, c.kind FROM sidebar_items AS si JOIN conversations AS c ON c.pk = si.conversation
		WHERE si.section = ? AND si.section IN (SELECT id FROM sidebar_sections WHERE user = ? AND kind = 'stars') ORDER BY si.position`, id, user)
	if err != nil {
		return nil, err
	}
	held := []Starred{}
	for rows.Next() {
		var one Starred
		if err := rows.Scan(&one.ID, &one.Kind); err != nil {
			rows.Close()
			return nil, err
		}
		held = append(held, one)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if _, err := w.exec(`DELETE FROM sidebar_items WHERE section IN (SELECT id FROM sidebar_sections WHERE id = ? AND user = ? AND kind = 'stars')`, id, user); err != nil {
		return nil, err
	}
	_, err = w.exec(`DELETE FROM sidebar_sections WHERE id = ? AND user = ? AND kind = 'stars'`, id, user)
	return held, err
}

// starredColumn says whether the viewer (the query's ?1) starred c.
const starredColumn = `EXISTS (SELECT 1 FROM sidebar_items AS si JOIN sidebar_sections AS ss ON ss.id = si.section
	WHERE ss.user = ?1 AND ss.kind = 'stars' AND si.conversation = c.pk)`
