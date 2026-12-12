package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 956: what an SSO connection decided about its people outlives the
// connection. A suspension named its connection by a key that taking the
// connection away followed, so deleting a connection let everyone it had
// suspended sign in again and called off the deletions it had scheduled.
// The suspension keeps its connection's id now with no key on it: a
// connection taken away leaves its suspensions and scheduled deletions as
// they were, and takes the people its directory had turned off into
// suspensions of its own (the organization module's deletion route), which
// the server's administrators keep and lift in Managed accounts.

const managedUserSuspensionColumns = `[[connection_id]], [[user_id]], [[suspended_by]], [[suspended_at]], [[deletion_due_at]], [[deletion_job_id]], [[kept_suspension]]`

func ensureNativeManagedUserSuspensionsKeptSchema(app core.App) error {
	statements := []string{
		`CREATE TABLE {{leafen_managed_user_suspensions_next}} (
			[[connection_id]] TEXT NOT NULL CHECK (length([[connection_id]]) BETWEEN 1 AND 64),
			[[user_id]] TEXT NOT NULL REFERENCES {{users}} ([[id]]) ON DELETE CASCADE,
			[[suspended_by]] TEXT NOT NULL CHECK (length([[suspended_by]]) > 0),
			[[suspended_at]] INTEGER NOT NULL CHECK ([[suspended_at]] > 0),
			[[deletion_due_at]] INTEGER NOT NULL DEFAULT 0 CHECK ([[deletion_due_at]] >= 0),
			[[deletion_job_id]] TEXT NOT NULL DEFAULT '',
			[[kept_suspension]] INTEGER NOT NULL DEFAULT 0 CHECK ([[kept_suspension]] IN (0, 1)),
			PRIMARY KEY ([[connection_id]], [[user_id]])
		)`,
		`INSERT INTO {{leafen_managed_user_suspensions_next}} (` + managedUserSuspensionColumns + `)
			SELECT ` + managedUserSuspensionColumns + ` FROM {{leafen_managed_user_suspensions}}`,
		`DROP TABLE {{leafen_managed_user_suspensions}}`,
		`ALTER TABLE {{leafen_managed_user_suspensions_next}} RENAME TO {{leafen_managed_user_suspensions}}`,
		`CREATE INDEX [[idx_leafen_managed_user_suspensions_user]] ON {{leafen_managed_user_suspensions}} ([[user_id]])`,
	}
	// A suspension changes who may act, as 949 made it.
	for _, event := range []string{"INSERT", "UPDATE", "DELETE"} {
		statements = append(statements, `CREATE TRIGGER [[leafen_access_revision_`+managedUserSuspensionsTable+`_`+event+`]]
			AFTER `+event+` ON {{`+managedUserSuspensionsTable+`}}
			BEGIN UPDATE {{leafen_access_revision}} SET [[revision]] = [[revision]] + 1 WHERE [[singleton]] = 'access'; END`)
	}
	for _, statement := range statements {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeManagedUserSuspensionsKeptSchema(app)
}

func validateNativeManagedUserSuspensionsKeptSchema(app core.App) error {
	if err := requireTableColumns(app, managedUserSuspensionsTable,
		[]string{"connection_id", "user_id", "suspended_by", "suspended_at", "deletion_due_at", "deletion_job_id", "kept_suspension"}); err != nil {
		return err
	}
	var keyed, triggers, left int
	if err := app.DB().NewQuery(`SELECT
		(SELECT COUNT(*) FROM pragma_foreign_key_list('`+managedUserSuspensionsTable+`') WHERE [[table]] = '`+ssoConnectionsTable+`'),
		(SELECT COUNT(*) FROM [[sqlite_master]] WHERE [[type]] = 'trigger' AND [[tbl_name]] = '`+managedUserSuspensionsTable+`'
			AND [[name]] LIKE 'leafen\_access\_revision\_%' ESCAPE '\'),
		(SELECT COUNT(*) FROM [[sqlite_master]] WHERE [[name]] = 'leafen_managed_user_suspensions_next')`).
		Row(&keyed, &triggers, &left); err != nil {
		return err
	}
	if keyed != 0 || triggers != 3 || left != 0 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
