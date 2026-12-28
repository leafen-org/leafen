package app

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/benbjohnson/litestream"
	"github.com/superfly/ltx"

	"leafen.org/leafen/internal/storedfiles"
)

// What a standby can't bring of its primary's replica, because the replica
// doesn't hold it: files its list names and its place lacks, files a piece of
// the list that is gone named, and changes past a gap in a database's. A
// primary that runs sends them again. Without it they don't come, and a
// standby that took over by itself then would leave them behind with no word.
// So it doesn't: its screen says what is lacking, and it takes over once an
// administrator, shown that, asks it to (takesOverWithout).

// standbyDatabasesAsked is how often a standby whose primary is still asks
// whether the databases it follows go on to their last changes.
const standbyDatabasesAsked = time.Minute

// takesOverWithout says whether a takeover may begin without what the replica
// lacks: all the rest is here, and a database goes back to some moment.
func (session *standbySession) takesOverWithout() bool {
	return session.receiving.ended == nil && session.lacks != nil && session.lacks.restorable() && session.databasesHere() && session.filesKnown()
}

// noteFiles keeps what a receiving that is over couldn't bring, nil for one
// that brought all.
func (session *standbySession) noteFiles(lacks *replicaLacks) {
	files := []replicaLackedFile{}
	if lacks != nil {
		files = lacks.files
	}
	session.noteLacks(files, session.lackedDatabases())
}

func (session *standbySession) lackedDatabases() []replicaReach {
	if session.lacks == nil {
		return nil
	}
	return session.lacks.databases
}

func (session *standbySession) noteLacks(files []replicaLackedFile, databases []replicaReach) {
	before := session.lacks
	if session.lacks = (&replicaLacks{files: files, databases: databases}); !session.lacks.any() {
		session.lacks = nil
		return
	}
	if before == nil || len(before.files) != len(files) || len(before.databases) != len(databases) {
		session.runner.app.Logger().Warn("standby: the replica lacks some of what it held; not taking over without it by itself",
			"files", len(files), "databases", len(databases), "lacks", session.lacks.String())
	}
}

// askDatabases looks, once the primary is still, whether the databases go on
// to their last changes from where they were followed to.
func (session *standbySession) askDatabases(ctx context.Context, now time.Time) error {
	if session.watch.still(now) < replicaTakeOverAfter/2 {
		if len(session.lackedDatabases()) > 0 || len(session.expected.own) > 0 {
			files := []replicaLackedFile{}
			if session.lacks != nil {
				files = session.lacks.files
			}
			session.noteLacks(files, session.expected.own)
		}
		session.askedDatabases = time.Time{}
		return nil
	}
	if now.Sub(session.askedDatabases) < standbyDatabasesAsked {
		return nil
	}
	session.askedDatabases = now
	if older, err := session.placeOlder(ctx, session.store); errors.Is(err, errStandbyReadingAnew) {
		return nil
	} else if err != nil || older != nil {
		return err
	}
	// What its primary had waiting as it was lost, not at the last look, which
	// may be a minute old (lookForExpected).
	if contents, err := readReplicaContents(session.store); err != nil {
		return err
	} else if contents != nil {
		session.expected.behind = contents.Behind
	}
	followed := map[string]*replicaStoreClient{dataDatabaseFile: session.databaseClient(dataDatabaseFile)}
	for _, name := range session.followedServices() {
		followed[name] = session.databaseClient(name)
	}
	short := []replicaReach{}
	for name, client := range followed {
		reach, err := standbyDatabaseReach(ctx, client, filepath.Join(session.folder, name))
		if err != nil {
			return err
		}
		if reach == nil {
			reach = session.behindHere(name)
		}
		if reach == nil {
			if reach, err = session.neverHere(ctx, client, name); err != nil {
				return err
			}
		}
		if reach != nil {
			reach.name = name
			short = append(short, *reach)
		}
	}
	short = append(append(short, session.expected.absent...), session.expected.own...)
	if !session.expected.files && !session.askNamed.Swap(true) {
		session.lastFiles = time.Time{}
	}
	files := []replicaLackedFile{}
	if session.lacks != nil {
		files = session.lacks.files
	}
	session.noteLacks(files, short)
	return nil
}

