package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"strings"
)

// Two of the secrets the drive keeps it has to give again: the address of a
// published file, which its Publish window shows, and the token a client gave
// a notification channel, which each message carries back. They are kept
// sealed with the server's key, the one the documents' and the messenger's
// are: whoever reads the file alone, or a copy of it, has neither, and a
// backup of the whole server brings the key along.
//
// Opening what a published address names needs no key: it is found by the
// token's hash. So a file put back where the key isn't keeps its published
// files readable at the addresses people have; their windows alone can't show
// the address, and offer a new one in its place (v3/publish.go). Nothing here
// keeps the server from making a new key in the place of a lost one: a channel
// lasts a week at most, and its client makes another.

const (
	unsealedNote = "unsealed_tokens"
	// sealedMark begins a sealed secret as the file keeps it.
	sealedMark = "leafen-sealed:"
)

// ErrSealed is a secret the server's key doesn't open, or can't be kept for
// want of the key: what it wraps says why. The secret stays in the file.
var ErrSealed = errors.New("drive store: the server's key doesn't decrypt or encrypt a secret")

// Keys seal and open the file's secrets with the server's key.
type Keys struct {
	Seal   func(value string) (string, error)
	Unseal func(sealed string) (string, error)
}

// HashToken is a token as the file finds it by.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Seal is a secret as the file keeps it, "" for none. While what the file held
// before waits to be sealed, the key having failed as it opened, one more is
// kept as those there are: what worked goes on working, and all are sealed at
// a start that can read the key.
func (store *Store) Seal(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	if store.keys.Seal == nil {
		return "", fmt.Errorf("%w: it was opened without the key", ErrSealed)
	}
	sealed, err := store.keys.Seal(plain)
	if err != nil {
		if store.unsealed {
			return plain, nil
		}
		return "", fmt.Errorf("%w: %w", ErrSealed, err)
	}
	return sealedMark + sealed, nil
}

// Unseal is the secret itself, "" for none.
func (store *Store) Unseal(kept string) (string, error) {
	sealed, is := strings.CutPrefix(kept, sealedMark)
	if !is {
		return kept, nil
	}
	if store.keys.Unseal == nil {
		return "", fmt.Errorf("%w: it was opened without the key", ErrSealed)
	}
	plain, err := store.keys.Unseal(sealed)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrSealed, err)
	}
	return plain, nil
}

// sealLeft seals the secrets kept before they were sealed, in one write: a
// server's published files and open channels are few. One that fails, the key
// not to be read, leaves them as they are, working as they did, for the next
// start; a published file's hash is kept in either case, which finds it.
func (store *Store) sealLeft(ctx context.Context) error {
	var waits bool
	if err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM drive_notes WHERE name = ?)`, unsealedNote).Scan(&waits); err != nil || !waits {
		return err
	}
	store.unsealed = true
	// What a row held is wiped as it is written over, in the file and in its log.
	if _, err := store.db.ExecContext(ctx, `PRAGMA secure_delete = ON`); err != nil {
		return err
	}
	defer func() { _, _ = store.db.ExecContext(context.WithoutCancel(ctx), `PRAGMA secure_delete = OFF`) }()
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	published, err := pairs(ctx, tx, `SELECT file_id, token FROM published_files WHERE token_hash = ''`)
	if err != nil {
		return err
	}
	for _, one := range published {
		if _, err := tx.ExecContext(ctx, `UPDATE published_files SET token_hash = ? WHERE file_id = ?`, HashToken(one[1]), one[0]); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	err = store.sealAll(ctx)
	if errors.Is(err, ErrSealed) {
		log.Printf("leafen: the drive's published addresses and notification channels' tokens are kept as they were, unencrypted, until a start that can read the key: %v", err)
		return nil
	}
	if err != nil {
		return err
	}
	store.unsealed = false
	// The log beside the file holds its pages as they were until it is written
	// into the file, which SQLite does by itself later where it can't now.
	_, _ = store.db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
	return nil
}

func (store *Store) sealAll(ctx context.Context) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, kept := range []struct{ list, write string }{
		{`SELECT file_id, token FROM published_files`, `UPDATE published_files SET token = ? WHERE file_id = ?`},
		{`SELECT json_array(user_id, id), token FROM channels WHERE token <> ''`,
			`UPDATE channels SET token = ?1 WHERE user_id = json_extract(?2, '$[0]') AND id = json_extract(?2, '$[1]')`},
	} {
		all, err := pairs(ctx, tx, kept.list)
		if err != nil {
			return err
		}
		for _, one := range all {
			if strings.HasPrefix(one[1], sealedMark) {
				continue
			}
			if store.keys.Seal == nil {
				return fmt.Errorf("%w: it was opened without the key", ErrSealed)
			}
			sealed, err := store.keys.Seal(one[1])
			if err != nil {
				return fmt.Errorf("%w: %w", ErrSealed, err)
			}
			if _, err := tx.ExecContext(ctx, kept.write, sealedMark+sealed, one[0]); err != nil {
				return err
			}
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM drive_notes WHERE name = ?`, unsealedNote); err != nil {
		return err
	}
	return tx.Commit()
}

// pairs are a query's rows of two texts each.
func pairs(ctx context.Context, tx *sql.Tx, query string) ([][2]string, error) {
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all [][2]string
	for rows.Next() {
		var one [2]string
		if err := rows.Scan(&one[0], &one[1]); err != nil {
			return nil, err
		}
		all = append(all, one)
	}
	return all, rows.Err()
}
