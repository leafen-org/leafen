package app

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"time"

	"leafen.org/leafen/internal/datafiles"
)

// What a standby holds of its own that its primary never got. A primary lost
// before all of its replica had gone, and taken over without its drive or its
// messenger, has them still as it runs again and follows the server that took
// over — which began new ones, empty, in their place. Taking over from that one
// put them aside for the empty ones, by itself where that one was lost
// (2026-12-23). So where both are the same server's, and a service's database
// here is another making than the one that comes (datafiles.File's Made) with
// something in it, that is said as what the replica lacks is
// (replica_standby_lacks.go): the standby takes over only once told to.

// ownNotCome are the services' databases this server holds something in that
// what comes isn't a later state of.
func (session *standbySession) ownNotCome(ctx context.Context) ([]replicaReach, error) {
	if same, err := session.sameServer(ctx); err != nil || !same {
		return nil, err
	}
	own, err := databasesMade(ctx, session.runner.app.DataDir())
	if err != nil {
		return nil, err
	}
	coming, err := databasesMade(ctx, session.folder)
	if err != nil {
		return nil, err
	}
	reaches := []replicaReach{}
	for name, here := range own {
		if there := coming[name]; here.used && here.made != "" && there.made != "" && there.made != here.made {
			reaches = append(reaches, replicaReach{name: name, at: there.at(), own: true})
		}
	}
	return reaches, nil
}

// sameServer is whether what comes is a later state of what this server holds,
// as the account made here first is among its accounts: a new server made a
// standby has none of them.
func (session *standbySession) sameServer(ctx context.Context) (bool, error) {
	first := ""
	if err := session.runner.app.DB().NewQuery(`SELECT [[id]] FROM {{users}} ORDER BY [[created]], [[id]] LIMIT 1`).WithContext(ctx).
		Row(&first); errors.Is(err, sql.ErrNoRows) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	same := false
	err := datafiles.OpenAt(session.folder, datafiles.File{Name: datafiles.DocumentsFile}, func(db *sql.DB) error {
		return db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = ?)`, first).Scan(&same)
	})
	return same, err
}

type databaseMade struct {
	made string
	used bool
}

// at is when the file was made, zero for one that doesn't say.
func (made databaseMade) at() time.Time {
	at, err := time.Parse(time.RFC3339, made.made)
	if err != nil { // dropped read: told without its time
		return time.Time{}
	}
	return at
}

// databasesMade is which making of it each service's database in a folder is.
func databasesMade(ctx context.Context, folder string) (map[string]databaseMade, error) {
	found := map[string]databaseMade{}
	for _, file := range datafiles.Services() {
		if file.Made == nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(folder, file.Name)); errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err := datafiles.OpenAt(folder, file, func(db *sql.DB) error {
			made, used, err := file.Made(ctx, db)
			found[file.Name] = databaseMade{made, used}
			return err
		}); err != nil {
			return nil, err
		}
	}
	return found, nil
}
