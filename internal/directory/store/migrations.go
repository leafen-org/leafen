package store

import (
	"context"
	"fmt"
	"time"
)

// A migration brings the directory's tables from the version before it to
// its own. The versions are the directory's own, counted in directory.db
// alone.
type migration struct {
	version int
	sql     string
}

// migrations are applied in order, each once, each in a transaction of its
// own. A released migration is never edited; a change is a new one.
var migrations = []migration{
	{1, `
-- The organization the family of services (drive, office, calendar, mail)
-- shares on a server. A server has one, made when a service of the family is
-- first used; the table keeps room for more.
CREATE TABLE organizations (
	id           TEXT PRIMARY KEY,
	name         TEXT NOT NULL DEFAULT '',
	created_time TEXT NOT NULL
);

-- Organizational units: a tree under each organization, its top one first.
CREATE TABLE org_units (
	id              TEXT PRIMARY KEY,
	organization_id TEXT NOT NULL REFERENCES organizations(id),
	parent_id       TEXT REFERENCES org_units(id),
	name            TEXT NOT NULL,
	description     TEXT NOT NULL DEFAULT '',
	created_time    TEXT NOT NULL
);
CREATE INDEX org_units_parent ON org_units(parent_id);
CREATE UNIQUE INDEX org_units_top ON org_units(organization_id) WHERE parent_id IS NULL;

-- People put in a unit below the top one, by the server's account ID. An
-- account with no row is in the top unit.
CREATE TABLE people (
	user_id         TEXT PRIMARY KEY,
	organization_id TEXT NOT NULL REFERENCES organizations(id),
	org_unit_id     TEXT NOT NULL REFERENCES org_units(id),
	placed_time     TEXT NOT NULL
);
CREATE INDEX people_unit ON people(org_unit_id);

-- The admin console's settings, by organizational unit: a unit holds only
-- the settings set on it, each a type as the Policy API names them, its
-- beginning the service's ("drive_and_docs.external_sharing"), with its value
-- as JSON; every other setting comes from the unit above it, the top one's from
-- the service's defaults.
CREATE TABLE org_unit_settings (
	org_unit_id  TEXT NOT NULL REFERENCES org_units(id) ON DELETE CASCADE,
	setting_type TEXT NOT NULL,
	value        TEXT NOT NULL,
	updated_time TEXT NOT NULL,
	PRIMARY KEY (org_unit_id, setting_type)
);

-- The mail domains an organization lets its people share with when sharing
-- outside it is limited to allowlisted domains.
CREATE TABLE allowed_domains (
	organization_id TEXT NOT NULL REFERENCES organizations(id),
	domain          TEXT NOT NULL,
	PRIMARY KEY (organization_id, domain)
);
`},
	{2, `
-- How many times the organization changed, the directory's own rows alone:
-- what a service compares to know whether to read it again.
ALTER TABLE organizations ADD COLUMN changes INTEGER NOT NULL DEFAULT 1;

-- What people say of themselves beside their account — a birthday, phones,
-- pronouns … — each with who sees it. The value is JSON; a field not there
-- says nothing.
CREATE TABLE profile_fields (
	user_id      TEXT NOT NULL,
	field        TEXT NOT NULL,
	value        TEXT NOT NULL,
	audience     TEXT NOT NULL CHECK (audience IN ('ONLY_ME', 'ORGANIZATION')),
	updated_time TEXT NOT NULL,
	PRIMARY KEY (user_id, field)
) WITHOUT ROWID;
CREATE INDEX profile_fields_shown ON profile_fields(field, audience);

-- People and the company's groups an administrator keeps out of what others
-- find (Google's includeInGlobalAddressList, false).
CREATE TABLE hidden (
	kind TEXT NOT NULL CHECK (kind IN ('person', 'group')),
	id   TEXT NOT NULL,
	PRIMARY KEY (kind, id)
) WITHOUT ROWID;

-- Custom directories: the groups whose people a unit finds, where its
-- visibility setting names one instead of everyone.
CREATE TABLE custom_directories (
	id              TEXT PRIMARY KEY,
	organization_id TEXT NOT NULL REFERENCES organizations(id),
	name            TEXT NOT NULL,
	created_time    TEXT NOT NULL
);
CREATE TABLE custom_directory_groups (
	directory_id TEXT NOT NULL REFERENCES custom_directories(id) ON DELETE CASCADE,
	group_id     TEXT NOT NULL,
	PRIMARY KEY (directory_id, group_id)
) WITHOUT ROWID;
`},
	{3, `
-- The admin console's settings on the company's groups, which win over those of
-- the units their people are in. The groups are the server's, named by their ID
-- alone; one it no longer has holds for no one. Of several groups a person is
-- in, the one with the lowest place among a setting's goes.
CREATE TABLE group_settings (
	setting_type TEXT NOT NULL,
	group_id     TEXT NOT NULL,
	value        TEXT NOT NULL,
	place        INTEGER NOT NULL,
	updated_time TEXT NOT NULL,
	PRIMARY KEY (setting_type, group_id)
) WITHOUT ROWID;
`},
	{4, `
-- What administrators did in the admin console, as Google's Reports API
-- tells an administrator's activity: who, when, through what, and the acts
-- as its events, JSON, with the names things had then. The row of a change
-- is written with it. It names the actor by the account's ID and as they
-- were called, so it still says who once the account is gone.
CREATE TABLE admin_events (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	time        TEXT NOT NULL,
	actor_id    TEXT NOT NULL,
	actor_name  TEXT NOT NULL,
	actor_email TEXT NOT NULL,
	caller      TEXT NOT NULL,
	events      TEXT NOT NULL
);
CREATE INDEX admin_events_actor ON admin_events(actor_id, id);
CREATE INDEX admin_events_time ON admin_events(time);
`},
	{5, `
-- A person's storage limit and a shared drive's are a setting each, so a
-- unit may set the one and go by the unit above it for the other.
INSERT INTO org_unit_settings (org_unit_id, setting_type, value, updated_time)
	SELECT org_unit_id, 'drive_and_docs.user_storage_limit',
		json_object('limitEnabled', json(CASE WHEN json_extract(value, '$.userLimitEnabled') THEN 'true' ELSE 'false' END),
			'limitBytes', COALESCE(json_extract(value, '$.userLimitBytes'), 0)), updated_time
	FROM org_unit_settings WHERE setting_type = 'drive_and_docs.storage_limits' AND json_valid(value);
INSERT INTO org_unit_settings (org_unit_id, setting_type, value, updated_time)
	SELECT org_unit_id, 'drive_and_docs.shared_drive_storage_limit',
		json_object('limitEnabled', json(CASE WHEN json_extract(value, '$.sharedDriveLimitEnabled') THEN 'true' ELSE 'false' END),
			'limitBytes', COALESCE(json_extract(value, '$.sharedDriveLimitBytes'), 0)), updated_time
	FROM org_unit_settings WHERE setting_type = 'drive_and_docs.storage_limits' AND json_valid(value);
DELETE FROM org_unit_settings WHERE setting_type = 'drive_and_docs.storage_limits';
INSERT INTO group_settings (setting_type, group_id, value, place, updated_time)
	SELECT 'drive_and_docs.user_storage_limit', group_id,
		json_object('limitEnabled', json(CASE WHEN json_extract(value, '$.userLimitEnabled') THEN 'true' ELSE 'false' END),
			'limitBytes', COALESCE(json_extract(value, '$.userLimitBytes'), 0)), place, updated_time
	FROM group_settings WHERE setting_type = 'drive_and_docs.storage_limits' AND json_valid(value);
DELETE FROM group_settings WHERE setting_type = 'drive_and_docs.storage_limits';
-- Whom people find is set on units alone.
DELETE FROM group_settings WHERE setting_type = 'directory.visibility';
`},
	{6, `
-- Target audiences: people and company groups files are shared with all at
-- once, beside the whole organization. A member is named by the account's or
-- the group's ID alone, as everywhere here.
CREATE TABLE audiences (
	id              TEXT PRIMARY KEY,
	organization_id TEXT NOT NULL,
	name            TEXT NOT NULL,
	description     TEXT NOT NULL DEFAULT '',
	created_time    TEXT NOT NULL
);
CREATE TABLE audience_members (
	audience_id TEXT NOT NULL REFERENCES audiences(id) ON DELETE CASCADE,
	kind        TEXT NOT NULL CHECK (kind IN ('user', 'group')),
	member_id   TEXT NOT NULL,
	PRIMARY KEY (audience_id, kind, member_id)
) WITHOUT ROWID;
CREATE INDEX audience_members_member ON audience_members(kind, member_id);
`},
	{7, `
-- Whom an invitation of a service's brought from outside: guests, unless
-- an administrator puts them in a unit or they are made a member elsewhere on
-- the server.
CREATE TABLE visitors (
	user_id   TEXT PRIMARY KEY,
	came_time TEXT NOT NULL
) WITHOUT ROWID;
`},
	{8, `
-- Which address an administrator did something from, kept from when one
-- turns that on: none is kept until then, nor of what was done before.
ALTER TABLE admin_events ADD COLUMN ip_address TEXT NOT NULL DEFAULT '';
`},
	{9, `
-- Whether a person's views are kept and whether they see the views of others
-- are a setting each, so a unit may set the one and go by the unit above it
-- for the other. A unit or a group that set the two sets both still.
INSERT INTO org_unit_settings (org_unit_id, setting_type, value, updated_time)
	SELECT org_unit_id, 'drive_and_docs.view_history_access',
		json_object('viewHistoryAccess', json_extract(value, '$.viewHistoryAccess')), updated_time
	FROM org_unit_settings
	WHERE setting_type = 'drive_and_docs.view_history' AND json_valid(value) AND json_extract(value, '$.viewHistoryAccess') IS NOT NULL;
UPDATE org_unit_settings SET value = json_remove(value, '$.viewHistoryAccess')
	WHERE setting_type = 'drive_and_docs.view_history' AND json_valid(value);
INSERT INTO group_settings (setting_type, group_id, value, place, updated_time)
	SELECT 'drive_and_docs.view_history_access', group_id,
		json_object('viewHistoryAccess', json_extract(value, '$.viewHistoryAccess')), place, updated_time
	FROM group_settings
	WHERE setting_type = 'drive_and_docs.view_history' AND json_valid(value) AND json_extract(value, '$.viewHistoryAccess') IS NOT NULL;
UPDATE group_settings SET value = json_remove(value, '$.viewHistoryAccess')
	WHERE setting_type = 'drive_and_docs.view_history' AND json_valid(value);
`},
}

// migrate applies the migrations the database hasn't had.
func (store *Store) migrate(ctx context.Context) error {
	if _, err := store.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS directory_migrations (
		version      INTEGER PRIMARY KEY,
		applied_time TEXT NOT NULL
	)`); err != nil {
		return fmt.Errorf("directory: migrations table: %w", err)
	}
	current, err := ReadVersion(ctx, store.db)
	if err != nil {
		return fmt.Errorf("directory: migrations: %w", err)
	}
	if latest := Newest(); current > latest {
		return fmt.Errorf("directory: %s is at version %d, newer than this build's %d", FileName, current, latest)
	}
	for _, step := range migrations {
		if step.version <= current {
			continue
		}
		tx, err := store.db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("directory: migration %d: %w", step.version, err)
		}
		_, err = tx.ExecContext(ctx, step.sql)
		if err == nil {
			_, err = tx.ExecContext(ctx, `INSERT INTO directory_migrations (version, applied_time) VALUES (?, ?)`,
				step.version, time.Now().UTC().Format(time.RFC3339Nano))
		}
		if err == nil {
			err = tx.Commit()
		}
		if err != nil {
			tx.Rollback()
			return fmt.Errorf("directory: migration %d: %w", step.version, err)
		}
	}
	return nil
}
