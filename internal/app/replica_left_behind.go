package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Files left behind at a takeover. A server taken over — its standby told to
// take over now, or by itself once this server stopped, or another server
// restored from the replica — takes no more changes, and the files that
// hadn't reached the replica by then are on its disk alone: the server that
// took over has their records without their bytes. Once this one runs, it
// sends them through the place both reach, in "replica/left", apart from the
// replica, which is the other server's to write:
//
//   - "<server>.json" lists what the server taken over holds that the replica
//     lacked, named as snapshots name their writer;
//   - "<server>.wanted.json" answers which of them the server that took over
//     wants: those its records name and its disk lacks;
//   - "<server>/" holds their contents on the way, each gone once taken.
//
// The server that took over reads only the lists of those it goes on as
// (replica_takeover_lineage.go), never puts a file where one is, and takes
// only what its own records name, so nothing deleted since comes back. With
// backup protection all of it is sealed with the backups' key. The sending
// side is replica_left_behind_send.go, the taking one
// replica_left_behind_take.go.

const (
	replicaLeftName         = "left"
	replicaLeftFormat       = "leafen.replica-left"
	replicaLeftVersion      = 1
	replicaLeftListSuffix   = ".json"
	replicaLeftWantedSuffix = ".wanted.json"
)

// replicaLeftList is a list of files, the one left or the one wanted.
type replicaLeftList struct {
	Format  string            `json:"format"`
	Version int               `json:"version"`
	Files   []replicaLeftFile `json:"files"`
}

type replicaLeftFile struct {
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
}

func replicaLeftFolder() string {
	return scheduledBackupStoreJoin(replicaRoot(), replicaLeftName)
}

func replicaLeftListPath(key *scheduledBackupKey, writer, suffix string) string {
	return scheduledBackupStoreJoin(replicaLeftFolder(), key.fileName(writer+suffix))
}

// replicaLeftContentName names a content on its way by the path it is for
// and its SHA-256, neither readable from the name where the place is sealed.
func replicaLeftContentName(key *scheduledBackupKey, path, digest string) string {
	return replicaLeftContentStart(key, path) + key.blobName(digest)
}

func replicaLeftContentStart(key *scheduledBackupKey, path string) string {
	digest := sha256.Sum256([]byte("leafen left file\x00" + path))
	return key.blobName(hex.EncodeToString(digest[:]))[:32] + "-"
}

func readReplicaLeftList(store scheduledBackupStore, key *scheduledBackupKey, path string) (*replicaLeftList, error) {
	reader, err := key.reader(store, path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	raw, err := io.ReadAll(io.LimitReader(reader, 1<<30))
	if err != nil {
		return nil, err
	}
	list := &replicaLeftList{}
	if err := json.Unmarshal(raw, list); err != nil || list.Format != replicaLeftFormat || list.Version != replicaLeftVersion {
		return nil, errors.New("the list of files left behind is not valid")
	}
	return list, nil
}

func writeReplicaLeftList(store scheduledBackupStore, key *scheduledBackupKey, path string, files []replicaLeftFile) error {
	if files == nil {
		files = []replicaLeftFile{}
	}
	raw, err := json.Marshal(replicaLeftList{Format: replicaLeftFormat, Version: replicaLeftVersion, Files: files})
	if err != nil {
		return err
	}
	if key != nil {
		sealed := bytes.Buffer{}
		if err := key.seal(&sealed, bytes.NewReader(raw)); err != nil {
			return err
		}
		raw = sealed.Bytes()
	}
	if err := store.MakeDir(replicaLeftFolder()); err != nil {
		return err
	}
	return store.Replace(path, raw)
}

// replicaLeftTotal is how many files a list still has, and their bytes.
func replicaLeftTotal(files []replicaLeftFile) replicaFilesLeft {
	left := replicaFilesLeft{}
	for _, file := range files {
		left.add(file.Path, file.Bytes)
	}
	return left
}

// replicaLeftPathTaken is whether a path is one a server leaves behind: a
// file of the large-file folder, whole. The secrets and settings beside it
// are each server's own from the takeover on.
func replicaLeftPathTaken(path string) bool {
	return scheduledBackupEntryPathValid(path) && strings.HasPrefix(path, core.LocalStorageDirName+"/") &&
		replicaFileRank(replicaFile{path: path}) != replicaRankUnfinished
}

// filesLeftBehind is what this server's data folder holds that the replica
// lacked when it was last this server's to write, in the order they go.
func filesLeftBehind(ctx context.Context, app core.App) ([]replicaFile, error) {
	if err := ensureReplicaFileTable(app); err != nil {
		return nil, err
	}
	known, err := replicaFilesSent(app)
	if err != nil {
		return nil, err
	}
	sync := &replicaFileSync{app: app, known: known}
	_, changed, err := sync.walk(ctx)
	if err != nil {
		return nil, err
	}
	left := []replicaFile{}
	for _, file := range changed {
		if replicaLeftPathTaken(file.path) {
			left = append(left, file)
		}
	}
	quick, long := sync.sending.order(left)
	return append(quick, long...), nil
}

// builtinAppFilesAmong are those of files that are the built-in apps', which
// the program itself holds.
func builtinAppFilesAmong(app core.App, files []replicaFile) map[string]bool {
	leafens := map[string]bool{}
	if !slices.ContainsFunc(files, func(file replicaFile) bool { return replicaFileRank(file) == replicaRankApp }) {
		return leafens
	}
	digests := []string{}
	// dropped read: what the screens count only; unread, the apps' files are counted too
	_ = app.DB().NewQuery(`SELECT DISTINCT [[files.sha256]] FROM {{leafen_app_package_files}} AS [[files]]
		JOIN {{leafen_app_packages}} AS [[packages]] ON [[packages.hash]] = [[files.package_hash]]
		WHERE [[packages.trust]] = 'builtin'`).Column(&digests)
	for _, digest := range digests {
		path := core.LocalStorageDirName + "/" + appPackageFileKey(digest)
		leafens[path], leafens[path+storedFileAttributesSuffix] = true, true
	}
	return leafens
}

// replicaServerLeft is what a server's part in a takeover's files is now:
// those it still sends as the one taken over, or those still to come to it
// as the one that took over, known once the other's list was read.
type replicaServerLeft struct {
	replicaFilesLeft
	known bool
}

func (runner *replicationRunner) leftBehind() replicaServerLeft {
	runner.mu.Lock()
	defer runner.mu.Unlock()
	return runner.left
}

func (runner *replicationRunner) setLeftBehind(left replicaServerLeft) {
	runner.mu.Lock()
	changed := runner.left != left
	runner.left = left
	runner.mu.Unlock()
	if changed {
		noteServerSettingsChangedSoon(runner.app)
	}
}
