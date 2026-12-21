package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/messenger/guard"
)

// Sealing what the file held before its secrets were sealed. The server
// answers nobody until its files are open, so only what is quick is done as
// this one opens, however large it is: each secret is sealed, and the tables
// they are in — small ones — are written anew, what was there wiped as it is
// let go. What secrets were may still be in the unused parts of the file, from
// before: a small file is written anew whole then and there, and a large one's
// free pages are wiped a little at a time beside people's work
// (WipeLeftovers).

const (
	// leftoversNote says that the secrets are sealed, and that what they were
	// may be left in the unused parts of the file.
	leftoversNote = "secret_leftovers"
	// sealedAtOnce is how many secrets one write seals.
	sealedAtOnce = 500
	// wholeMost is the largest file written anew whole as it opens, and
	// wholeRoom how many times its size that takes of the disk for a while:
	// the copy, and the log the copy comes back through.
	wholeMost = 64 << 20
	wholeRoom = 3
	// wipedAtOnce is how many free pages one write wipes, and wipeRest how
	// long it lets others write before the next.
	wipedAtOnce = 256
	wipeRest    = 20 * time.Millisecond
)

// sealing opens the file for sealing: what is let go of is wiped, and a table
// written anew holds on to what points to its rows.
func sealing(path string) (*sql.DB, error) {
	db, err := datafiles.OpenDatabase("file:" + path + "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(0)&_pragma=secure_delete(1)" +
		"&_pragma=synchronous(NORMAL)&_txlock=immediate")
	if err == nil {
		db.SetMaxOpenConns(1)
	}
	return db, err
}

// noted says whether the file has a note.
func (store *Store) noted(ctx context.Context, note string) (bool, error) {
	var is bool
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM messenger_meta WHERE key = ?)`, note).Scan(&is)
	return is, err
}

// sealLeft seals the secrets kept before they were, a few in each write, so
// a server stopped halfway goes on where it was. One that fails — the key
// can't be read — leaves the rest as they are, working as they did, for the
// next start.
func (store *Store) sealLeft(ctx context.Context, path string) error {
	if noted, err := store.noted(ctx, unsealedNote); err != nil || !noted {
		return err
	}
	store.secrets.unsealed = true
	db, err := sealing(path)
	if err != nil {
		return err
	}
	defer db.Close()
	for _, column := range sealedColumns {
		for {
			sealed, err := store.sealSome(ctx, db, column)
			if err != nil {
				return err
			}
			if sealed < sealedAtOnce {
				break
			}
		}
	}
	holds, err := holdsAny(ctx, db)
	if err != nil {
		return err
	}
	if holds {
		done := map[string]bool{}
		for _, column := range sealedColumns {
			if done[column.table] || column.waitsToGo() {
				continue
			}
			done[column.table] = true
			if err := writeAnew(ctx, db, column.table); err != nil {
				return fmt.Errorf("%s: %w", column.table, err)
			}
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO messenger_meta (key, value) VALUES (?, '1') ON CONFLICT DO NOTHING`, leftoversNote); err != nil {
			return err
		}
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM messenger_meta WHERE key = ?`, unsealedNote); err != nil {
		return err
	}
	store.secrets.unsealed = false
	// The log beside the file holds the pages as they were until it is
	// written into the file, which SQLite does by itself later where it
	// can't now.
	_, _ = db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
	return nil
}

// holdsAny says whether the file holds a sealed secret: one just made holds
// none, and has nothing left of any.
func holdsAny(ctx context.Context, db *sql.DB) (bool, error) {
	asked := []string{}
	for _, column := range sealedColumns {
		asked = append(asked, `EXISTS (SELECT 1 FROM `+column.table+` WHERE substr(`+column.column+`, 1, ?1) = ?2)`)
	}
	var holds bool
	err := db.QueryRowContext(ctx, `SELECT `+strings.Join(asked, " OR "), len(sealedMark), sealedMark).Scan(&holds)
	return holds, err
}

// sealSome seals some of a column's secrets in one write, and says how many.
func (store *Store) sealSome(ctx context.Context, db *sql.DB, column sealedColumn) (int, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	where := ""
	if column.where != "" {
		where = " AND " + column.where
	}
	names := strings.Split(column.key, ", ")
	rows, err := tx.QueryContext(ctx, `SELECT `+column.key+`, `+column.column+` FROM `+column.table+`
		WHERE `+column.column+` != '' AND substr(`+column.column+`, 1, ?) != ?`+where+` LIMIT ?`, len(sealedMark), sealedMark, sealedAtOnce)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	found := [][]any{}
	for rows.Next() {
		row := make([]any, len(names)+1)
		into := make([]any, len(row))
		for at := range row {
			into[at] = &row[at]
		}
		if err := rows.Scan(into...); err != nil {
			return 0, err
		}
		found = append(found, row)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return 0, err
	}
	for _, row := range found {
		plain, is := row[len(names)].(string)
		if !is {
			return 0, fmt.Errorf("%s.%s holds a %T", column.table, column.column, row[len(names)])
		}
		if store.secrets.keys.Seal == nil {
			return 0, fmt.Errorf("%w: it was opened without the key", ErrSealed)
		}
		sealed, err := store.secrets.keys.Seal(plain)
		if err != nil {
			return 0, fmt.Errorf("%w: %w", ErrSealed, err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE `+column.table+` SET `+column.column+` = ? WHERE `+strings.Join(names, " = ? AND ")+` = ?`,
			append([]any{sealedMark + sealed}, row[:len(names)]...)...); err != nil {
			return 0, err
		}
	}
	return len(found), tx.Commit()
}

