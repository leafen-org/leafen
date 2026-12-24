package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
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
	return key.blobName(hex.EncodeToString(digest[:]))[:replicaLeftContentStartLength-1] + "-"
}

// replicaLeftContentStartLength is how long the start of a content's name is,
// the part that says the path it is for.
const replicaLeftContentStartLength = 33

// replicaLeftWaitingMost is how many contents a server sends ahead to the
// place, there at once waiting to be taken; the one taking them takes half
// as many a turn, so the next are put while it takes. A place lists a folder
// in one answer — a WebDAV server writes a few hundred bytes an entry, and a
// listing is read up to webdavBackupListLimit — so a folder sent full while
// the other server was off or slower, tens of thousands, could be listed by
// neither of them again, and what was left would never come. One an earlier
// version filled so its sender empties and fills again (replicaLeftSender.send).
const (
	replicaLeftWaitingMost = 2048
	replicaLeftTakeMost    = replicaLeftWaitingMost / 2
)

// replicaLeftContents are the contents a place holds on their way, by the
// start of their name, so that a file finds its own at once however many
// wait — one turn's work goes with the files and contents, not with each
// pair of them. Of two of one path, sent again with other bytes, the one
// listed last. Only names a content goes by count: what a place writes
// beside one on its way in (a WebDAV server's part file) begins the same.
func replicaLeftContents(entries []scheduledBackupStoreEntry) map[string]string {
	byStart := make(map[string]string, len(entries))
	for _, entry := range entries {
		if !entry.Dir && replicaLeftContentNamed(entry.Name) {
			byStart[entry.Name[:replicaLeftContentStartLength]] = entry.Name
		}
	}
	return byStart
}

// replicaLeftContentNamed is whether a name is one a content goes by: the
// start that says its path, then its SHA-256 or its keyed name, all in hex.
func replicaLeftContentNamed(name string) bool {
	if len(name) != replicaLeftContentStartLength+sha256.Size*2 || name[replicaLeftContentStartLength-1] != '-' {
		return false
	}
	for at, letter := range name {
		if at != replicaLeftContentStartLength-1 && (letter < '0' || letter > '9') && (letter < 'a' || letter > 'f') {
			return false
		}
	}
	return true
}

var errReplicaLeftListInvalid = errors.New("the list of files left behind is not valid")

// readReplicaLeftList reads a list at the place a file at a time, each
// handed to each as it is read (replica_list_read.go), and whether there is
// one. What a reader keeps is its own choice — the files its own records or
// its own disk hold —, and it keeps nothing of a list that failed.
func readReplicaLeftList(store scheduledBackupStore, key *scheduledBackupKey, path string, each func(replicaLeftFile) error) (bool, error) {
	reader, err := key.reader(store, path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer reader.Close()
	list := newReplicaListReader(reader, errReplicaLeftListInvalid)
	format, version := "", 0
	known := func() bool { return format == replicaLeftFormat && version == replicaLeftVersion }
	err = list.object(func(name string) error {
		switch name {
		case "format":
			return list.value(&format)
		case "version":
			return list.value(&version)
		case "files":
			// Written after what says the list's form, which is known
			// before any file of it is handed on.
			if !known() {
				return errReplicaLeftListInvalid
			}
			return list.values(func() error {
				file := replicaLeftFile{}
				if err := list.value(&file); err != nil {
					return err
				}
				return each(file)
			})
		}
		return list.skip()
	})
	if err == nil && !known() {
		err = errReplicaLeftListInvalid
	}
	return true, err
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
	sent, err := openReplicaFilesSent(app)
	if err != nil {
		return nil, err
	}
	sync, ranked := &replicaFileSync{app: app, sent: sent}, []replicaFileRanked{}
	if err := sync.walk(ctx, func(file replicaFile) {
		if replicaLeftPathTaken(file.path) {
			ranked = append(ranked, sync.sending.ranked(file))
		}
	}); err != nil {
		return nil, err
	}
	slices.SortFunc(ranked, replicaFileRanked.compare)
	left := make([]replicaFile, len(ranked))
	for at, file := range ranked {
		left[at] = file.replicaFile
	}
	return left, nil
}

// toldBuiltinAppFiles tells the files that are the built-in apps', which the
// program itself holds, from the others.
func toldBuiltinAppFiles(app core.App) func(replicaFile) bool {
	var leafens map[string]bool
	return func(file replicaFile) bool {
		if replicaFileRank(file) != replicaRankApp {
			return false
		}
		if leafens == nil {
			leafens = map[string]bool{}
			digests := []string{}
			// dropped read: what the screens count only; unread, the apps' files are counted too
			_ = app.DB().NewQuery(`SELECT DISTINCT [[files.sha256]] FROM {{leafen_app_package_files}} AS [[files]]
				JOIN {{leafen_app_packages}} AS [[packages]] ON [[packages.hash]] = [[files.package_hash]]
				WHERE [[packages.trust]] = 'builtin'`).Column(&digests)
			for _, digest := range digests {
				path := core.LocalStorageDirName + "/" + appPackageFileKey(digest)
				leafens[path], leafens[path+storedFileAttributesSuffix] = true, true
			}
		}
		return leafens[file.path]
	}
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
