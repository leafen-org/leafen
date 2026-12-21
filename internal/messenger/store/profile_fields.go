package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

// ProfileField is something an organization's profiles say beside what
// everyone's do: a word, a day, a link or one of a few choices.
type ProfileField struct {
	ID, Label, Hint, Type string
	Options               []string
	Hidden                bool
	// Section is where it shows, Source who fills it (Attribute the
	// directory's, for "scim"), Searchable whether search finds people by
	// it, Standard which of every organization's fields it is, "" for one
	// its administrators added (profile_layout.go).
	Section, Source, Attribute, Standard string
	Searchable                           bool
}

const profileFieldsQuery = `SELECT id, label, hint, type, options, hidden, section, source, ifnull(directory_attribute, ''), standard, searchable
	FROM profile_fields WHERE org = ? ORDER BY position, id`

// ProfileFields are an organization's, in their order.
func (store *Store) ProfileFields(ctx context.Context, org string) ([]ProfileField, error) {
	rows, err := store.db.QueryContext(ctx, profileFieldsQuery, org)
	if err != nil {
		return nil, err
	}
	return profileFields(rows)
}

// ProfileFields are an organization's as the write finds them: what it
// changes of them is changed from those, with no other write between.
func (w *Writer) ProfileFields(org string) ([]ProfileField, error) {
	rows, err := w.tx.QueryContext(w.ctx, profileFieldsQuery, org)
	if err != nil {
		return nil, err
	}
	return profileFields(rows)
}

func profileFields(rows *sql.Rows) ([]ProfileField, error) {
	defer rows.Close()
	fields := []ProfileField{}
	for rows.Next() {
		one, options := ProfileField{}, ""
		if err := rows.Scan(&one.ID, &one.Label, &one.Hint, &one.Type, &options, &one.Hidden, &one.Section, &one.Source, &one.Attribute, &one.Standard,
			&one.Searchable); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(options), &one.Options); err != nil {
			return nil, err
		}
		fields = append(fields, one)
	}
	return fields, rows.Err()
}

// SetProfileFields puts an organization's fields as they are now: those not
// among them go, what people wrote in them with them.
func (w *Writer) SetProfileFields(org string, fields []ProfileField, at time.Time) error {
	kept := []string{}
	for _, one := range fields {
		kept = append(kept, one.ID)
	}
	list, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	// The standard ones stay, as the organization starts with them.
	if _, err := w.exec(`DELETE FROM profile_fields WHERE org = ? AND standard = '' AND id NOT IN (SELECT value FROM json_each(?))`, org, string(list)); err != nil {
		return err
	}
	for position, one := range fields {
		options, err := json.Marshal(append([]string{}, one.Options...))
		if err != nil {
			return err
		}
		if one.Section == "" {
			one.Section = "about"
		}
		if one.Source == "" {
			one.Source = "user"
		}
		if _, err := w.exec(`INSERT INTO profile_fields (id, org, label, hint, type, options, position, hidden, created_at, section, source, searchable)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET label = excluded.label, hint = excluded.hint, options = excluded.options, position = excluded.position,
				hidden = excluded.hidden, searchable = excluded.searchable,
				section = CASE WHEN profile_fields.standard = '' THEN excluded.section ELSE profile_fields.section END WHERE org = excluded.org`,
			one.ID, org, one.Label, one.Hint, one.Type, string(options), position, one.Hidden, at.Unix(), one.Section, one.Source, one.Searchable); err != nil {
			return err
		}
	}
	return nil
}

// ProfileValue is what someone's profile says in a field: the value, and
// the words a link shows.
type ProfileValue struct {
	Value string `json:"value"`
	Alt   string `json:"alt"`
}

// ProfileValues are what a person's profile says in their organization's
// fields.
func (store *Store) ProfileValues(ctx context.Context, user int64, org string) (map[string]ProfileValue, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT v.field, v.value, v.alt FROM profile_values AS v JOIN profile_fields AS f ON f.id = v.field WHERE v.user = ? AND f.org = ?`, user, org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := map[string]ProfileValue{}
	for rows.Next() {
		field, one := "", ProfileValue{}
		if err := rows.Scan(&field, &one.Value, &one.Alt); err != nil {
			return nil, err
		}
		values[field] = one
	}
	return values, rows.Err()
}

// SetProfileValue writes one, "" taking it away.
func (w *Writer) SetProfileValue(user int64, field string, value ProfileValue) error {
	if value.Value == "" {
		_, err := w.exec(`DELETE FROM profile_values WHERE user = ? AND field = ?`, user, field)
		return err
	}
	_, err := w.exec(`INSERT INTO profile_values (user, field, value, alt) VALUES (?, ?, ?, ?) ON CONFLICT (user, field) DO UPDATE SET value = excluded.value, alt = excluded.alt`,
		user, field, value.Value, value.Alt)
	return err
}
