package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"path/filepath"
	"time"

	"leafen.org/leafen/internal/datafiles"
)

// keepWhatStays has the data a start is about to bring in hold what a restore
// doesn't take back of the data held now (datafiles.Stay), as the switch of one
// service's restore does (switchServiceIn). It is done with all of the data
// still in its place, on the disk before any of it moves. An undone restore's
// data is one that comes in too. Another server's, moved here, is that
// server's as it stands: nothing of this one's stays with it.
func keepWhatStays(dataDir, source string, pending pendingRestore) error {
	if moved := readServerMovedIn(dataDir); moved != nil && moved.At == pending.RequestedAt {
		return nil
	}
	staying := datafiles.Staying{Later: pending.TakesOver, Noted: notedInPlace(dataDir)}
	for _, file := range datafiles.Services() {
		err := datafiles.Stay(context.Background(), dataDir, file, filepath.Join(source, file.Name), staying)
		if err != nil && !pending.TakesOver {
			return err
		} else if err != nil {
			// The data being taken over is the later one, but for what never reached the replica.
			log.Printf("leafen: taking the replica over: %v", err)
		}
	}
	return nil
}

// notedInPlace reads the server's audit log of the data in place, before a
// restore takes it away or while the documents' file isn't this process's own
// to have open (datafiles.Staying.Noted). An app goes by its id: a name is its
// maker's to change. A page plugin is no app of a service's.
func notedInPlace(dataDir string) func(ctx context.Context, kind string) ([]datafiles.Noted, error) {
	return func(ctx context.Context, kind string) (lines []datafiles.Noted, _ error) {
		err := datafiles.OpenAt(dataDir, datafiles.File{Name: datafiles.DocumentsFile}, func(db *sql.DB) error {
			// Data from before a line said which app it is about has none.
			said := 0
			if err := db.QueryRowContext(ctx, `SELECT count(*) FROM pragma_table_info('`+serverAuditEventsTable+`') WHERE name = 'details'`).Scan(&said); err != nil || said == 0 {
				return err
			}
			rows, err := db.QueryContext(ctx, `SELECT from_value, to_value, details, created_at FROM `+serverAuditEventsTable+` WHERE field = ? ORDER BY created_at, revision`, kind)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				line, raw, at, details := datafiles.Noted{}, "", int64(0), serverAuditDetails{}
				if err := rows.Scan(&line.From, &line.To, &raw, &at); err != nil {
					return err
				}
				if json.Unmarshal([]byte(raw), &details) != nil || details.App == nil || details.App.Plugin {
					continue
				}
				line.App, line.Names, line.At = details.App.ID, details.App.Names, time.UnixMilli(at)
				lines = append(lines, line)
			}
			return errors.Join(rows.Err(), rows.Close())
		})
		if datafiles.DamageError(err) {
			log.Printf("leafen: the audit log couldn't be read, as data.db is damaged: %v", err)
			return nil, nil
		}
		return lines, err
	}
}
