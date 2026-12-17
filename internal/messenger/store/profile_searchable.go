package store

import "context"

// SearchedValue is what one person's profile says in a field its
// organization's administrators showed in search (searchable), and the
// section the field is in.
type SearchedValue struct {
	Field, Section string
	ProfileValue
}

// SearchableValues are, for each person of an organization, what their
// profile says in its fields shown in search and not turned off — what
// finds them as their names do.
func (store *Store) SearchableValues(ctx context.Context, org string) (map[int64][]SearchedValue, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT v.user, v.field, f.section, v.value, v.alt FROM profile_values AS v
		JOIN profile_fields AS f ON f.id = v.field WHERE f.org = ? AND f.searchable = 1 AND f.hidden = 0 AND v.value != ''`, org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := map[int64][]SearchedValue{}
	for rows.Next() {
		var user int64
		one := SearchedValue{}
		if err := rows.Scan(&user, &one.Field, &one.Section, &one.Value, &one.Alt); err != nil {
			return nil, err
		}
		values[user] = append(values[user], one)
	}
	return values, rows.Err()
}
