package datafiles

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// A service's file is copied aside just before its upgrade, so there is the
// file as it was to go back to. The copy is a clone where the disk makes one
// (Clone: APFS, Btrfs, XFS), and elsewhere (ext4) the file's own bytes, read
// while no one writes it. Only a file that isn't quite at rest is written
// anew (Copy), which took a NAS over half a minute for each gigabyte, several
// times what its bytes take.
//
// On a disk that can't clone, the recovery point of the documents' upgrade
// holds the service's file as well (internal/app's
// schema_migration_recovery_folder.go), and the two stay files of their own:
// each is a way back by itself, and a server started on the point as it lies
// would write in the other through a name they shared.
//
// Either way the copy takes its name only once it is whole and on the disk,
// and the upgrade begins after that: a start cut off at any moment leaves the
// file as it was, or the copy, or both.

// keptCopies is how many copies of a service's file from just before an
// upgrade stay, the newest.
const keptCopies = 3

// partialCopy ends the name of a copy still being made, which begins with a
// dot.
const partialCopy = ".partial"

// Clone makes target, which isn't there yet, a file of its own that shares
// source's blocks until either changes: made in a moment whatever its size.
// A disk that can't is an error, and leaves nothing behind. The server gives
// it (Upgrade), as each system has its own way.
type Clone func(source, target string, info fs.FileInfo) error

// KeepBefore copies a service's file in the data folder, as it is, beside the
// copies from before the server's own upgrades, just before the service
// takes it from one step to another itself (File.Itself).
func KeepBefore(ctx context.Context, dataDir, service string, from, to int) error {
	file, found := Lookup(service)
	maintenance.Lock()
	keep := maintenance.keep
	maintenance.Unlock()
	if !found || keep == "" {
		return errors.New("the server's copies have no place yet")
	}
	_, err := keepBeforeUpgrade(filepath.Join(keep, service), filepath.Join(dataDir, file.Name), from, to, func(source, target string) (bool, error) {
		// The service has the file open, and opening and closing it beside
		// that, as a clone does, lets go of the locks SQLite holds on it.
		return false, Copy(ctx, source, target)
	})
	return err
}

// copying is how a service's file at a step is copied aside: source to
// target, saying whether the copy is a clone.
type copying func(ctx context.Context, file File, step int) func(source, target string) (bool, error)

// atRest copies a file no one in this process has open (copyAtRest).
func atRest(clone Clone) copying {
	return func(ctx context.Context, file File, step int) func(source, target string) (bool, error) {
		return copyAtRest(ctx, file, step, clone)
	}
}

// besideReaders copies a file this process may have open, as the replica
// holds one it sends: through SQLite alone, as a clone or its bytes are read
// by opening and closing it, which lets go of the locks SQLite holds on it.
func besideReaders(ctx context.Context, _ File, _ int) func(source, target string) (bool, error) {
	return func(source, target string) (bool, error) { return false, Copy(ctx, source, target) }
}

// keepTelling keeps a service's file in its folder of keep, copied by copies,
// and tells as it begins and once it is kept.
func keepTelling(ctx context.Context, path, keep string, file File, step Progress, copies copying, tell func(Progress)) error {
	began := time.Now()
	step.Stage = StageKeeping
	tell(step)
	if info, err := os.Stat(path); err == nil {
		step.Bytes = info.Size()
	}
	cloned, err := keepBeforeUpgrade(filepath.Join(keep, file.Service), path, step.From, step.To, copies(ctx, file, step.From))
	if err != nil {
		return err
	}
	step.Stage, step.Cloned, step.Took = StageKept, cloned, time.Since(began)
	tell(step)
	return nil
}

// copyAtRest copies a service's file no one in this process has open — by a
// clone, else by its bytes, else as any file is copied (Copy) — and says
// whether the copy is a clone. Each way that doesn't do leaves nothing for
// the next.
func copyAtRest(ctx context.Context, file File, step int, clone Clone) func(source, target string) (bool, error) {
	return func(source, target string) (bool, error) {
		for _, way := range []struct {
			take   Clone
			clones bool
		}{{clone, true}, {copyBytes(ctx), false}} {
			err := takeAtRest(ctx, file, source, target, step, way.take)
			if err == nil {
				return way.clones, nil
			}
			for _, left := range Sidecars(target)[:4] {
				if err := removeIfThere(left); err != nil {
					return false, err
				}
			}
			if ctx.Err() != nil {
				return false, ctx.Err()
			}
			if errors.Is(err, errNotAtRest) {
				break
			}
		}
		return false, Copy(ctx, source, target)
	}
}

// copyBytes makes target a file of source's bytes, with its mode and time,
// until ctx ends.
func copyBytes(ctx context.Context) Clone {
	return func(source, target string, info fs.FileInfo) error {
		input, err := os.Open(source)
		if err != nil {
			return err
		}
		defer input.Close()
		output, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
		if err != nil {
			return err
		}
		// A piece at a time, so a start that is stopped isn't held to the end
		// of a large file; on Linux the system copies each without bringing it
		// here.
		for err == nil && ctx.Err() == nil {
			_, err = io.CopyN(output, input, copiedPiece)
		}
		if errors.Is(err, io.EOF) {
			err = nil
		}
		if err := errors.Join(err, ctx.Err(), output.Close()); err != nil {
			return err
		}
		return os.Chtimes(target, info.ModTime(), info.ModTime())
	}
}

