package datafiles

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// besideOthers has a connection wait out a moment's lock, as the server's own
// connections do.
const besideOthers = "?_pragma=busy_timeout(5000)"

// openFile opens a connection pool to a service's file in the data folder, at
// path, which the server may have open beside it.
func openFile(path string) (*sql.DB, error) {
	return OpenDatabase("file:" + path + besideOthers)
}

// openCopy opens one to a copy of such a file, which no one else has open.
func openCopy(path string) (*sql.DB, error) {
	return sql.Open("sqlite", "file:"+path+besideOthers)
}

// Texts is the first column of a query's rows, as text.
func Texts(ctx context.Context, db *sql.DB, query string, args ...any) ([]string, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	texts := []string{}
	for rows.Next() {
		text := ""
		if err := rows.Scan(&text); err != nil {
			return nil, err
		}
		texts = append(texts, text)
	}
	return texts, rows.Err()
}

// Copy writes the file at path, as it is at one moment, to target: SQLite's
// VACUUM INTO, which leaves the file's writers working meanwhile and takes
// none of what they haven't committed. Target is a new or empty file.
func Copy(ctx context.Context, path, target string) error {
	if _, err := os.Stat(path); err != nil {
		return err
	}
	db, err := openFile(path)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `VACUUM INTO ?`, target)
	return errors.Join(err, db.Close())
}

// Pack writes a copy of a file at one moment, gzipped, to output, and says
// the copy's SHA-256 and size. copy makes the copy at the path it is given,
// in work, which goes once packed; read, when given, wraps the copy as it is
// read, with its size, for a run's progress.
func Pack(ctx context.Context, copy func(ctx context.Context, target string) error, work string, output io.Writer,
	read func(io.Reader, int64) io.Reader) (string, int64, error) {
	if err := os.MkdirAll(work, 0o700); err != nil {
		return "", 0, err
	}
	made, err := os.CreateTemp(work, "leafen-data-file-*.db")
	if err != nil {
		return "", 0, err
	}
	target := made.Name()
	defer os.Remove(target)
	if err := made.Close(); err != nil {
		return "", 0, err
	}
	if err := copy(ctx, target); err != nil {
		return "", 0, err
	}
	source, err := os.Open(target)
	if err != nil {
		return "", 0, err
	}
	defer source.Close()
	var reader io.Reader = source
	if read != nil {
		if info, err := source.Stat(); err == nil {
			reader = read(source, info.Size())
		}
	}
	hash := sha256.New()
	packed := gzip.NewWriter(output)
	size, err := io.Copy(io.MultiWriter(packed, hash), reader)
	if err := errors.Join(err, packed.Close()); err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(hash.Sum(nil)), size, nil
}

// CopyService copies a service's file in the data folder, as it is at one
// moment, to target; false when the service has made no file yet.
func CopyService(ctx context.Context, dataDir string, file File, target string) (bool, error) {
	path := filepath.Join(dataDir, file.Name)
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	return true, Copy(ctx, path, target)
}

// VersionOf is the upgrade step a service's file at path holds, 0 when there
// is no file there.
func VersionOf(ctx context.Context, file File, path string) (int, error) {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return 0, nil
	} else if err != nil {
		return 0, err
	}
	db, err := openFile(path)
	if err != nil {
		return 0, err
	}
	version, err := file.Version(ctx, db)
	return version, errors.Join(err, db.Close())
}

// VersionOfCopy is the upgrade step a copy of a service's file at path holds.
func VersionOfCopy(ctx context.Context, file File, path string) (int, error) {
	db, err := openCopy(path)
	if err != nil {
		return 0, err
	}
	version, err := file.Version(ctx, db)
	return version, errors.Join(err, db.Close())
}

// HoldsSealed says whether a service's file in the data folder holds a secret
// that needs the server's key (File.Sealed), read from it whichever process
// has it open; false for a service that has made no file yet or keeps none.
func HoldsSealed(ctx context.Context, dataDir string, file File) (bool, error) {
	path := filepath.Join(dataDir, file.Name)
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) || file.Sealed == nil {
		return false, nil
	} else if err != nil {
		return false, err
	}
	db, err := openFile(path)
	if err != nil {
		return false, err
	}
	holds, err := file.Sealed(ctx, db)
	return holds, errors.Join(err, db.Close())
}

