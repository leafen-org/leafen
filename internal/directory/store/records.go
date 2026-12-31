package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/nothingdone"
)

// Organization is the organization's row; Changes counts the changes made
// to all the directory holds.
type Organization struct {
	ID, Name, Created string
	Changes           int64
}

// Unit is an organizational unit's row; the top one has no Parent.
type Unit struct {
	ID, Parent, Name, Description, Created string
}

// Setting is a setting set on a unit: its type and its value as JSON.
type Setting struct {
	Unit, Type, Value, Updated string
}

// GroupSetting is a setting set on a group: its type, its value as JSON and
// its place among the groups that setting is set on, the lowest first.
type GroupSetting struct {
	Type, Group, Value string
	Place              int
	Updated            string
}

// CustomDirectory is a custom directory: its name and its groups, in order.
type CustomDirectory struct {
	ID, Name, Created string
	Groups            []string
}

// Hidden is a person or a group others don't find.
type Hidden struct{ Kind, ID string }

// The kinds of Hidden.
const (
	HiddenPerson = "person"
	HiddenGroup  = "group"
)

// Contents are what the directory holds but people's profiles: the
// organization (its ID "" when there is none yet), its units, the settings
// set on them, the settings set on groups by type and in their places, the
// allowlisted domains in order, the people put in a unit below the top one,
// the custom directories and who is hidden.
type Contents struct {
	Organization Organization
	Units        []Unit
	Settings     []Setting
	Groups       []GroupSetting
	Domains      []string
	People       map[string]string
	Custom       []CustomDirectory
	Audiences    []Audience
	Hidden       []Hidden
	// Visitors are whom an invitation brought from outside.
	Visitors []string
}

// Top is the top unit's ID, "" for contents with none.
func (contents Contents) Top() string {
	for _, unit := range contents.Units {
		if unit.Parent == "" {
			return unit.ID
		}
	}
	return ""
}

