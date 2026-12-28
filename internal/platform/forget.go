package platform

import (
	"context"
	"database/sql"
	"fmt"

	"leafen.org/leafen/internal/datafiles"
)

// Letting go of the secrets the server's key no longer opens, when the key is
// lost for good and the server starts anew without it (datafiles.Unopened).
// What an app's people or administrators give again keeps its row holding a
// secret no key opens (datafiles.Forgotten), as one sealed with another
// server's key does: the app's secrets window says it needs entering again,
// an incoming webhook a new secret, an outside login asks its person to log
// in again. A login under way goes.

// appNamed is an app's name for a row naming its app_id.
const appNamed = `ifnull((SELECT coalesce(json_extract(manifest, '$.name.en'), (SELECT value FROM json_each(manifest, '$.name') LIMIT 1), slug)
	FROM apps WHERE apps.app_id = t.app_id), t.app_id)`

// platformLetGo is how a column's secrets are let go of: rows gives each
// row's rowid, its secret and what it belongs to, and where names the rows
// that hold one, of a table that holds other things too.
type platformLetGo struct {
	table, column, of, what, again string
	drop                           bool
	where                          string
}

var platformLetGoes = []platformLetGo{
	{table: "platform_settings", column: "value", of: `''`, what: "who stopped getting an app's mails", again: "they stop them again from the next one", where: ` AND t.key = '` + settingMailKey + `'`},
	{"app_secrets", "sealed", appNamed + ` || ' · ' || t.name`, "an app's secret", "enter it again in the app's secrets", false, ""},
	{"person_credentials", "sealed", appNamed, "a person's credential for an app", "they enter it again in the app", false, ""},
	{"hook_addresses", "sealed", appNamed + ` || ' · ' || t.name`, "a webhook address someone gave an app", "whoever added it enters it again in the app", false, ""},
	{"oauth_tokens", "access", appNamed + ` || ' · ' || t.provider`, "a login to an external service through an app", "its person logs in again", false, ""},
	{"oauth_tokens", "refresh", appNamed + ` || ' · ' || t.provider`, "a login to an external service through an app", "its person logs in again", false, ""},
	{"hook_secrets", "sealed", appNamed + ` || ' · ' || t.key`, "an app's incoming webhook secret", "make a new secret on the app's page and give it to the sender", false, ""},
	{"oauth_states", "verifier", `''`, "", "", true, ""},
	{"oauth_held", "tokens", `''`, "", "", true, ""},
}

// unopened names platform.db's secrets that opens doesn't open, and with
// forget lets go of them in one write.
func unopened(ctx context.Context, db *sql.DB, opens func(string) bool, forget bool) ([]datafiles.Lost, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	lost := []datafiles.Lost{}
	for _, way := range platformLetGoes {
		// The file may be of a Leafen from before the table.
		there := false
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = ?)`, way.table).Scan(&there); err != nil {
			return nil, err
		}
		if !there {
			continue
		}
		rows, err := tx.QueryContext(ctx, `SELECT t.rowid, t.`+way.column+`, `+way.of+` FROM `+way.table+` AS t WHERE t.`+way.column+` NOT IN ('', ?)`+way.where, datafiles.Forgotten)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", way.table, err)
		}
		found := []int64{}
		for rows.Next() {
			var row int64
			var sealed, of string
			if err := rows.Scan(&row, &sealed, &of); err != nil {
				rows.Close()
				return nil, err
			}
			if !opens(sealed) {
				found = append(found, row)
				// A login under way is let go of unnamed.
				said := datafiles.Lost{}
				if way.what != "" {
					said = datafiles.Lost{What: way.what, Of: of, Again: way.again}
				}
				lost = append(lost, said)
			}
		}
		if err := errorsOf(rows); err != nil {
			return nil, err
		}
		for _, row := range found {
			if !forget {
				break
			}
			query, args := `UPDATE `+way.table+` SET `+way.column+` = ? WHERE rowid = ?`, []any{datafiles.Forgotten, row}
			if way.drop {
				query, args = `DELETE FROM `+way.table+` WHERE rowid = ?`, []any{row}
			}
			if _, err := tx.ExecContext(ctx, query, args...); err != nil {
				return nil, fmt.Errorf("%s: %w", way.table, err)
			}
		}
	}
	if !forget {
		return lost, nil
	}
	return lost, tx.Commit()
}

// errorsOf closes rows read to their end and says what went wrong reading them.
func errorsOf(rows *sql.Rows) error {
	err := rows.Err()
	if closed := rows.Close(); err == nil {
		err = closed
	}
	return err
}
