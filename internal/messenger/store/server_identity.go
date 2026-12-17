package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// stepServerIdentity keeps the messenger's own name tag among other Leafen
// servers it shares channels with: an Ed25519 key pair made the first time,
// the public half told at its well-known address, every request to them
// signed with the private half.
const stepServerIdentity = `
CREATE TABLE server_identity (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	private_key TEXT NOT NULL,
	public_key TEXT NOT NULL,
	created_at INTEGER NOT NULL
) STRICT;
`

// ServerIdentity is the server's key pair, as base64; ErrNotFound before the
// first is made.
func (store *Store) ServerIdentity(ctx context.Context) (private, public string, err error) {
	err = store.db.QueryRowContext(ctx, `SELECT private_key, public_key FROM server_identity WHERE id = 1`).Scan(&private, &public)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrNotFound
	}
	return private, public, err
}

// KeepServerIdentity keeps the first key pair; one made beside it at the same
// moment is left out, the first kept staying.
func (w *Writer) KeepServerIdentity(private, public string, at time.Time) error {
	_, err := w.exec(`INSERT INTO server_identity (id, private_key, public_key, created_at) VALUES (1, ?, ?, ?) ON CONFLICT DO NOTHING`, private, public, at.Unix())
	return err
}

// RemoteServer is another Leafen server this one knows: by its address, with
// its key, and whether it is trusted.
type RemoteServer struct {
	ID, Name, Address, PublicKey, Trust string
	CreatedAt                           int64
	// Ended says an administrator here cut off every organization of its
	// that this one was connected with.
	Ended bool
}

// Connected says whether a server may ask things here and be asked: not one
// blocked, nor one cut off until someone here takes an invitation of its or
// it takes one of theirs (KnowTeam).
func (one RemoteServer) Connected() bool { return one.Trust != "blocked" && !one.Ended }

const remoteServerColumns = `id, name, address, public_key, trust, created_at,
	(SELECT count(*) > 0 AND count(*) = count(t.disconnected_at) FROM external_teams AS t WHERE t.server = remote_servers.id)`

func scanRemoteServer(row interface{ Scan(...any) error }) (RemoteServer, error) {
	one := RemoteServer{}
	err := row.Scan(&one.ID, &one.Name, &one.Address, &one.PublicKey, &one.Trust, &one.CreatedAt, &one.Ended)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return one, err
}

func (store *Store) RemoteServerAt(ctx context.Context, address string) (RemoteServer, error) {
	return scanRemoteServer(store.db.QueryRowContext(ctx, `SELECT `+remoteServerColumns+` FROM remote_servers WHERE address = ?`, address))
}

func (store *Store) RemoteServerByID(ctx context.Context, id string) (RemoteServer, error) {
	return scanRemoteServer(store.db.QueryRowContext(ctx, `SELECT `+remoteServerColumns+` FROM remote_servers WHERE id = ?`, id))
}

// KnowServer keeps a server by its key: one known by the same key at another
// address moves there (a quick tunnel's address changes as it restarts).
func (w *Writer) KnowServer(one RemoteServer) error {
	_, err := w.exec(`INSERT INTO remote_servers (id, name, address, public_key, trust, created_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, address = excluded.address`,
		one.ID, RemoteName(one.Name), one.Address, one.PublicKey, one.Trust, one.CreatedAt)
	return err
}

// stepToldAddress keeps the address this server last told the servers it
// knows, so a new one (a quick tunnel restarted) is told them once.
const stepToldAddress = `
ALTER TABLE server_identity ADD COLUMN told_address TEXT NOT NULL DEFAULT '';
`

// ToldAddress is the address this server last told the servers it knows.
func (store *Store) ToldAddress(ctx context.Context) (string, error) {
	told := ""
	err := store.db.QueryRowContext(ctx, `SELECT told_address FROM server_identity WHERE id = 1`).Scan(&told)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return told, err
}

// TellAddress keeps the address told.
func (w *Writer) TellAddress(address string) error {
	_, err := w.exec(`UPDATE server_identity SET told_address = ? WHERE id = 1`, address)
	return err
}

// TrustedServers are the servers this one shares with, blocked ones left out.
func (store *Store) TrustedServers(ctx context.Context) ([]RemoteServer, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+remoteServerColumns+` FROM remote_servers WHERE trust <> 'blocked' ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	servers := []RemoteServer{}
	for rows.Next() {
		one, err := scanRemoteServer(rows)
		if err != nil {
			return nil, err
		}
		if one.Connected() {
			servers = append(servers, one)
		}
	}
	return servers, rows.Err()
}

// MoveServer keeps a known server's new address.
func (w *Writer) MoveServer(id, address string) error {
	_, err := w.exec(`UPDATE remote_servers SET address = ? WHERE id = ?`, address, id)
	return err
}
