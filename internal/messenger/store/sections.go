package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"
)

// A person's sidebar sections: their own sections (custom), each with a name,
// an emoji, its conversations and how it sorts and filters them, beside the
// starred one and the built-in channels and direct messages, which keep only
// how they sort, filter and fold. A conversation sits in at most one of the
// person's own sections and the starred one; one in none shows in its built-in
// section.

// stepSectionSettings gives each section how it sorts its conversations
// (alphabetical, by recent activity, by priority) and which it shows (the
// active ones, unread, with mentions, all).
const stepSectionSettings = `
ALTER TABLE sidebar_sections ADD COLUMN sort TEXT NOT NULL DEFAULT 'alphabetical' CHECK (sort IN ('alphabetical', 'recent', 'priority'));
ALTER TABLE sidebar_sections ADD COLUMN filter TEXT NOT NULL DEFAULT 'active' CHECK (filter IN ('active', 'unread', 'mentions', 'all'));
`

// Section is one of a person's sidebar sections and its conversations'
// IDs, in their order.
type Section struct {
	ID, Kind, Name, Emoji, Sort, Filter string
	Collapsed                           bool
	Conversations                       []string
}

// Sections are a person's sidebar sections in an organization, in order.
func (store *Store) Sections(ctx context.Context, user int64, org string) ([]Section, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT id, kind, name, emoji, sort, filter, collapsed FROM sidebar_sections
		WHERE user = ? AND org = ? ORDER BY position, created_at`, user, org)
	if err != nil {
		return nil, err
	}
	sections := []Section{}
	for rows.Next() {
		var section Section
		if err := rows.Scan(&section.ID, &section.Kind, &section.Name, &section.Emoji, &section.Sort, &section.Filter, &section.Collapsed); err != nil {
			rows.Close()
			return nil, err
		}
		section.Conversations = []string{}
		sections = append(sections, section)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range sections {
		items, err := store.db.QueryContext(ctx, `SELECT c.id FROM sidebar_items AS si JOIN conversations AS c ON c.pk = si.conversation
			WHERE si.section = ? ORDER BY si.position`, sections[i].ID)
		if err != nil {
			return nil, err
		}
		for items.Next() {
			var id string
			if err := items.Scan(&id); err != nil {
				items.Close()
				return nil, err
			}
			sections[i].Conversations = append(sections[i].Conversations, id)
		}
		items.Close()
		if err := items.Err(); err != nil {
			return nil, err
		}
	}
	return sections, nil
}

func sectionID() (string, error) {
	random := make([]byte, 8)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	return "L" + hex.EncodeToString(random), nil
}

// CreateSection makes a section of a person's own, before their others: what
// they made last is where they look first.
func (w *Writer) CreateSection(user int64, org, name, emoji, sort string, at time.Time) (string, error) {
	id, err := sectionID()
	if err != nil {
		return "", err
	}
	_, err = w.exec(`INSERT INTO sidebar_sections (id, user, org, kind, name, emoji, sort, position, created_at)
		VALUES (?, ?, ?, 'custom', ?, ?, ?, (SELECT ifnull(min(position), 1) - 1 FROM sidebar_sections WHERE user = ? AND org = ? AND kind = 'custom'), ?)`,
		id, user, org, name, emoji, sort, user, org, seconds(at))
	return id, err
}

// BuiltInSection is a person's row for a built-in section (stars, channels,
// direct_messages or recent_apps), made when first needed to keep how it sorts, filters
// and folds.
func (w *Writer) BuiltInSection(user int64, org, kind string, at time.Time) (string, error) {
	var id string
	err := w.row(`SELECT id FROM sidebar_sections WHERE user = ? AND org = ? AND kind = ?`, user, org, kind).Scan(&id)
	if !errors.Is(err, sql.ErrNoRows) {
		return id, err
	}
	if id, err = sectionID(); err != nil {
		return "", err
	}
	sort := "alphabetical"
	if kind == "direct_messages" {
		sort = "recent"
	}
	_, err = w.exec(`INSERT INTO sidebar_sections (id, user, org, kind, sort, position, created_at) VALUES (?, ?, ?, ?, ?, 1000000, ?)`,
		id, user, org, kind, sort, seconds(at))
	return id, err
}

// SectionOf is a person's section's kind; ErrNotFound when it is not theirs.
func (w *Writer) SectionOf(user int64, id string) (string, error) {
	var kind string
	err := w.row(`SELECT kind FROM sidebar_sections WHERE id = ? AND user = ?`, id, user).Scan(&kind)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return kind, err
}

// SectionChange is what changes of a section: each field given (non-nil).
type SectionChange struct {
	Name, Emoji, Sort, Filter *string
	Collapsed                 *bool
}

// UpdateSection changes a person's section.
func (w *Writer) UpdateSection(user int64, id string, change SectionChange) error {
	set := func(column string, value any) error {
		_, err := w.exec(`UPDATE sidebar_sections SET `+column+` = ? WHERE id = ? AND user = ?`, value, id, user)
		return err
	}
	for column, value := range map[string]*string{"name": change.Name, "emoji": change.Emoji, "sort": change.Sort, "filter": change.Filter} {
		if value != nil {
			if err := set(column, *value); err != nil {
				return err
			}
		}
	}
	if change.Collapsed != nil {
		return set("collapsed", *change.Collapsed)
	}
	return nil
}

// DeleteSection removes a section of a person's own; its conversations go
// back to their built-in sections.
func (w *Writer) DeleteSection(user int64, id string) error {
	if _, err := w.exec(`DELETE FROM sidebar_items WHERE section IN (SELECT id FROM sidebar_sections WHERE id = ? AND user = ? AND kind = 'custom')`, id, user); err != nil {
		return err
	}
	_, err := w.exec(`DELETE FROM sidebar_sections WHERE id = ? AND user = ? AND kind = 'custom'`, id, user)
	return err
}

// MoveToSection moves conversations into a person's section, last, out of
// their other own or starred one; into a built-in section, it only takes
// them out (they show there when in none).
func (w *Writer) MoveToSection(user int64, org, id string, conversations []int64) error {
	var kind string
	if err := w.row(`SELECT kind FROM sidebar_sections WHERE id = ? AND user = ?`, id, user).Scan(&kind); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	for _, conversation := range conversations {
		if _, err := w.exec(`DELETE FROM sidebar_items WHERE conversation = ? AND section IN
			(SELECT id FROM sidebar_sections WHERE user = ? AND org = ? AND kind IN ('custom', 'stars'))`, conversation, user, org); err != nil {
			return err
		}
		if kind != "custom" && kind != "stars" {
			continue
		}
		if _, err := w.exec(`INSERT INTO sidebar_items (section, conversation, position)
			VALUES (?1, ?2, (SELECT ifnull(max(position), 0) + 1 FROM sidebar_items WHERE section = ?1))`, id, conversation); err != nil {
			return err
		}
	}
	return nil
}