// StoredKeys are some of the files a service's records say it keeps
// (File.Stored), read from its file in the data folder, whichever process
// has it open; none for a service that has made no file yet.
func StoredKeys(ctx context.Context, dataDir string, file File, most int) ([]string, error) {
	if file.Stored == nil {
		return nil, nil
	}
	var keys []string
	err := OpenAt(dataDir, file, func(db *sql.DB) (err error) {
		keys, err = file.Stored(ctx, db, most)
		return err
	})
	return keys, err
}

// QueryStored reads keys with a query whose one argument is how many: a
// service's Stored.
func QueryStored(query string) func(context.Context, *sql.DB, int) ([]string, error) {
	return func(ctx context.Context, db *sql.DB, most int) ([]string, error) { return Texts(ctx, db, query, most) }
}

// KeptFile is a file a service's records say it keeps in its area: its key,
// its size, and its content's SHA-256 where the records know it.
type KeptFile struct {
	Key, SHA256 string
	Bytes       int64
}

// QueryKept reads a service's Kept with a query of a key, a size and a
// SHA-256 a row.
func QueryKept(query string) func(context.Context, *sql.DB, func(KeptFile) error) error {
	return func(ctx context.Context, db *sql.DB, each func(KeptFile) error) error {
		rows, err := db.QueryContext(ctx, query)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			kept := KeptFile{}
			if err := rows.Scan(&kept.Key, &kept.Bytes, &kept.SHA256); err != nil {
				return err
			}
			if err := each(kept); err != nil {
				return err
			}
		}
		return rows.Err()
	}
}

// QueryCalled reads a service's Called with a query whose arguments are all
// the key.
func QueryCalled(query string) func(context.Context, *sql.DB, string) (string, error) {
	return func(ctx context.Context, db *sql.DB, key string) (string, error) {
		arguments, name := make([]any, strings.Count(query, "?")), ""
		for at := range arguments {
			arguments[at] = key
		}
		if err := db.QueryRowContext(ctx, query, arguments...).Scan(&name); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
		return name, nil
	}
}

// OpenAt has read use a service's file as it lies in a data folder, which
// may be one being put together; one that isn't there isn't read.
func OpenAt(dataDir string, file File, read func(*sql.DB) error) error {
	path := filepath.Join(dataDir, file.Name)
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	db, err := openFile(path)
	if err != nil {
		return err
	}
	return errors.Join(read(db), db.Close())
}

// Check says whether a copy of a service's file at path is whole — it opens
// and passes SQLite's quick check — and one this program can open, no newer
// than its newest step; it gives the step the copy holds.
func Check(ctx context.Context, file File, path string) (int, error) {
	db, err := openCopy(path)
	if err != nil {
		return 0, err
	}
	defer db.Close()
	var result string
	if err := db.QueryRowContext(ctx, `PRAGMA quick_check`).Scan(&result); err != nil {
		return 0, fmt.Errorf("the copy of %s doesn't open: %w", file.Name, err)
	}
	if result != "ok" {
		return 0, fmt.Errorf("the copy of %s is damaged: %s", file.Name, result)
	}
	version, err := file.Version(ctx, db)
	if err != nil {
		return 0, fmt.Errorf("the copy of %s doesn't say its upgrade step: %w", file.Name, err)
	}
	if version > file.Newest {
		return version, fmt.Errorf("the copy of %s is at step %d, made by a newer Leafen than this one (step %d): update Leafen first",
			file.Name, version, file.Newest)
	}
	return version, nil
}

// QueryMade is a File's Made: query answers what tells the making of the file
// from another and whether anyone's is in it, nothing for a file that says
// neither yet.
func QueryMade(query string) func(context.Context, *sql.DB) (string, bool, error) {
	return func(ctx context.Context, db *sql.DB) (made string, used bool, err error) {
		if err = db.QueryRowContext(ctx, query).Scan(&made, &used); errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
		return made, used, err
	}
}
