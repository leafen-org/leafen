package app

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/benbjohnson/litestream"
	"github.com/superfly/ltx"
)

// A standby follows each database of its primary's replica, the documents' and
// every service's file alike, through Litestream's following restore. The
// primary puts the small files of a replica together into larger ones and lets
// them go; one gone between its listing and its reading ended the follow, and
// with it the whole of the standby's following, which began again: its place
// opened anew, the files' list read whole. What the file held is in a larger
// one by then, so the follow goes on from where it was.

const (
	standbyFollowEvery = time.Second
	// standbyFollowGoneMost is how many times in a row, with nothing followed
	// between, a file may be gone before the follow ends all the same.
	standbyFollowGoneMost = 10
	// followedChanged is beside a copy, after its name: the time of the last
	// change it holds, or was about to.
	followedChanged = "-changed"
	// followedAnew comes before the name of a copy as it is read anew.
	followedAnew = "anew-"
)

// followedCopySuffixes are what lies beside a followed copy, itself first.
var followedCopySuffixes = []string{"", "-txid", followedChanged, "-wal", "-shm"}

// followedReplica is a database's replica as one copy of it is read from it. It
// keeps the time of the last change beside the copy, before the change is in it.
type followedReplica struct {
	*replicaStoreClient
	path    string
	changed int64
	// quiet has it asked only where there is something new, nil for asked each
	// time (replica_quiet.go).
	quiet *followedQuiet
}

func followReplica(client *replicaStoreClient, path string) *followedReplica {
	return &followedReplica{replicaStoreClient: client, path: path, changed: readFollowedChanged(path)}
}

// OpenLTXFile opens a file from its start with its own time noted.
func (followed *followedReplica) OpenLTXFile(ctx context.Context, level int, minTXID, maxTXID ltx.TXID, offset, size int64) (io.ReadCloser, error) {
	reader, err := followed.replicaStoreClient.OpenLTXFile(ctx, level, minTXID, maxTXID, offset, size)
	if err != nil || offset > 0 || size > 0 && size < ltx.HeaderSize {
		return reader, err
	}
	header, whole, err := ltx.PeekHeader(reader)
	if err == nil && header.Timestamp > followed.changed {
		if err := os.WriteFile(followed.path+followedChanged, []byte(strconv.FormatInt(header.Timestamp, 10)), 0o600); err != nil {
			return nil, errors.Join(err, reader.Close())
		}
		followed.changed = header.Timestamp
	}
	// One whose header doesn't read says so to what reads it.
	return struct {
		io.Reader
		io.Closer
	}{whole, reader}, nil
}

func readFollowedChanged(path string) int64 {
	raw, err := os.ReadFile(path + followedChanged)
	if err != nil {
		return 0
	}
	at, _ := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
	return at
}

// followedChangedAt is the time of a copy's last change, none without a copy.
// A copy an earlier version followed was last written about then.
func followedChangedAt(path string) time.Time {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	if at := readFollowedChanged(path); at > 0 {
		return time.UnixMilli(at)
	}
	return info.ModTime()
}

// followReplicaDatabase follows a database's replica into the session's folder
// until ctx ends. A copy newer than the replica waits for it to go on, unless
// the replica was chosen over it (replica_standby_older.go).
func (session *standbySession) followReplicaDatabase(ctx context.Context, app core.App, client *replicaStoreClient, name string) error {
	folder, again := session.folder, session.age.followAgain(name)
	path := filepath.Join(folder, name)
	options := litestream.NewRestoreOptions()
	options.OutputPath = path
	options.Follow, options.FollowInterval = true, standbyFollowEvery
	gone, reread := 0, false
	for {
		older, anew, err := standbyCopyNewer(ctx, client, path)
		if err != nil {
			return err
		}
		if anew || older != nil && session.fromReplica {
			err := readReplicaAnew(ctx, app, client, name, folder)
			full := errors.Is(err, errStandbyNoRoom)
			if session.age.waitsForRoom(name, full); full && waited(ctx, standbyOlderAsked) {
				continue
			}
			if err != nil {
				return err
			}
			if anew && name == dataDatabaseFile {
				// Its file list is numbered from the beginning again too.
				_ = os.Remove(filepath.Join(folder, standbyListedName))
			}
			continue
		}
		if older != nil {
			if waited(ctx, standbyOlderAsked) {
				continue
			}
			return nil
		}
		before, _ := litestream.ReadTXIDFile(path)
		following, stop := context.WithCancel(ctx)
		go func() {
			select {
			case <-again:
				stop()
			case <-following.Done():
			}
		}()
		reading := followReplica(client, path)
		reading.quiet = &followedQuiet{name: name, tellings: &session.tellings}
		err = readingReplica(app, reading, name).Restore(following, options)
		toldAgain := following.Err() != nil && ctx.Err() == nil
		stop()
		if toldAgain {
			continue
		}
		if err == nil || ctx.Err() != nil {
			return err
		}
		if after, _ := litestream.ReadTXIDFile(path); after > before {
			gone = 0
		}
		switch {
		case followCannotResume(err) && !reread:
			// What was followed can't go on from the replica as it is now,
			// and that isn't older.
			if err := readReplicaAnew(ctx, app, client, name, folder); err != nil {
				return err
			}
			reread = true
			continue
		case errors.Is(err, fs.ErrNotExist) && gone < standbyFollowGoneMost:
			gone++
		default:
			return err
		}
		if !waited(ctx, standbyFollowEvery) {
			return nil
		}
	}
}

// waited waits, and is false where ctx ended first.
func waited(ctx context.Context, wait time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(wait):
		return true
	}
}

// readReplicaAnew reads a database whole beside the copy there, and only once
// it is whole puts that one by and itself in its place.
func readReplicaAnew(ctx context.Context, app core.App, client *replicaStoreClient, name, folder string) error {
	path, beside := filepath.Join(folder, name), filepath.Join(folder, followedAnew+name)
	removeFollowedCopy(beside)
	if info, err := os.Stat(path); err == nil {
		if free, _, ok := dataDiskSpace(folder); ok && free < uint64(info.Size())+standbyAnewRoom {
			return errStandbyNoRoom
		}
	}
	options := litestream.NewRestoreOptions()
	options.OutputPath, options.IntegrityCheck = beside, litestream.IntegrityCheckQuick
	txid, err := readingReplica(app, followReplica(client, beside), name).RestoreWithTXID(ctx, options)
	if err == nil {
		err = litestream.WriteTXIDFile(beside, txid)
	}
	if err != nil {
		removeFollowedCopy(beside)
		if diskFull(err) {
			return errors.Join(errStandbyNoRoom, err)
		}
		return err
	}
	if err := keepStandbyCopy(app, path); err != nil {
		return err
	}
	// The database last: cut off before it, there is none, and it is read again.
	for _, suffix := range []string{"-txid", followedChanged, ""} {
		if err := os.Rename(beside+suffix, path+suffix); err != nil {
			return err
		}
	}
	return nil
}

// followCannotResume is a follow that can't go on from the replica as it is
// now, or from a copy whose log holds changes the follow didn't put there.
func followCannotResume(err error) bool {
	return strings.Contains(err.Error(), "cannot resume follow mode") || strings.Contains(err.Error(), "cannot follow database with non-empty WAL")
}

func removeFollowedCopy(path string) {
	for _, suffix := range followedCopySuffixes {
		_ = os.Remove(path + suffix)
	}
}
