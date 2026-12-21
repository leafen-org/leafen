package store

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"

	"leafen.org/leafen/internal/messenger/guard"
)

// The messenger's secrets — what its apps sign and prove themselves with,
// the tokens people gave apps of other services, a Slack bridge's tokens, the
// addresses and invitations whose secret lets whoever has it in, and the
// server's own keys — are kept sealed with the server's settings key, as the
// documents' and the apps' own secrets are. The key lives in the data folder
// beside the file, never in it: whoever reads the file alone, or a copy of
// it, opens nothing with it, and a backup of the whole server brings both.
//
// What is only compared is kept as a hash instead, and needs no key: tokens,
// incoming webhooks, share links, a client secret as an app proves itself.

// stepSealed notes that the file may hold secrets kept before they were
// sealed: sealing them (sealing.go) takes the note away. It is a step of its
// own so that a program from before it, which would take a sealed secret for
// the secret itself, doesn't open the file.
const stepSealed = `INSERT INTO messenger_meta (key, value) VALUES ('` + unsealedNote + `', '1') ON CONFLICT DO NOTHING;`

const (
	// sealedVersion is stepSealed's number.
	sealedVersion = 108
	unsealedNote  = "unsealed_secrets"
	linkKeyName   = "file_link_key"
	// sealedMark begins a sealed secret as the file keeps it, and nothing
	// that was kept before there was a step for it.
	sealedMark = "leafen-sealed:"
)

// ErrSealed is a secret the server's key doesn't open, or can't be kept for
// want of the key: what it wraps says why. The secret stays in the file.
var ErrSealed = errors.New("messenger store: the server's key doesn't decrypt or encrypt a secret")

// Keys seal and open the file's secrets with the server's key. Room says
// whether the data folder's disk can spare so many bytes for a while; nil, or
// where that isn't known, it can't.
type Keys struct {
	Seal   func(value string) (string, error)
	Unseal func(sealed string) (string, error)
	Room   func(bytes int64) bool
}

// Secret is a secret as the file keeps it. What only carries it — an app
// saved with a new name — never opens it, so one the key doesn't open is
// kept all the same. The zero Secret is none.
type Secret struct{ kept string }

// Kept says whether there is a secret.
func (secret Secret) Kept() bool { return secret.kept != "" }

// String keeps a secret out of what is printed.
func (secret Secret) String() string { return "(secret)" }

// Scan reads a secret from its column.
func (secret *Secret) Scan(value any) error {
	switch kept := value.(type) {
	case string:
		secret.kept = kept
	case nil:
		secret.kept = ""
	default:
		return fmt.Errorf("messenger store: a secret kept as %T", value)
	}
	return nil
}

// Value is a secret as its column keeps it.
func (secret Secret) Value() (driver.Value, error) { return secret.kept, nil }

// secrets are what a file's secrets are opened and sealed with, shared by
// everything that reads the file.
type secrets struct {
	keys Keys
	// unsealed says that the file still holds secrets from before they were
	// sealed, the key having failed as it was opened.
	unsealed bool
	mu       sync.Mutex
	linkKey  []byte
}

// Seal is a secret ready to be kept. While the file waits to be sealed
// (secrets.unsealed) and the key still fails, it is kept as those there are:
// what worked before goes on working, and all are sealed together later.
func (store *Store) Seal(plain string) (Secret, error) {
	if plain == "" {
		return Secret{}, nil
	}
	if store.secrets.keys.Seal == nil {
		return Secret{}, fmt.Errorf("%w: it was opened without the key", ErrSealed)
	}
	sealed, err := store.secrets.keys.Seal(plain)
	if err != nil {
		if store.secrets.unsealed {
			return Secret{plain}, nil
		}
		return Secret{}, fmt.Errorf("%w: %w", ErrSealed, err)
	}
	return Secret{sealedMark + sealed}, nil
}

// Unseal is the secret itself, "" for none.
func (store *Store) Unseal(secret Secret) (string, error) {
	sealed, is := strings.CutPrefix(secret.kept, sealedMark)
	if !is {
		return secret.kept, nil
	}
	if store.secrets.keys.Unseal == nil {
		return "", fmt.Errorf("%w: it was opened without the key", ErrSealed)
	}
	plain, err := store.secrets.keys.Unseal(sealed)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrSealed, err)
	}
	return plain, nil
}

// Matches says whether what someone gave is a secret, and not for none.
func (store *Store) Matches(secret Secret, given string) (bool, error) {
	plain, err := store.Unseal(secret)
	return err == nil && plain != "" && subtle.ConstantTimeCompare([]byte(plain), []byte(given)) == 1, err
}

// ProvedBy says whether what an app gave is its client secret, by the hash
// kept of it.
func (app App) ProvedBy(given string) bool {
	return given != "" && subtle.ConstantTimeCompare([]byte(HashToken(given)), []byte(app.ClientHash)) == 1
}

