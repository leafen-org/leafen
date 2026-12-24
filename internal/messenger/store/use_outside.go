package store

import "context"

// OutsideUse is a day someone read or wrote on in a conversation shared with
// another organization.
type OutsideUse struct{ User, Day, Conversation int64 }

// OutsideUse are those days of an organization's people from one day to
// another: in the conversations of its own that others were let into, and in
// those another server keeps.
func (store *Store) OutsideUse(ctx context.Context, org string, from, to int64) ([]OutsideUse, error) {
	rows, err := store.db.QueryContext(ctx, `WITH RECURSIVE days(day) AS (SELECT ?2 UNION ALL SELECT day + 1 FROM days WHERE day < ?3)
		SELECT d.user, d.day, d.conversation FROM conversations AS c CROSS JOIN days JOIN daily_use AS d ON d.day = days.day AND d.conversation = c.pk
		WHERE c.org = ?1 AND (c.host_server IS NOT NULL OR EXISTS (SELECT 1 FROM connect_invites AS i WHERE i.conversation = c.pk AND i.status = 'approved'))`, org, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []OutsideUse{}
	for rows.Next() {
		one := OutsideUse{}
		if err := rows.Scan(&one.User, &one.Day, &one.Conversation); err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}

// ShownValues are, for each person of an organization, what their profile
// says in the fields that are on.
func (store *Store) ShownValues(ctx context.Context, org string) (map[int64]map[string]ProfileValue, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT v.user, v.field, v.value, v.alt FROM profile_values AS v
		JOIN profile_fields AS f ON f.id = v.field WHERE f.org = ? AND f.hidden = 0 AND v.value != ''`, org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := map[int64]map[string]ProfileValue{}
	for rows.Next() {
		var user int64
		var field string
		one := ProfileValue{}
		if err := rows.Scan(&user, &field, &one.Value, &one.Alt); err != nil {
			return nil, err
		}
		if values[user] == nil {
			values[user] = map[string]ProfileValue{}
		}
		values[user][field] = one
	}
	return values, rows.Err()
}
