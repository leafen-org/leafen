package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// stepExternalAuths keeps, beside people's tokens of the services apps sign
// them in to, what each app proves itself to a service by, and whose token
// each of an app's workflows uses where the app says one of its own people's.
const stepExternalAuths = `
CREATE TABLE app_auth_secrets (
	app TEXT NOT NULL REFERENCES apps(id),
	provider TEXT NOT NULL,
	secret TEXT NOT NULL,
	set_at INTEGER NOT NULL,
	PRIMARY KEY (app, provider)
) STRICT, WITHOUT ROWID;
CREATE TABLE app_auth_picks (
	app TEXT NOT NULL REFERENCES apps(id),
	workflow TEXT NOT NULL,
	provider TEXT NOT NULL,
	auth TEXT NOT NULL REFERENCES app_external_auths(id) ON DELETE CASCADE,
	PRIMARY KEY (app, workflow, provider)
) STRICT, WITHOUT ROWID;
CREATE UNIQUE INDEX app_external_auths_account ON app_external_auths(app, provider, user, external_account);
`

// ExternalAuth is a person's token of a service an app signs them in to:
// Account whose it is there, Secret what the service gave (JSON).
type ExternalAuth struct {
	ID, App, Provider string
	User              int64
	Account           string
	Secret            Secret
	UpdatedAt         int64
	// Expires is when it works no more, 0 for when that isn't known.
	Expires int64
}

const externalAuthColumns = `id, app, provider, user, external_account, secret, created_at, ifnull(expires_at, 0)`

func scanExternalAuth(scan func(...any) error) (ExternalAuth, error) {
	one := ExternalAuth{}
	err := scan(&one.ID, &one.App, &one.Provider, &one.User, &one.Account, &one.Secret, &one.UpdatedAt, &one.Expires)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return one, err
}

// ExternalAuthByID is a token by its ID.
func (store *Store) ExternalAuthByID(ctx context.Context, id string) (ExternalAuth, error) {
	return scanExternalAuth(store.db.QueryRowContext(ctx, `SELECT `+externalAuthColumns+` FROM app_external_auths WHERE id = ?`, id).Scan)
}

// ExternalAuths are a person's tokens of an app's services, or of one
// (provider, "" for any), the last given first.
func (store *Store) ExternalAuths(ctx context.Context, app, provider string, user int64) ([]ExternalAuth, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+externalAuthColumns+` FROM app_external_auths
		WHERE app = ?1 AND user = ?2 AND (?3 = '' OR provider = ?3) ORDER BY created_at DESC, id`, app, user, provider)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []ExternalAuth{}
	for rows.Next() {
		one, err := scanExternalAuth(rows.Scan)
		if err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}

// KeepExternalAuth keeps a person's token of a service, in place of the one
// of the same account there: its ID stays, as workflows name it.
func (w *Writer) KeepExternalAuth(one ExternalAuth) error {
	_, err := w.exec(`INSERT INTO app_external_auths (id, app, provider, user, external_account, secret, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, nullif(?, 0))
		ON CONFLICT (app, provider, user, external_account) DO UPDATE SET secret = excluded.secret, created_at = excluded.created_at, expires_at = excluded.expires_at`,
		one.ID, one.App, one.Provider, one.User, one.Account, one.Secret, one.UpdatedAt, one.Expires)
	return err
}

// DropExternalAuths lets go of a person's tokens of an app: one (id), those
// of one service (provider), or all. It says how many there were.
func (w *Writer) DropExternalAuths(app string, user int64, id, provider string) (int64, error) {
	const which = `SELECT id FROM app_external_auths WHERE app = ?1 AND (?2 = 0 OR user = ?2) AND (?3 = '' OR id = ?3) AND (?4 = '' OR provider = ?4)`
	if _, err := w.exec(`DELETE FROM app_auth_picks WHERE auth IN (`+which+`)`, app, user, id, provider); err != nil {
		return 0, err
	}
	result, err := w.exec(`DELETE FROM app_external_auths WHERE id IN (`+which+`)`, app, user, id, provider)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// SetAuthSecret keeps what an app proves itself to a service by.
func (w *Writer) SetAuthSecret(app, provider string, secret Secret, at time.Time) error {
	_, err := w.exec(`INSERT INTO app_auth_secrets (app, provider, secret, set_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (app, provider) DO UPDATE SET secret = excluded.secret, set_at = excluded.set_at`, app, provider, secret, at.Unix())
	return err
}

// AuthSecret is what an app proves itself to a service by, "" for none kept,
// ErrSealed for one the server's key doesn't open.
func (store *Store) AuthSecret(ctx context.Context, app, provider string) (string, error) {
	var secret Secret
	err := store.db.QueryRowContext(ctx, `SELECT secret FROM app_auth_secrets WHERE app = ? AND provider = ?`, app, provider).Scan(&secret)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	return store.Unseal(secret)
}

// PickAuth has one of an app's workflows use a token for a service.
func (w *Writer) PickAuth(app, workflow, provider, auth string) error {
	_, err := w.exec(`INSERT INTO app_auth_picks (app, workflow, provider, auth) VALUES (?, ?, ?, ?)
		ON CONFLICT (app, workflow, provider) DO UPDATE SET auth = excluded.auth`, app, workflow, provider, auth)
	return err
}

// PickedAuth is the token one of an app's workflows uses for a service, ""
// for none picked.
func (store *Store) PickedAuth(ctx context.Context, app, workflow, provider string) (string, error) {
	var auth string
	err := store.db.QueryRowContext(ctx, `SELECT auth FROM app_auth_picks WHERE app = ? AND workflow = ? AND provider = ?`, app, workflow, provider).Scan(&auth)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return auth, err
}

// dropPeoplesAuths lets go of the tokens people gave an app once it is
// installed nowhere any more: it comes back without them.
func (w *Writer) dropPeoplesAuths(installation string) error {
	const app = `(SELECT i.app FROM app_installations AS i WHERE i.id = ?1
		AND NOT EXISTS (SELECT 1 FROM app_installations AS other WHERE other.app = i.app AND other.uninstalled_at IS NULL))`
	for _, gone := range []string{`DELETE FROM app_auth_picks WHERE app = ` + app, `DELETE FROM app_external_auths WHERE app = ` + app} {
		if _, err := w.exec(gone, installation); err != nil {
			return err
		}
	}
	return nil
}

// dropAppAuths lets go of everything an app kept of outside services, as it
// is taken out: people's tokens, its secrets and what its workflows used.
func (w *Writer) dropAppAuths(app string) error {
	for _, gone := range []string{`DELETE FROM app_auth_picks WHERE app = ?`, `DELETE FROM app_external_auths WHERE app = ?`, `DELETE FROM app_auth_secrets WHERE app = ?`} {
		if _, err := w.exec(gone, app); err != nil {
			return err
		}
	}
	return nil
}
