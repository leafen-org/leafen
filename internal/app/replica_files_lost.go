package app

import (
	"context"
	"fmt"
	"log"
	"math"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What the replica's place turned out to lack (replica_files_compare.go). A
// file whose content isn't there is lacking: it stays on the list and goes
// again, as one that changed does. Where this server's copy is gone as well,
// though a record names the file still, it is lost: no sending brings it back,
// and as long as the list named it no restore of the replica went past it. So
// a lost file goes off the list, the rest restores, and what the replica says
// of itself counts it, until it is back in the data folder or no record names
// it any more. Both are kept where a file's time is kept, as times none has.
//
// Off the list, a content is one the backups' pruning takes away, so what a
// place that went for a moment seemed to lack could go for good. A file is
// lost only once its content was asked for itself, twice, of a place that
// showed whose it is before and after (replica_files_back.go). It is looked
// for there now and then all the same, back on the list where it is, and its
// content isn't pruned meanwhile.
const (
	replicaFileLacking = math.MinInt64
	replicaFileLost    = math.MinInt64 + 1
)

const (
	// replicaLostSaid is how many of the files lost at once the log names.
	replicaLostSaid = 20
	// replicaLostSought is how long until the place is asked for the contents
	// of lost files again.
	replicaLostSought = 10 * time.Minute
)

// lacks is whether the place lacks a file's content though the list names it.
func (sent *replicaFilesSent) lacks(mark replicaFileMark) bool {
	file, listed := sent.held[mark]
	return listed && file.modifiedNS == replicaFileLacking
}

// markFiles keeps that files the list names are lacking, or lost and off it.
func (sent *replicaFilesSent) markFiles(paths []string, as int64) error {
	if len(paths) == 0 {
		return nil
	}
	contents := map[string]string{}
	if as == replicaFileLost {
		for _, path := range paths {
			content, err := sent.content(path)
			if err != nil {
				return err
			}
			contents[path] = content
		}
	}
	if err := sent.app.AuxRunInTransaction(func(txApp core.App) error {
		for _, path := range paths {
			if _, err := txApp.AuxDB().NewQuery(`UPDATE {{leafen_replica_files}} SET [[modified_ns]] = {:as} WHERE [[path]] = {:path}`).
				Bind(dbx.Params{"as": as, "path": path}).Execute(); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	for _, path := range paths {
		mark := replicaFileMarkOf(path)
		file, listed := sent.held[mark]
		if as == replicaFileLost {
			sent.drop(mark)
			sent.lostPaths[path] = replicaFileState{Bytes: file.bytes, ModifiedNS: as, SHA256: contents[path]}
		} else if listed {
			file.modifiedNS = as
			sent.set(mark, file)
		}
	}
	return nil
}

// adopt keeps files the replica's list names and this server knows nothing of
// as sent, their times unknown: the next look compares those in the data
// folder by their content, keeps those only a record names still, and takes
// the others off the list.
func (sent *replicaFilesSent) adopt(entries []scheduledBackupEntry) error {
	unknown := slices.DeleteFunc(slices.Clone(entries), func(entry scheduledBackupEntry) bool {
		_, held := sent.held[replicaFileMarkOf(entry.Path)]
		_, lost := sent.lostPaths[entry.Path]
		return held || lost
	})
	updates := make(map[string]replicaFileState, len(unknown))
	for _, entry := range unknown {
		updates[entry.Path] = replicaFileState{Bytes: entry.Bytes, SHA256: entry.SHA256}
	}
	return sent.remember(updates, nil)
}

// sayReplicaFilesLost has the server's log name lost files, as they turn out so and each
// time the replica starts: the settings say only how many there are.
func sayReplicaFilesLost(paths []string) {
	if len(paths) == 0 {
		return
	}
	more := ""
	if beyond := len(paths) - replicaLostSaid; beyond > 0 {
		more = fmt.Sprintf(" and %d more", beyond)
	}
	log.Printf("leafen: %d files that pages or messages have are neither in the data folder nor in the replica, so a restore of the replica goes without them: %s%s",
		len(paths), strings.Join(paths[:min(len(paths), replicaLostSaid)], ", "), more)
}

// askLost lets go of the lost files no record names any more, asked as often
// as those missing here alone are, and puts those whose contents are at the
// place after all back on the list.
func (sync *replicaFileSync) askLost(ctx context.Context) error {
	sync.keepLostContents()
	if len(sync.sent.lostPaths) == 0 || time.Since(sync.lostAskedAt) < replicaFileMissingAsked {
		return nil
	}
	sync.lostAskedAt = time.Now()
	seeks := time.Since(sync.lostSoughtAt) >= replicaLostSought
	if seeks {
		sync.lostSoughtAt = time.Now()
	}
	gone, there := []string{}, []replicaFileSent{}
	for path, state := range sync.sent.lostPaths {
		if err := ctx.Err(); err != nil {
			return err
		}
		// A record that can't be asked keeps the file.
		if named, err := sync.named(ctx, path); err != nil {
			continue
		} else if !named {
			gone = append(gone, path)
			continue
		}
		if !seeks || sync.back.damaged(path, state.SHA256) {
			continue
		}
		// So does a place that can't be asked, or doesn't say.
		entry := scheduledBackupEntry{Path: path, SHA256: state.SHA256, Bytes: state.Bytes}
		if held, err := sync.contentThere(entry); err == nil && held {
			sync.back.forget(path)
			there = append(there, replicaFileSent{path: path, name: sync.key.blobName(state.SHA256), copied: true,
				state: replicaFileState{Bytes: state.Bytes, SHA256: state.SHA256}})
		}
	}
	if err := sync.sent.remember(nil, gone); err != nil || len(there) == 0 {
		return err
	}
	for _, one := range there {
		scheduledBackupContents.add(one.name)
	}
	if err := sync.list(ctx, there); err != nil {
		return err
	}
	sync.app.Logger().Warn("replica: the contents of files it had lost are at its place after all; they are on its list again",
		"files", len(there), "first", there[0].path)
	return nil
}

// keepLostContents keeps the contents of lost files from being pruned.
func (sync *replicaFileSync) keepLostContents() {
	kept := make(map[string]bool, len(sync.sent.lostPaths))
	for _, state := range sync.sent.lostPaths {
		kept[sync.key.blobName(state.SHA256)] = true
	}
	scheduledBackupContents.keep(kept)
}
