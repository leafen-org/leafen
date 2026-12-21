package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"leafen.org/leafen/internal/datafiles"
)

// Letting go of the secrets the server's key no longer opens, when the key is
// lost for good and the server starts anew without it (datafiles.Unopened).
// What must be made anew keeps its place holding a secret no key opens
// (forgotten), so whoever needs it is told it can't be opened, as of one
// sealed with another server's key: an app's page offers to renew it, a
// bridge says to connect again. What the messenger makes again by itself —
// its key among other servers, its login keys, its files' address key — and
// what only waits to go out are taken away.

// forgotten is a secret let go of, as the file keeps it.
const forgotten = sealedMark + datafiles.Forgotten

// letGo is how a column's secrets are let go of: which rows hold one (rows
// gives each one's key, the secret, what it belongs to and whether to name
// it), what is lost and what brings it back, and whether its row goes.
type letGo struct {
	table, column, rows, key, what, again string
	drop                                  bool
}

// letGoes are the sealed columns' (sealedColumns): each has its way.
var letGoes = []letGo{
	{"apps", "client_secret", `SELECT id, client_secret, name, deleted_at IS NULL FROM apps`, "id = ?1",
		"an app's client secret", "the app still proves itself with it; Renew on the app's page shows a new one", false},
	{"apps", "signing_secret", `SELECT id, signing_secret, name, deleted_at IS NULL FROM apps`, "id = ?1",
		"an app's signing secret", "Renew it on the app's page and give the app the new one; until then nothing is sent to the app", false},
	{"app_auth_secrets", "secret", `SELECT json_array(app, provider), secret, ifnull((SELECT name FROM apps WHERE id = app), app) || ' · ' || provider, 1 FROM app_auth_secrets`,
		"app = json_extract(?1, '$[0]') AND provider = json_extract(?1, '$[1]')",
		"an app's client secret for an external service", "enter it again on the app's page", false},
	{"app_external_auths", "secret", `SELECT id, secret, ifnull((SELECT name FROM apps WHERE id = app), app) || ' · ' || provider, 1 FROM app_external_auths`, "id = ?1",
		"a person's login to an external service through an app", "they log in to it again", false},
	{"slack_links", "bot_token", `SELECT id, bot_token, team_name, 1 FROM slack_links`, "id = ?1",
		"a Slack connection's tokens", "connect it to Slack again under Slack connection", false},
	{"slack_links", "app_token", `SELECT id, app_token, team_name, 1 FROM slack_links`, "id = ?1",
		"a Slack connection's tokens", "connect it to Slack again under Slack connection", false},
	{"workflows", "secret", `SELECT id, secret, title, deleted_at IS NULL AND published IS NOT NULL FROM workflows`, "id = ?1",
		"a workflow's web request address", "its address no longer starts it: Regenerate URL where it starts, in its builder, gives it a new one", false},
	{"connect_invites", "secret", `SELECT id, secret, coalesce(nullif(email, ''), nullif(host, ''), id), status = 'pending' FROM connect_invites`, "id = ?1",
		"an invitation to share a channel, waiting", "send it again", false},
	{"dm_invites", "secret", `SELECT id, secret, email, status = 'pending' FROM dm_invites`, "id = ?1",
		"an invitation to a direct message, waiting", "send it again", false},
	{"incoming_invites", "secret", `SELECT id, secret, host, status = 'pending' FROM incoming_invites`, "id = ?1",
		"an invitation from another server, waiting to be taken", "ask for it again", false},
	// Made anew the first time it is asked for; the servers that knew this
	// one by it are named below (knewByKey).
	{"server_identity", "private_key", `SELECT id, private_key, '', 0 FROM server_identity`, "id = ?1", "", "", true},
	{"oidc_keys", "private_pem", `SELECT kid, private_pem, '', 0 FROM oidc_keys`, "kid = ?1", "", "", true},
	{"messenger_meta", "value", `SELECT key, value, '', EXISTS (SELECT 1 FROM files WHERE public_at IS NOT NULL) FROM messenger_meta WHERE key = '` + linkKeyName + `'`,
		"key = ?1", "public files' addresses", "share each file publicly again for a new address", true},
	{"event_deliveries", "payload", `SELECT id, payload, '', 1 FROM event_deliveries WHERE payload LIKE '%"bot_access_token":%'`, "id = ?1",
		"an event waiting to go to an app", "", true},
	{"outbound", "job", `SELECT seq, job, '', 1 FROM outbound WHERE job LIKE '%"op":"invite.direct"%'`, "seq = ?1",
		"an invitation waiting to go to another server", "send it again", true},
}

