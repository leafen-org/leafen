package store

import (
	"context"
	"database/sql"
)

// ReadPlace reads, over a connection of its own to the directory's file, what
// says which units a person is in: the units, the settings of one type set on
// them, and where an administrator put the person. The file may be at any step
// a release left it at (account.Rest), so nothing else of it is asked for.
func ReadPlace(ctx context.Context, db *sql.DB, person, setting string) (Contents, error) {
	const first = `(SELECT id FROM organizations ORDER BY created_time, id LIMIT 1)`
	held := Contents{People: map[string]string{}}
	err := each(ctx, db, `SELECT id, COALESCE(parent_id, '') FROM org_units WHERE ? <> '' AND organization_id = `+first+` ORDER BY created_time, id`, person,
		func(rows *sql.Rows) error {
			unit := Unit{}
			err := rows.Scan(&unit.ID, &unit.Parent)
			held.Units = append(held.Units, unit)
			return err
		})
	if err == nil {
		err = each(ctx, db, `SELECT org_unit_id, setting_type, value FROM org_unit_settings WHERE setting_type = ? ORDER BY org_unit_id`, setting,
			func(rows *sql.Rows) error {
				one := Setting{}
				err := rows.Scan(&one.Unit, &one.Type, &one.Value)
				held.Settings = append(held.Settings, one)
				return err
			})
	}
	if err == nil {
		err = each(ctx, db, `SELECT org_unit_id FROM people WHERE user_id = ?`, person, func(rows *sql.Rows) error {
			unit := ""
			err := rows.Scan(&unit)
			held.People[person] = unit
			return err
		})
	}
	return held, err
}
