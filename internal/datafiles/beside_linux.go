//go:build linux && !android

package datafiles

import (
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

	"modernc.org/sqlite"
)

// A database in SQLite's write-ahead mode has two files beside it while it is
// open: its log (-wal) and the log's index (-shm), which every process that has
// the database open shares, and on which they see each other's locks. SQLite
// makes the two as the first connection reads the database, and takes them away
// as the last one closes.
//
// On some folders a container shares with the computer it runs on — a Mac's,
// with Docker Desktop — a file opened by the very call that makes it is held
// past the share, and what is locked on it there no other process sees: the
// server and a command beside it each took the database for its own. A file that
// is there already as it is opened has its locks seen by all. So each is made
// here first, empty, before SQLite opens it. Elsewhere it changes nothing:
// SQLite takes an empty log or index for one that isn't there yet, whatever
// mode the database is in.
//
// Nothing here opens the database or a file beside it: closing one lets go of
// every lock this process holds on it, another connection's too. What is there
// is never touched, and a file that can't be made, as on a disk that refuses
// it, is left to SQLite.

func init() {
	// Litestream opens the databases it sends by itself, that of a service that
	// is off before anything else does. The hook runs once a connection's
	// settings are applied, and Litestream's read nothing of the file, so neither
	// of the two is open yet; one opened with OpenDatabase has them already.
	sqlite.RegisterConnectionHook(func(_ sqlite.ExecQuerierContext, dsn string) error {
		if _, logs := databaseNamed(dsn); logs {
			makeBeside(dsn)
		}
		return nil
	})
}

// databaseNamed is the file a DSN names, "" for one with nothing beside it, and
// whether its settings say that the connection keeps the log: it puts the
// database in write-ahead mode, or says when its log is copied.
func databaseNamed(dsn string) (path string, logs bool) {
	path, query, _ := strings.Cut(dsn, "?")
	if uri, is := strings.CutPrefix(path, "file:"); is {
		// As SQLite reads a URI.
		uri, _, _ = strings.Cut(uri, "#")
		decoded, err := url.PathUnescape(uri)
		if err != nil || strings.HasPrefix(uri, "//") {
			return "", false
		}
		path = decoded
	}
	settings, err := url.ParseQuery(query)
	if err != nil || strings.HasPrefix(path, ":memory:") || settings.Has("immutable") || settings.Get("mode") == "memory" {
		return "", false
	}
	for _, pragma := range settings["_pragma"] {
		pragma = strings.ToLower(pragma)
		logs = logs || pragma == "journal_mode(wal)" || strings.HasPrefix(pragma, "wal_autocheckpoint(")
	}
	return path, logs
}

// making keeps a connection of this process from opening a file another one is
// making, which MakeFirst may have open for a moment.
var making sync.Mutex

// makeBeside makes what isn't there of the files SQLite opens for the database
// dsn names: its log and the index, and the database itself where the
// connection makes it.
func makeBeside(dsn string) {
	path, logs := databaseNamed(dsn)
	if path == "" {
		return
	}
	making.Lock()
	defer making.Unlock()
	info, err := os.Lstat(path)
	if err == nil && info.Mode()&fs.ModeSymlink != 0 {
		// SQLite keeps the two beside the file a link leads to.
		if path, err = filepath.EvalSymlinks(path); err == nil {
			info, err = os.Lstat(path)
		}
	}
	if errors.Is(err, fs.ErrNotExist) && logs {
		// With the mode SQLite makes a database with, less what the umask takes.
		MakeFirst(path, 0o644)
		info, err = os.Lstat(path)
	}
	// One its owner can't read and write leaves the two to SQLite, which opens
	// a file it makes whatever the mode it gives it.
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o600 != 0o600 {
		return
	}
	for _, beside := range []string{path + "-wal", path + "-shm"} {
		if _, err := os.Lstat(beside); errors.Is(err, fs.ErrNotExist) && MakeFirst(beside, info.Mode().Perm()) {
			ownAs(beside, info)
		}
	}
}

// MakeFirst makes the empty file at path, where there is none, that is about to
// be opened for locks other processes have to see, and says whether it did.
// Where the folder makes no file without opening it, the file is opened as it
// is made and closed at once, before anything of this process locks it.
func MakeFirst(path string, mode fs.FileMode) bool {
	err := syscall.Mknod(path, syscall.S_IFREG|uint32(mode.Perm()), 0)
	switch {
	case err == nil:
		return true
	case !errors.Is(err, fs.ErrPermission) && !errors.Is(err, errors.ErrUnsupported) && !errors.Is(err, syscall.EINVAL):
		// There already, or a folder that makes no file at all.
		return false
	}
	file, err := os.OpenFile(path, os.O_RDONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, mode.Perm())
	if err != nil {
		return false
	}
	return file.Close() == nil
}

// ownAs gives a file made beside a database the database's owner, which only
// root can, and the mode the umask took from, as SQLite gives its own: a command
// run as root beside a server that isn't leaves it files it can open.
func ownAs(path string, database fs.FileInfo) {
	if owner, ok := database.Sys().(*syscall.Stat_t); ok && os.Geteuid() == 0 {
		_ = os.Lchown(path, int(owner.Uid), int(owner.Gid))
	}
	if made, err := os.Lstat(path); err == nil && made.Mode().Perm() != database.Mode().Perm() && made.Mode().IsRegular() {
		_ = os.Chmod(path, database.Mode().Perm())
	}
}