// Read reads all the directory holds.
func (store *Store) Read(ctx context.Context) (Contents, error) {
	tx, err := store.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Contents{}, err
	}
	defer tx.Rollback()
	held := Contents{People: map[string]string{}}
	err = tx.QueryRowContext(ctx, `SELECT id, name, created_time, changes FROM organizations ORDER BY created_time, id LIMIT 1`).
		Scan(&held.Organization.ID, &held.Organization.Name, &held.Organization.Created, &held.Organization.Changes)
	if errors.Is(err, sql.ErrNoRows) {
		return held, nil
	}
	if err != nil {
		return held, err
	}
	err = each(ctx, tx, `SELECT id, COALESCE(parent_id, ''), name, description, created_time FROM org_units
		WHERE organization_id = ? ORDER BY created_time, id`, held.Organization.ID, func(rows *sql.Rows) error {
		unit := Unit{}
		err := rows.Scan(&unit.ID, &unit.Parent, &unit.Name, &unit.Description, &unit.Created)
		held.Units = append(held.Units, unit)
		return err
	})
	if err == nil {
		err = each(ctx, tx, `SELECT s.org_unit_id, s.setting_type, s.value, s.updated_time FROM org_unit_settings s
			JOIN org_units u ON u.id = s.org_unit_id WHERE u.organization_id = ? ORDER BY s.org_unit_id, s.setting_type`,
			held.Organization.ID, func(rows *sql.Rows) error {
				setting := Setting{}
				err := rows.Scan(&setting.Unit, &setting.Type, &setting.Value, &setting.Updated)
				held.Settings = append(held.Settings, setting)
				return err
			})
	}
	if err == nil {
		// The company's groups', whatever the organization's ID.
		err = each(ctx, tx, `SELECT setting_type, group_id, value, place, updated_time FROM group_settings WHERE ? <> ''
			ORDER BY setting_type, place, group_id`, held.Organization.ID, func(rows *sql.Rows) error {
			setting := GroupSetting{}
			err := rows.Scan(&setting.Type, &setting.Group, &setting.Value, &setting.Place, &setting.Updated)
			held.Groups = append(held.Groups, setting)
			return err
		})
	}
	if err == nil {
		err = each(ctx, tx, `SELECT domain FROM allowed_domains WHERE organization_id = ? ORDER BY domain`,
			held.Organization.ID, func(rows *sql.Rows) error {
				domain := ""
				err := rows.Scan(&domain)
				held.Domains = append(held.Domains, domain)
				return err
			})
	}
	if err == nil {
		err = each(ctx, tx, `SELECT user_id, org_unit_id FROM people WHERE organization_id = ?`,
			held.Organization.ID, func(rows *sql.Rows) error {
				var person, unit string
				err := rows.Scan(&person, &unit)
				held.People[person] = unit
				return err
			})
	}
	if err == nil {
		err = each(ctx, tx, `SELECT d.id, d.name, d.created_time, COALESCE(g.group_id, '') FROM custom_directories d
			LEFT JOIN custom_directory_groups g ON g.directory_id = d.id WHERE d.organization_id = ?
			ORDER BY d.name COLLATE NOCASE, d.id, g.group_id`, held.Organization.ID, func(rows *sql.Rows) error {
			custom, group := CustomDirectory{}, ""
			if err := rows.Scan(&custom.ID, &custom.Name, &custom.Created, &group); err != nil {
				return err
			}
			if last := len(held.Custom) - 1; last < 0 || held.Custom[last].ID != custom.ID {
				held.Custom = append(held.Custom, custom)
			}
			if last := &held.Custom[len(held.Custom)-1]; group != "" {
				last.Groups = append(last.Groups, group)
			}
			return nil
		})
	}
	if err == nil {
		held.Audiences, err = readAudiences(ctx, tx, held.Organization.ID)
	}
	if err == nil {
		// Everyone's, whatever the organization's ID.
		err = each(ctx, tx, `SELECT kind, id FROM hidden WHERE ? <> '' ORDER BY kind, id`, held.Organization.ID, func(rows *sql.Rows) error {
			hidden := Hidden{}
			err := rows.Scan(&hidden.Kind, &hidden.ID)
			held.Hidden = append(held.Hidden, hidden)
			return err
		})
	}
	if err == nil {
		err = each(ctx, tx, `SELECT user_id FROM visitors WHERE ? <> ''`, held.Organization.ID, func(rows *sql.Rows) error {
			var person string
			err := rows.Scan(&person)
			held.Visitors = append(held.Visitors, person)
			return err
		})
	}
	return held, err
}

// each runs read on every row of a query.
func each(ctx context.Context, tx interface {
	QueryContext(ctx context.Context, query string, arguments ...any) (*sql.Rows, error)
}, query string, organization string, read func(*sql.Rows) error) error {
	rows, err := tx.QueryContext(ctx, query, organization)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := read(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// Write puts an organization, its units, settings, domains and people in
// place of those the directory holds, whole or not at all, and is on the
// disk when it returns (Open): whoever handed them over may let go of its
// own copy only then. The settings on groups, the custom directories, the
// target audiences, who is hidden and people's profiles stay as they are.
func (store *Store) Write(ctx context.Context, contents Contents) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return nothingdone.Held(ctx, err, false)
	}
	defer tx.Rollback()
	// The units name each other, and come in any order.
	for _, statement := range []string{`PRAGMA defer_foreign_keys = ON`, `DELETE FROM people`, `DELETE FROM org_unit_settings`,
		`DELETE FROM allowed_domains`, `DELETE FROM org_units`, `DELETE FROM organizations`} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	organization := contents.Organization
	if _, err := tx.ExecContext(ctx, `INSERT INTO organizations (id, name, created_time, changes) VALUES (?, ?, ?, ?)`,
		organization.ID, organization.Name, organization.Created, organization.Changes); err != nil {
		return err
	}
	for _, unit := range contents.Units {
		if err := insertUnit(ctx, tx, organization.ID, unit); err != nil {
			return err
		}
	}
	for _, setting := range contents.Settings {
		if _, err := tx.ExecContext(ctx, `INSERT INTO org_unit_settings (org_unit_id, setting_type, value, updated_time) VALUES (?, ?, ?, ?)`,
			setting.Unit, setting.Type, setting.Value, setting.Updated); err != nil {
			return err
		}
	}
	for _, domain := range contents.Domains {
		if _, err := tx.ExecContext(ctx, `INSERT INTO allowed_domains (organization_id, domain) VALUES (?, ?)`, organization.ID, domain); err != nil {
			return err
		}
	}
	now := stamp()
	for person, unit := range contents.People {
		if _, err := tx.ExecContext(ctx, `INSERT INTO people (user_id, organization_id, org_unit_id, placed_time) VALUES (?, ?, ?, ?)`,
			person, organization.ID, unit, now); err != nil {
			return err
		}
	}
	nothingdone.Did(ctx)
	return tx.Commit()
}

