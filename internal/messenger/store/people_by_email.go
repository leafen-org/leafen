package store

import (
	"context"
	"strings"
	"unicode/utf8"
)

// stepEmailIndex has a person found by their email in an organization at
// once, however many people it has: by its letters lowered as SQLite lowers
// them, A to Z.
const stepEmailIndex = `
CREATE INDEX profiles_email ON profiles(org, lower(email)) WHERE email != '';
`

// PeopleByEmail are the members of a workspace whose email is email, the
// case of its letters aside, and who are still in it — neither deactivated
// nor gone from it —, by real name as People has them. Every place that
// finds someone by their email asks here: an app's users.lookupByEmail, a
// webhook's "사용자 이메일", another server asking, a Slack bridge's
// newcomer.
func (store *Store) PeopleByEmail(ctx context.Context, workspace Workspace, email string) ([]Person, error) {
	email = strings.TrimSpace(email)
	if email == "" {
		return []Person{}, nil
	}
	// The index has an email lowered A to Z alone; one with other letters is
	// compared as Go lowers them, over the workspace's members with an email.
	same := `lower(p.email) = lower(?3)`
	if !ascii(email) {
		same = `1`
	}
	rows, err := store.db.QueryContext(ctx, `SELECT `+personColumns+`
		FROM profiles AS p JOIN users AS u ON u.pk = p.user
		JOIN workspace_members AS wm ON wm.user = u.pk AND wm.workspace = ?2
		WHERE p.org = ?1 AND p.email != '' AND `+same+` AND u.deactivated_at IS NULL AND wm.left_at IS NULL
		ORDER BY lower(coalesce(nullif(p.real_name, ''), u.tomb_name, u.id))`, workspace.Org, workspace.ID, email)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	people := []Person{}
	for rows.Next() {
		person, err := scanPerson(rows.Scan)
		if err != nil {
			return nil, err
		}
		if strings.EqualFold(person.Profile.Email, email) {
			people = append(people, person)
		}
	}
	return people, rows.Err()
}

// ascii says whether words are of A to Z and the rest of ASCII alone.
func ascii(words string) bool {
	for at := 0; at < len(words); at++ {
		if words[at] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}