// copiedPiece is how much of a file copyBytes takes at once.
const copiedPiece = 64 << 20

// errNotAtRest is a file another program is at work on.
var errNotAtRest = errors.New("the file isn't at rest")

// takeAtRest makes target a copy of the file at source by take, a clone or
// its bytes: what SQLite's log beside it still held is put in the file first,
// as the service's own opening would, and no one writes it while it is
// taken. The copy is then held to what it is a copy of, however it was made:
// it is as large, opens by itself, and holds the step the file held.
func takeAtRest(ctx context.Context, file File, source, target string, step int, take Clone) error {
	db, err := openFile(source)
	if err != nil {
		return err
	}
	defer db.Close()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	var busy, logged, moved int
	if err := conn.QueryRowContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`).Scan(&busy, &logged, &moved); err != nil {
		return err
	}
	if busy != 0 {
		return errNotAtRest
	}
	if _, err := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
		return errors.Join(errNotAtRest, err)
	}
	defer func() { _, _ = conn.ExecContext(context.WithoutCancel(ctx), `ROLLBACK`) }()
	for _, beside := range []string{source + "-wal", source + "-journal"} {
		if info, err := os.Stat(beside); err == nil && info.Size() > 0 {
			return errNotAtRest
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	if err := take(source, target, info); err != nil {
		return err
	}
	return holdsAlone(ctx, file, target, info.Size(), step)
}

// holdsAlone has a copy stand by itself, a file that needs no log beside it
// as one written anew does, and says whether it is as large as what it is a
// copy of and holds its step.
func holdsAlone(ctx context.Context, file File, target string, size int64, step int) error {
	info, err := os.Stat(target)
	if err != nil {
		return err
	}
	if info.Size() != size {
		return fmt.Errorf("the copy holds %d bytes of %d", info.Size(), size)
	}
	db, err := openCopy(target)
	if err != nil {
		return err
	}
	var mode string
	err = db.QueryRowContext(ctx, `PRAGMA journal_mode = DELETE`).Scan(&mode)
	if err == nil && mode != "delete" {
		err = fmt.Errorf("the copy stays in journal mode %s", mode)
	}
	if err == nil {
		var held int
		if held, err = file.Version(ctx, db); err == nil && held != step {
			err = fmt.Errorf("the copy is at step %d of %d", held, step)
		}
	}
	return errors.Join(err, db.Close())
}

// keepBeforeUpgrade has copy copy the file at path as it is into folder, named
// by when and between which steps, and lets go of the copies past the newest
// few; it says whether the copy is a clone.
func keepBeforeUpgrade(folder, path string, from, to int, copy func(source, target string) (bool, error)) (bool, error) {
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return false, err
	}
	if err := clearPartialCopies(folder); err != nil {
		return false, err
	}
	name := fmt.Sprintf("%s-step-%d-to-%d-%s", time.Now().UTC().Format("20060102T150405.000000000Z"), from, to, filepath.Base(path))
	partial := filepath.Join(folder, "."+name+partialCopy)
	cloned, err := copy(path, partial)
	if err == nil {
		err = syncWhole(partial)
	}
	if err == nil {
		err = os.Rename(partial, filepath.Join(folder, name))
	}
	if err != nil {
		return false, errors.Join(err, clearPartialCopies(folder))
	}
	// The folder's own place in the data folder may be as new as the copy.
	for _, named := range []string{folder, filepath.Dir(folder), filepath.Dir(filepath.Dir(folder))} {
		if err := syncFolder(named); err != nil {
			return false, err
		}
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return cloned, nil
	}
	copies := []string{}
	for _, entry := range entries {
		if !entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") && strings.HasSuffix(entry.Name(), ".db") {
			copies = append(copies, entry.Name())
		}
	}
	slices.Sort(copies)
	for _, old := range copies[:max(len(copies)-keptCopies, 0)] {
		_ = os.Remove(filepath.Join(folder, old))
	}
	return cloned, nil
}

// clearPartialCopies takes away what a copy that didn't finish left in folder:
// a start cut off while it copied left a part as large as the file, and
// people who start a server again because it doesn't answer left one each time.
func clearPartialCopies(folder string) error {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if name := entry.Name(); strings.HasPrefix(name, ".") && strings.Contains(name, ".db"+partialCopy) {
			if err := removeIfThere(filepath.Join(folder, name)); err != nil {
				return err
			}
		}
	}
	return nil
}

// syncWhole puts a file's content on the disk.
func syncWhole(path string) error {
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	return errors.Join(file.Sync(), file.Close())
}

// syncFolder puts a folder's names on the disk; on Windows the disk's own
// journal keeps them, and a folder can't be asked.
func syncFolder(path string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	folder, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(folder.Sync(), folder.Close())
}