func insertUnit(ctx context.Context, tx *sql.Tx, organization string, unit Unit) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO org_units (id, organization_id, parent_id, name, description, created_time)
		VALUES (?, ?, NULLIF(?, ''), ?, ?, ?)`, unit.ID, organization, unit.Parent, unit.Name, unit.Description, unit.Created)
	return err
}

// statement is one change to make.
type statement struct {
	query string
	args  []any
}

// change makes changes together, and counts them as one change of the
// organization's, with what it was told to say of them (Telling).
func (store *Store) change(ctx context.Context, statements ...statement) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return nothingdone.Held(ctx, err, false)
	}
	defer tx.Rollback()
	if event, told := ctx.Value(telling{}).(AdminEvent); told {
		statements = append(statements, event.kept())
	}
	for _, each := range append(statements, statement{query: `UPDATE organizations SET changes = changes + 1`}) {
		if _, err := tx.ExecContext(ctx, each.query, each.args...); err != nil {
			return err
		}
	}
	nothingdone.Did(ctx)
	return tx.Commit()
}

// Rename names the organization.
func (store *Store) Rename(ctx context.Context, organization, name string) error {
	return store.change(ctx, statement{`UPDATE organizations SET name = ? WHERE id = ?`, []any{name, organization}})
}

// AddUnit adds a unit.
func (store *Store) AddUnit(ctx context.Context, organization string, unit Unit) error {
	return store.change(ctx, statement{`INSERT INTO org_units (id, organization_id, parent_id, name, description, created_time)
		VALUES (?, ?, ?, ?, ?, ?)`, []any{unit.ID, organization, unit.Parent, unit.Name, unit.Description, unit.Created}})
}

// ChangeUnit writes a unit's name, description and parent.
func (store *Store) ChangeUnit(ctx context.Context, unit Unit) error {
	return store.change(ctx, statement{`UPDATE org_units SET name = ?, description = ?, parent_id = NULLIF(?, '') WHERE id = ?`,
		[]any{unit.Name, unit.Description, unit.Parent, unit.ID}})
}

// RemoveUnit removes a unit and the settings set on it; one that still
// holds people or units is refused by the tables' own references.
func (store *Store) RemoveUnit(ctx context.Context, id string) error {
	return store.change(ctx, statement{`DELETE FROM org_units WHERE id = ?`, []any{id}})
}

// Place puts a person in a unit, or, with none, back in the top one.
func (store *Store) Place(ctx context.Context, organization, person, unit string) error {
	if unit == "" {
		return store.change(ctx, statement{`DELETE FROM people WHERE user_id = ?`, []any{person}})
	}
	return store.change(ctx, statement{`INSERT INTO people (user_id, organization_id, org_unit_id, placed_time) VALUES (?, ?, ?, ?)
		ON CONFLICT (user_id) DO UPDATE SET organization_id = excluded.organization_id, org_unit_id = excluded.org_unit_id,
			placed_time = excluded.placed_time`, []any{person, organization, unit, stamp()}})
}

// Visit keeps that an invitation brought a person from outside.
func (store *Store) Visit(ctx context.Context, person string) error {
	return store.change(ctx, statement{`INSERT OR IGNORE INTO visitors (user_id, came_time) VALUES (?, ?)`, []any{person, stamp()}})
}

// Forget lets go of all the directory holds of a person.
func (store *Store) Forget(ctx context.Context, person string) error {
	return store.change(ctx, statement{`DELETE FROM people WHERE user_id = ?`, []any{person}},
		statement{`DELETE FROM visitors WHERE user_id = ?`, []any{person}},
		statement{`DELETE FROM profile_fields WHERE user_id = ?`, []any{person}},
		statement{`DELETE FROM audience_members WHERE kind = 'user' AND member_id = ?`, []any{person}},
		statement{`DELETE FROM hidden WHERE kind = ? AND id = ?`, []any{HiddenPerson, person}})
}

// Hide keeps a person or a group out of what others find, or lets them be
// found again.
func (store *Store) Hide(ctx context.Context, what Hidden, hide bool) error {
	if hide {
		return store.change(ctx, statement{`INSERT OR IGNORE INTO hidden (kind, id) VALUES (?, ?)`, []any{what.Kind, what.ID}})
	}
	return store.change(ctx, statement{`DELETE FROM hidden WHERE kind = ? AND id = ?`, []any{what.Kind, what.ID}})
}

// Set sets a setting on a unit.
func (store *Store) Set(ctx context.Context, setting Setting) error {
	return store.change(ctx, statement{`INSERT INTO org_unit_settings (org_unit_id, setting_type, value, updated_time) VALUES (?, ?, ?, ?)
		ON CONFLICT (org_unit_id, setting_type) DO UPDATE SET value = excluded.value, updated_time = excluded.updated_time`,
		[]any{setting.Unit, setting.Type, setting.Value, setting.Updated}})
}

// Clear takes a setting off a unit.
func (store *Store) Clear(ctx context.Context, unit, settingType string) error {
	return store.change(ctx, statement{`DELETE FROM org_unit_settings WHERE org_unit_id = ? AND setting_type = ?`, []any{unit, settingType}})
}

// SetOnGroup sets a setting on a group, one it wasn't set on going after
// every other.
func (store *Store) SetOnGroup(ctx context.Context, setting GroupSetting) error {
	return store.change(ctx, statement{`INSERT INTO group_settings (setting_type, group_id, value, place, updated_time)
		VALUES (?, ?, ?, (SELECT COALESCE(MAX(place), 0) + 1 FROM group_settings WHERE setting_type = ?), ?)
		ON CONFLICT (setting_type, group_id) DO UPDATE SET value = excluded.value, updated_time = excluded.updated_time`,
		[]any{setting.Type, setting.Group, setting.Value, setting.Type, setting.Updated}})
}

// ClearOnGroup takes a setting off a group.
func (store *Store) ClearOnGroup(ctx context.Context, group, settingType string) error {
	return store.change(ctx, statement{`DELETE FROM group_settings WHERE setting_type = ? AND group_id = ?`, []any{settingType, group}})
}

// PlaceGroups puts the groups a setting is set on in an order, the first
// the one that wins.
func (store *Store) PlaceGroups(ctx context.Context, settingType string, groups []string) error {
	statements := []statement{}
	for at, group := range groups {
		statements = append(statements, statement{`UPDATE group_settings SET place = ? WHERE setting_type = ? AND group_id = ?`, []any{at + 1, settingType, group}})
	}
	return store.change(ctx, statements...)
}

// SetDomains puts domains in place of the organization's allowlisted ones.
func (store *Store) SetDomains(ctx context.Context, organization string, domains []string) error {
	statements := []statement{{`DELETE FROM allowed_domains WHERE organization_id = ?`, []any{organization}}}
	for _, domain := range domains {
		statements = append(statements, statement{`INSERT OR IGNORE INTO allowed_domains (organization_id, domain) VALUES (?, ?)`,
			[]any{organization, domain}})
	}
	return store.change(ctx, statements...)
}

// PutCustomDirectory makes a custom directory, or writes its name and groups.
func (store *Store) PutCustomDirectory(ctx context.Context, organization string, custom CustomDirectory) error {
	statements := []statement{{`INSERT INTO custom_directories (id, organization_id, name, created_time) VALUES (?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name`, []any{custom.ID, organization, custom.Name, custom.Created}},
		{`DELETE FROM custom_directory_groups WHERE directory_id = ?`, []any{custom.ID}}}
	for _, group := range custom.Groups {
		statements = append(statements, statement{`INSERT OR IGNORE INTO custom_directory_groups (directory_id, group_id) VALUES (?, ?)`,
			[]any{custom.ID, group}})
	}
	return store.change(ctx, statements...)
}

// RemoveCustomDirectory removes a custom directory.
func (store *Store) RemoveCustomDirectory(ctx context.Context, id string) error {
	return store.change(ctx, statement{`DELETE FROM custom_directories WHERE id = ?`, []any{id}})
}

// ProfileField is one thing a person says of themselves: its name, its
// value as JSON and who sees it.
type ProfileField struct {
	Person, Field, Value, Audience string
}

// PutProfile writes fields of a person's profile, an empty value taking one
// away.
func (store *Store) PutProfile(ctx context.Context, fields []ProfileField) error {
	statements := []statement{}
	for _, field := range fields {
		if field.Value == "" {
			statements = append(statements, statement{`DELETE FROM profile_fields WHERE user_id = ? AND field = ?`, []any{field.Person, field.Field}})
			continue
		}
		statements = append(statements, statement{`INSERT INTO profile_fields (user_id, field, value, audience, updated_time) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (user_id, field) DO UPDATE SET value = excluded.value, audience = excluded.audience, updated_time = excluded.updated_time`,
			[]any{field.Person, field.Field, field.Value, field.Audience, stamp()}})
	}
	return store.change(ctx, statements...)
}

// Profiles reads the fields of people's profiles that an audience sees, or
// every field with none named.
func (store *Store) Profiles(ctx context.Context, people []string, audience string) ([]ProfileField, error) {
	fields := []ProfileField{}
	for some := range slices.Chunk(people, 500) {
		args := []any{audience, audience}
		for _, person := range some {
			args = append(args, person)
		}
		if err := store.profileFields(ctx, &fields, `(? = '' OR audience = ?) AND user_id IN (?`+strings.Repeat(", ?", len(some)-1)+`)`, args); err != nil {
			return nil, err
		}
	}
	return fields, nil
}

// ProfilesWith reads one field of everyone's that an audience sees.
func (store *Store) ProfilesWith(ctx context.Context, field, audience string) ([]ProfileField, error) {
	fields := []ProfileField{}
	err := store.profileFields(ctx, &fields, `field = ? AND audience = ?`, []any{field, audience})
	return fields, err
}

func (store *Store) profileFields(ctx context.Context, into *[]ProfileField, where string, args []any) error {
	rows, err := store.db.QueryContext(ctx, `SELECT user_id, field, value, audience FROM profile_fields WHERE `+where+` ORDER BY user_id, field`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		field := ProfileField{}
		if err := rows.Scan(&field.Person, &field.Field, &field.Value, &field.Audience); err != nil {
			return err
		}
		*into = append(*into, field)
	}
	return rows.Err()
}

// stamp is the time as the directory writes times, in UTC to the millisecond.
func stamp() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
}