// Unopened names the file's secrets that opens doesn't open, and with forget
// lets go of them in one write (datafiles.Unopened).
func Unopened(ctx context.Context, db *sql.DB, opens func(string) bool, forget bool) ([]datafiles.Lost, error) {
	version, err := FileVersion(ctx, db)
	if err != nil || version < sealedVersion {
		return nil, err
	}
	if len(letGoes) != len(sealedColumns) {
		return nil, fmt.Errorf("messenger store: %d encrypted columns, %d ways to let them go", len(sealedColumns), len(letGoes))
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
		return nil, err
	}
	lost, err := letGoOf(ctx, conn, opens, forget)
	if err == nil && forget {
		_, err = conn.ExecContext(ctx, `COMMIT`)
	}
	if err != nil || !forget {
		_, _ = conn.ExecContext(context.WithoutCancel(ctx), `ROLLBACK`)
	}
	return lost, err
}

func letGoOf(ctx context.Context, conn *sql.Conn, opens func(string) bool, forget bool) ([]datafiles.Lost, error) {
	lost := []datafiles.Lost{}
	identity := false
	for index, way := range letGoes {
		if column := sealedColumns[index]; column.table != way.table || column.column != way.column {
			return nil, fmt.Errorf("messenger store: %s.%s has no way to let it go", column.table, column.column)
		}
		found, err := unopenedIn(ctx, conn, way, opens)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", way.table, err)
		}
		for _, one := range found {
			identity = identity || way.table == "server_identity"
			// One nobody need do anything for is let go of all the same,
			// unnamed.
			said := datafiles.Lost{}
			if one.shown && way.what != "" {
				said = datafiles.Lost{What: way.what, Of: one.of, Again: way.again}
			}
			lost = append(lost, said)
			if !forget {
				continue
			}
			query, args := `UPDATE `+way.table+` SET `+way.column+` = ?2 WHERE `+way.key, []any{one.key, forgotten}
			if way.drop {
				query, args = `DELETE FROM `+way.table+` WHERE `+way.key, []any{one.key}
			}
			if _, err := conn.ExecContext(ctx, query, args...); err != nil {
				return nil, fmt.Errorf("%s: %w", way.table, err)
			}
		}
	}
	if identity {
		knew, err := knewByKey(ctx, conn)
		if err != nil {
			return nil, err
		}
		lost = append(lost, knew...)
	}
	return lost, nil
}

// unopenedRow is a row whose secret the key at hand doesn't open.
type unopenedRow struct {
	key, of string
	shown   bool
}

func unopenedIn(ctx context.Context, conn *sql.Conn, way letGo, opens func(string) bool) ([]unopenedRow, error) {
	rows, err := conn.QueryContext(ctx, way.rows)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []unopenedRow{}
	for rows.Next() {
		var one unopenedRow
		var key, kept, of sql.NullString
		if err := rows.Scan(&key, &kept, &of, &one.shown); err != nil {
			return nil, err
		}
		one.key, one.of = key.String, of.String
		sealed, is := strings.CutPrefix(kept.String, sealedMark)
		if is && !strings.HasPrefix(sealed, datafiles.Forgotten) && !opens(sealed) {
			found = append(found, one)
		}
	}
	return found, rows.Err()
}

// knewByKey are the servers that knew this one by the key it lets go of: they
// take it for another server, and share nothing with it until someone on
// either side invites the other again.
func knewByKey(ctx context.Context, conn *sql.Conn) ([]datafiles.Lost, error) {
	rows, err := conn.QueryContext(ctx, `SELECT name, address FROM remote_servers WHERE trust <> 'blocked' ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	knew := []datafiles.Lost{}
	for rows.Next() {
		var name, address string
		if err := rows.Scan(&name, &address); err != nil {
			return nil, err
		}
		knew = append(knew, datafiles.Lost{What: "channels and direct messages shared with another Leafen server", Of: name + " (" + address + ")",
			Again: "it knew this server by the key let go of: have it invite your organization to its channels again, or invite it to new ones of yours, and accept; " +
				"the copies it kept of this server's channels stay there as they were, archived"})
	}
	return knew, rows.Err()
}
