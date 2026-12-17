package store

import (
	"context"
	"database/sql"
)

// Audience is a target audience: its name, what it is for, and its members,
// people and company groups by their IDs, in order.
type Audience struct {
	ID, Name, Description, Created string
	Users, Groups                  []string
}

func readAudiences(ctx context.Context, tx *sql.Tx, organization string) ([]Audience, error) {
	var all []Audience
	err := each(ctx, tx, `SELECT a.id, a.name, a.description, a.created_time, COALESCE(m.kind, ''), COALESCE(m.member_id, '') FROM audiences a
		LEFT JOIN audience_members m ON m.audience_id = a.id WHERE a.organization_id = ?
		ORDER BY a.name COLLATE NOCASE, a.id, m.kind, m.member_id`, organization, func(rows *sql.Rows) error {
		audience, kind, member := Audience{}, "", ""
		if err := rows.Scan(&audience.ID, &audience.Name, &audience.Description, &audience.Created, &kind, &member); err != nil {
			return err
		}
		if last := len(all) - 1; last < 0 || all[last].ID != audience.ID {
			all = append(all, audience)
		}
		switch last := &all[len(all)-1]; kind {
		case "user":
			last.Users = append(last.Users, member)
		case "group":
			last.Groups = append(last.Groups, member)
		}
		return nil
	})
	return all, err
}

// PutAudience makes a target audience, or writes the whole of one.
func (store *Store) PutAudience(ctx context.Context, organization string, audience Audience) error {
	statements := []statement{{`INSERT INTO audiences (id, organization_id, name, description, created_time) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, description = excluded.description`,
		[]any{audience.ID, organization, audience.Name, audience.Description, audience.Created}},
		{`DELETE FROM audience_members WHERE audience_id = ?`, []any{audience.ID}}}
	for kind, members := range map[string][]string{"user": audience.Users, "group": audience.Groups} {
		for _, member := range members {
			statements = append(statements, statement{`INSERT OR IGNORE INTO audience_members (audience_id, kind, member_id) VALUES (?, ?, ?)`,
				[]any{audience.ID, kind, member}})
		}
	}
	return store.change(ctx, statements...)
}

// RemoveAudience removes a target audience.
func (store *Store) RemoveAudience(ctx context.Context, id string) error {
	return store.change(ctx, statement{`DELETE FROM audiences WHERE id = ?`, []any{id}})
}