// SealApp gives an app new secrets, those that aren't "".
func (store *Store) SealApp(app *App, client, signing string) error {
	if client != "" {
		sealed, err := store.Seal(client)
		if err != nil {
			return err
		}
		app.ClientSecret, app.ClientHash = sealed, HashToken(client)
	}
	if signing != "" {
		sealed, err := store.Seal(signing)
		if err != nil {
			return err
		}
		app.SigningSecret = sealed
	}
	return nil
}

// sealedColumn is a column of secrets: key names its rows, where which of
// them hold one ("" for all), and needed which can't be had again once the
// key is lost ("" for none) — while there is one the server makes no new key
// in the place of a lost one (HoldsSealed).
type sealedColumn struct{ table, column, key, where, needed string }

// waitsToGo says of a column that its rows are what waits to go out: gone in
// a day, and as many as there is said.
func (column sealedColumn) waitsToGo() bool {
	return column.table == "event_deliveries" || column.table == "outbound"
}

var sealedColumns = []sealedColumn{
	{"apps", "client_secret", "id", "", "deleted_at IS NULL"},
	{"apps", "signing_secret", "id", "", "deleted_at IS NULL"},
	{"app_auth_secrets", "secret", "app, provider", "", "1"},
	{"app_external_auths", "secret", "id", "", "1"},
	{"slack_links", "bot_token", "id", "", "1"},
	{"slack_links", "app_token", "id", "", "1"},
	{"workflows", "secret", "id", "", "deleted_at IS NULL AND published IS NOT NULL"},
	{"connect_invites", "secret", "id", "", "status = 'pending'"},
	{"dm_invites", "secret", "id", "", "status = 'pending'"},
	{"incoming_invites", "secret", "id", "", "status = 'pending'"},
	// Other servers know this one by its key; before any does, it is made anew.
	{"server_identity", "private_key", "id", "", "EXISTS (SELECT 1 FROM remote_servers)"},
	{"oidc_keys", "private_pem", "kid", "", ""},
	// Files' addresses are signed for hours, a public file's for good.
	{"messenger_meta", "value", "key", "key = '" + linkKeyName + "'", "key = '" + linkKeyName + "' AND EXISTS (SELECT 1 FROM files WHERE public_at IS NOT NULL)"},
	// What waits to go out with a secret in it is sealed whole.
	{"event_deliveries", "payload", "id", `payload LIKE '%"bot_access_token":%'`, ""},
	{"outbound", "job", "seq", `job LIKE '%"op":"invite.direct"%'`, ""},
}

// HoldsSealed says whether the file behind db holds a secret only the
// server's key opens and nobody can have again without it, as the server asks
// before it makes a key in the place of one it doesn't find.
func HoldsSealed(ctx context.Context, db *sql.DB) (bool, error) {
	version, err := FileVersion(ctx, db)
	if err != nil || version < sealedVersion {
		return false, err
	}
	asked := []string{}
	for _, column := range sealedColumns {
		if column.needed != "" {
			asked = append(asked, `EXISTS (SELECT 1 FROM `+column.table+` WHERE substr(`+column.column+`, 1, ?1) = ?2 AND `+column.column+` <> ?3 AND `+column.needed+`)`)
		}
	}
	// One let go of with a key lost for good (forget.go) needs none.
	var holds bool
	err = db.QueryRowContext(ctx, `SELECT `+strings.Join(asked, " OR "), len(sealedMark), sealedMark, forgotten).Scan(&holds)
	return holds, err
}

// LinkKey is the key the messenger signs its files' addresses with, made
// the first time it is asked for and kept in the file. One the server's key
// no longer opens is kept aside and another made, so files still open; only
// addresses signed with it before stop working. Where none can be kept, the
// one made lasts until the file closes.
func (store *Store) LinkKey(ctx context.Context) ([]byte, error) {
	store.secrets.mu.Lock()
	defer store.secrets.mu.Unlock()
	if store.secrets.linkKey != nil {
		return store.secrets.linkKey, nil
	}
	var kept Secret
	err := store.db.QueryRowContext(ctx, `SELECT value FROM messenger_meta WHERE key = ?`, linkKeyName).Scan(&kept)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if kept.Kept() {
		plain, err := store.Unseal(kept)
		if err == nil {
			store.secrets.linkKey, err = hex.DecodeString(plain)
			return store.secrets.linkKey, err
		}
		guard.Failed("files' address key", err)
	}
	fresh := make([]byte, 32)
	if _, err := rand.Read(fresh); err != nil {
		return nil, err
	}
	sealed, err := store.Seal(hex.EncodeToString(fresh))
	if err != nil {
		guard.Failed("files' address key", err)
		store.secrets.linkKey = fresh
		return fresh, nil
	}
	if err := store.Write(ctx, func(w *Writer) error {
		if _, err := w.exec(`UPDATE messenger_meta SET key = key || '.' || unixepoch('subsec') WHERE key = ?`, linkKeyName); err != nil {
			return err
		}
		_, err := w.exec(`INSERT INTO messenger_meta (key, value) VALUES (?, ?)`, linkKeyName, sealed)
		return err
	}); err != nil {
		return nil, err
	}
	store.secrets.linkKey = fresh
	return fresh, nil
}
