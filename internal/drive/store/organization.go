package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"leafen.org/leafen/internal/directory"
)

// The organization was the drive's own until the family's services shared
// one (internal/directory): its name, units, settings, allowlisted domains
// and which unit each person is in. Migration 24 hands them over once.
//
// Two files can't change in one transaction, so the order is what keeps
// them: the directory takes the whole organization first, in a transaction
// of its own that is on the disk and read back the same before
// directory.Take returns; only then does the drive's transaction drop its
// tables and count the migration done. A stop before the first leaves the
// drive as it was and the directory without; a stop between the two leaves
// both with it, and the next start finds the directory holding one, takes
// nothing, and drops the drive's; a stop after the second leaves nothing to
// do. Nothing of the drive's is dropped in any start that didn't first see
// the directory hold an organization.
//
// The directory's own always wins: a drive.db put back alone from an older
// backup brings an organization the directory already has a newer one of,
// and its own is dropped. A unit the directory doesn't know, kept on a
// shared drive from such a backup, reads as the top one.

// handOver hands the directory the organization the drive's tables keep.
func handOver(ctx context.Context, db queryer, shared *directory.Directory) error {
	carried := directory.Carried{People: map[string]string{}}
	organization := &carried.Organization
	err := db.QueryRowContext(ctx, `SELECT id, name, created_time FROM organizations ORDER BY created_time LIMIT 1`).
		Scan(&organization.ID, &organization.Name, &organization.Created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	read := func(query string, row func(*sql.Rows) error) error {
		rows, err := db.QueryContext(ctx, query, organization.ID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			if err := row(rows); err != nil {
				return err
			}
		}
		return rows.Err()
	}
	err = read(`SELECT id, COALESCE(parent_id, ''), name, description, created_time FROM org_units WHERE organization_id = ?`,
		func(rows *sql.Rows) error {
			unit := directory.CarriedUnit{}
			err := rows.Scan(&unit.ID, &unit.Parent, &unit.Name, &unit.Description, &unit.Created)
			carried.Units = append(carried.Units, unit)
			return err
		})
	if err == nil {
		err = read(`SELECT s.org_unit_id, s.setting_type, s.value, s.updated_time FROM org_unit_settings s
			JOIN org_units u ON u.id = s.org_unit_id WHERE u.organization_id = ?`, func(rows *sql.Rows) error {
			setting := directory.CarriedSetting{}
			err := rows.Scan(&setting.Unit, &setting.Type, &setting.Value, &setting.Updated)
			carried.Settings = append(carried.Settings, setting)
			return err
		})
	}
	if err == nil {
		err = read(`SELECT domain FROM allowed_domains WHERE organization_id = ?`, func(rows *sql.Rows) error {
			domain := ""
			err := rows.Scan(&domain)
			carried.Domains = append(carried.Domains, domain)
			return err
		})
	}
	if err == nil {
		err = read(`SELECT user_id, org_unit_id FROM members WHERE organization_id = ?`, func(rows *sql.Rows) error {
			var person, unit string
			err := rows.Scan(&person, &unit)
			carried.People[person] = unit
			return err
		})
	}
	if err != nil {
		return err
	}
	_, err = shared.Take(ctx, carried)
	return err
}

// queryer reads from the drive's database.
type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// takeID keeps the drive's records under the directory's ID of the
// organization, each time the drive opens: should the two differ — either
// file was put back alone from a backup of before the other had it — the
// drive's records take the directory's, and a directory that holds none
// makes its organization under the drive's.
func (store *Store) takeID(ctx context.Context, shared *directory.Directory) error {
	var held string
	err := store.db.QueryRowContext(ctx, `SELECT id FROM organizations LIMIT 1`).Scan(&held)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	organization, err := shared.OrganizationAs(ctx, held)
	if err != nil || organization.ID == held {
		return err
	}
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `PRAGMA defer_foreign_keys = ON`); err != nil {
		return err
	}
	// An item shared with the whole organization names it as its domain.
	for _, kept := range []struct{ table, column string }{{"organizations", "id"}, {"members", "organization_id"},
		{"drives", "organization_id"}, {"files", "organization_id"}, {"purged_files", "organization_id"},
		{"permissions", "domain"}, {"purged_permissions", "domain"}} {
		if _, err := tx.ExecContext(ctx, `UPDATE `+kept.table+` SET `+kept.column+` = ? WHERE `+kept.column+` = ?`,
			organization.ID, held); err != nil {
			return fmt.Errorf("%s: %w", kept.table, err)
		}
	}
	return tx.Commit()
}