// writeAnew writes a table anew in one write, every row as it is and in its
// order: the pages it was in are let go of whole, and so wiped whole, with the
// pieces of secrets SQLite leaves in a page as it moves rows about. What the
// table tells others of as a row goes or comes is told nothing: none does.
func writeAnew(ctx context.Context, db *sql.DB, table string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	columns, err := texts(ctx, tx, `SELECT '"' || name || '"' FROM pragma_table_info(?) ORDER BY cid`, table)
	if err != nil {
		return err
	}
	hears, err := texts(ctx, tx, `SELECT sql FROM sqlite_master WHERE type = 'trigger' AND tbl_name = ? ORDER BY name`, table)
	if err != nil {
		return err
	}
	names, err := texts(ctx, tx, `SELECT name FROM sqlite_master WHERE type = 'trigger' AND tbl_name = ? ORDER BY name`, table)
	if err != nil {
		return err
	}
	all := strings.Join(columns, ", ")
	statements := []string{}
	for _, name := range names {
		statements = append(statements, `DROP TRIGGER "`+name+`"`)
	}
	statements = append(statements, `CREATE TEMP TABLE rows_sealed AS SELECT `+all+` FROM main.`+table, `DELETE FROM main.`+table,
		`INSERT INTO main.`+table+` (`+all+`) SELECT `+all+` FROM temp.rows_sealed ORDER BY rowid`)
	for _, statement := range statements {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	var were, are int64
	if err := tx.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM temp.rows_sealed), (SELECT count(*) FROM main.`+table+`)`).Scan(&were, &are); err != nil {
		return err
	}
	if were != are {
		return fmt.Errorf("%d rows written again of %d", are, were)
	}
	for _, statement := range append([]string{`DROP TABLE temp.rows_sealed`}, hears...) {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// texts are the answers of a query of one text each.
func texts(ctx context.Context, tx *sql.Tx, query string, args ...any) ([]string, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []string{}
	for rows.Next() {
		var one string
		if err := rows.Scan(&one); err != nil {
			return nil, err
		}
		found = append(found, one)
	}
	return found, rows.Err()
}

// writeWhole writes a small file anew whole where the disk has the room to
// spare, which leaves nothing in it of what its secrets were. Where it
// doesn't, or that fails, its free pages are wiped later (WipeLeftovers): it
// is not tried again at each start.
func (store *Store) writeWhole(ctx context.Context) error {
	if noted, err := store.noted(ctx, leftoversNote); err != nil || !noted {
		return err
	}
	var size int64
	if err := store.db.QueryRowContext(ctx, `SELECT page_count * page_size FROM pragma_page_count, pragma_page_size`).Scan(&size); err != nil {
		return err
	}
	if size > wholeMost || store.secrets.keys.Room == nil || !store.secrets.keys.Room(size*wholeRoom) {
		return nil
	}
	if _, err := store.db.ExecContext(ctx, `VACUUM`); err != nil {
		guard.Failed("the file rewritten whole after its secrets were encrypted", err)
		return nil
	}
	_, _ = store.db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
	return store.unnote(ctx, leftoversNote)
}

func (store *Store) unnote(ctx context.Context, note string) error {
	_, err := store.exec(ctx, `DELETE FROM messenger_meta WHERE key = ?`, note)
	return err
}

// WipeLeftovers wipes the file's free pages, where a large file may hold what
// its secrets were: as many as were free as it began, a little in each write,
// the file growing no larger by it and others writing in between. One stopped
// halfway begins again.
func (store *Store) WipeLeftovers(ctx context.Context) error {
	if noted, err := store.noted(ctx, leftoversNote); err != nil || !noted {
		return err
	}
	// Blank rows take the free pages, each written over, and let go of them
	// once none is left that isn't blank.
	if _, err := store.exec(ctx, `CREATE TABLE IF NOT EXISTS blank_pages (id INTEGER PRIMARY KEY, blank BLOB NOT NULL) STRICT`); err != nil {
		return err
	}
	letGo := func() error {
		for {
			result, err := store.exec(ctx, `DELETE FROM blank_pages WHERE id = (SELECT max(id) FROM blank_pages)`)
			if err != nil {
				return err
			}
			if gone, err := result.RowsAffected(); err != nil || gone == 0 {
				return err
			}
			if err := rest(ctx); err != nil {
				return err
			}
		}
	}
	if err := letGo(); err != nil {
		return err
	}
	// Others let go of pages meanwhile, of what is sealed: it ends all the same.
	for turn, most := int64(0), int64(1); turn < most; turn++ {
		var free, size int64
		if err := store.db.QueryRowContext(ctx, `SELECT freelist_count, page_size FROM pragma_freelist_count, pragma_page_size`).Scan(&free, &size); err != nil {
			return err
		}
		if turn == 0 {
			most = 2*free/wipedAtOnce + 8
		}
		if free == 0 {
			break
		}
		// A page of a long row holds its size but four bytes.
		if _, err := store.exec(ctx, `INSERT INTO blank_pages (blank) VALUES (zeroblob(?))`, min(free, wipedAtOnce)*(size-4)); err != nil {
			return err
		}
		if err := rest(ctx); err != nil {
			return err
		}
	}
	if err := letGo(); err != nil {
		return err
	}
	if _, err := store.exec(ctx, `DROP TABLE blank_pages`); err != nil {
		return err
	}
	return store.unnote(ctx, leftoversNote)
}

// rest lets others write for a moment.
func rest(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(wipeRest):
		return nil
	}
}