// standbyDatabaseReach is where a followed database stays, nil where the
// replica leads on from there to its last change.
func standbyDatabaseReach(ctx context.Context, client *replicaStoreClient, path string) (*replicaReach, error) {
	followed, err := litestream.ReadTXIDFile(path)
	if err != nil || followed == 0 {
		// One not followed yet is waited for as it is.
		return nil, nil
	}
	files, reach := []*ltx.FileInfo{}, &replicaReach{}
	for level := 0; level <= litestream.SnapshotLevel; level++ {
		listed, err := client.LTXFiles(ctx, level, 0, false)
		if err != nil {
			return nil, err
		}
		for listed.Next() {
			info := listed.Item()
			files = append(files, info)
			if reach.last = max(reach.last, info.MaxTXID); info.MaxTXID <= followed && info.CreatedAt.After(reach.at) {
				reach.at = info.CreatedAt
			}
		}
		if err := listed.Close(); err != nil {
			return nil, err
		}
	}
	// As if all up to where it was followed were in one file.
	files = append(files, &ltx.FileInfo{Level: litestream.SnapshotLevel, MinTXID: 1, MaxTXID: followed})
	if reach.last <= followed || replicaFilesReach(files) >= reach.last {
		return nil, nil
	}
	if reach.at.IsZero() {
		reach.at = time.Now()
	}
	return reach, nil
}

// askRecords finds, on a list with a gap, the files the followed databases
// name: those whose contents the place may hold still are brought with the
// rest, and those that aren't here either are lacking.
func (bringing *standbyBringing) askRecords(ctx context.Context, listed *replicaFilesListed) error {
	session := bringing.session
	restoring := &replicaFilesRestoring{store: bringing.store, root: scheduledBackupRootName, key: session.key, spool: session.runner.app.DataDir(),
		target: session.folder, lacks: &replicaLacks{}}
	if err := restoring.askRecords(ctx, listed); err != nil {
		return err
	}
	for _, file := range restoring.lacks.files {
		if _, here, err := session.applied.content(file.Path); err != nil {
			return err
		} else if !here {
			bringing.lacking.files = append(bringing.lacking.files, file)
		}
	}
	for _, entry := range restoring.beside {
		if content, here, err := session.applied.content(entry.Path); err != nil {
			return err
		} else if here && content == entry.SHA256 {
			continue
		}
		bringing.coming.files.Add(1)
		bringing.coming.bytes.Add(entry.Bytes)
		if err := bringing.add(standbyFileChange{path: entry.Path, entry: entry, listed: true}); err != nil {
			return err
		}
	}
	return nil
}

// lacked is what of the replica's files couldn't come, named, nil for none.
func (bringing *standbyBringing) lacked(ctx context.Context) error {
	if !bringing.lacking.any() {
		return nil
	}
	bringing.lacking.name(ctx, bringing.session.runner.app, bringing.session.folder)
	return errReplicaLacks{bringing.lacking}
}

// lacksOnly is what a receiving lacked where nothing else kept it from
// bringing the rest.
func lacksOnly(err error) *replicaLacks {
	var lacking errReplicaLacks
	if errors.As(err, &lacking) {
		return lacking.lacks
	}
	return nil
}

// makeAttributes makes anew what the file store keeps beside the files brought
// on a list with a gap that hid it (attributesByBytes).
func (session *standbySession) makeAttributes() error {
	return filepath.WalkDir(filepath.Join(session.files(), storedfiles.Folder), func(path string, entry fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		} else if err != nil || !entry.Type().IsRegular() {
			return err
		}
		attributes, err := attributesByBytes(path)
		if err != nil || attributes == nil {
			return err
		}
		return os.WriteFile(path+storedFileAttributesSuffix, attributes, 0o600)
	})
}
