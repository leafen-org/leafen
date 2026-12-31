package app

import (
	"errors"
	"io/fs"
	"slices"
	"sort"
	"strings"
	"time"

	"leafen.org/leafen/internal/clockback"
)

// pruneScheduledBackups keeps the newest `keep` whole snapshots of this
// server's (scheduled_backup_writer.go), clears the parts runs left when
// they stopped, and removes the contents no snapshot in the place names. It
// answers what stays, this server's snapshots and those whose writer can't
// be read, which it leaves as another server's. made is the one just made,
// which always stays.
func pruneScheduledBackups(store scheduledBackupStore, root, dataDir, made string, keep int, key *scheduledBackupKey, ownership scheduledBackupOwnership,
	now time.Time) (scheduledBackupSnapshotsParted, error) {
	snapshotsRoot := scheduledBackupStoreJoin(root, scheduledBackupSnapshotsName)
	all, err := wholeScheduledBackupSnapshots(store, root, now)
	if err != nil {
		return scheduledBackupSnapshotsParted{}, err
	}
	kept := scheduledBackupSnapshotsOf(store, root, all, ownership, true)
	kept.own = scheduledBackupSnapshotsAsMade(kept.own, made, now)
	removed := map[string]bool{}
	for len(kept.own) > keep {
		if err := store.RemoveAll(scheduledBackupStoreJoin(snapshotsRoot, kept.own[0])); err != nil {
			return scheduledBackupSnapshotsParted{}, err
		}
		removed[kept.own[0]] = true
		kept.own = kept.own[1:]
	}
	whole := []string{}
	for _, name := range all {
		if !removed[name] {
			whole = append(whole, name)
		}
	}
	// Another server's run may be copying contents its snapshot doesn't
	// name yet: while another server writes here, a content that no
	// snapshot names goes only once it is a day old.
	writing := kept.others > 0 || kept.unread > 0 || scheduledBackupPartsInProgress(store, root)
	if err := scheduledBackupContents.prune(func(remove func(name string, remove func() error) error) error {
		return pruneScheduledBackupContents(store, root, dataDir, whole, writing, key, now, remove)
	}); err != nil {
		return scheduledBackupSnapshotsParted{}, err
	}
	return kept, nil
}

// pruneScheduledBackupContents removes the contents that neither a whole
// snapshot nor the continuous replica names, each through remove, which
// keeps one the replica is adding (scheduledBackupContents). The names are
// gathered beside the data and read back in order as the contents are gone
// through in order (scheduled_backup_contents_named.go).
func pruneScheduledBackupContents(store scheduledBackupStore, root, dataDir string, whole []string, writing bool, key *scheduledBackupKey, now time.Time,
	remove func(name string, remove func() error) error) error {
	snapshotsRoot := scheduledBackupStoreJoin(root, scheduledBackupSnapshotsName)
	named := &backupContentNames{dataDir: dataDir}
	defer named.drop()
	// What the continuous replica names stays as well; a replica that
	// can't be read keeps every content, and so does a list that isn't there
	// beside one, or while the place is away.
	listed := false
	if err := replicaFileNames(store, root, key, dataDir, func(name string) error {
		listed = true
		return named.add(name)
	}); err != nil || !listed && !replicaNone(store, root, whole) {
		return nil
	}
	// Of each list only the contents it names are kept, as they are read.
	name := func(file scheduledBackupEntry) error {
		if file.Blob != "" {
			return named.add(file.Blob)
		}
		return named.add(file.SHA256)
	}
	for _, snapshot := range whole {
		if _, err := visitScheduledBackupManifestIn(store, scheduledBackupStoreJoin(snapshotsRoot, snapshot), key, name); err != nil {
			// A snapshot that can't be read, as one sealed under another
			// password, keeps every content.
			return nil
		}
	}
	reading, err := named.read()
	if err != nil {
		return err
	}
	blobs := scheduledBackupStoreJoin(root, scheduledBackupBlobsName, "sha256")
	prefixes, err := store.List(blobs)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	sort.Slice(prefixes, func(left, right int) bool { return prefixes[left].Name < prefixes[right].Name })
	for _, prefix := range prefixes {
		place := scheduledBackupStoreJoin(blobs, prefix.Name)
		if !prefix.Dir {
			if strings.HasPrefix(prefix.Name, scheduledBackupIncomingPrefix) && !prefix.Modified.IsZero() &&
				now.Sub(prefix.Modified) > scheduledBackupAbandonedAge {
				_ = store.RemoveAll(place)
			}
			continue
		}
		contents, err := store.List(place)
		if err != nil {
			return err
		}
		sort.Slice(contents, func(left, right int) bool { return contents[left].Name < contents[right].Name })
		for _, content := range contents {
			if content.Dir {
				continue
			}
			if strings.HasPrefix(content.Name, scheduledBackupIncomingPrefix) {
				if !content.Modified.IsZero() && now.Sub(content.Modified) > scheduledBackupAbandonedAge {
					_ = store.RemoveAll(scheduledBackupStoreJoin(place, content.Name))
				}
				continue
			}
			// A content is judged in the folder its name puts it in, in
			// order; one elsewhere isn't Leafen's, and stays.
			held, ok := backupContentNameOf(content.Name)
			if !ok || content.Name[:2] != prefix.Name {
				continue
			}
			kept, err := reading.named(held)
			if err != nil {
				return err
			}
			if !kept && (!writing || (!content.Modified.IsZero() && now.Sub(content.Modified) > scheduledBackupAbandonedAge)) {
				if err := remove(content.Name, func() error {
					return store.RemoveAll(scheduledBackupStoreJoin(place, content.Name))
				}); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// scheduledBackupSnapshotsAsMade puts snapshots named by when they were made,
// oldest first, in the order they were made in: one named for a time still to
// come was made by a clock that ran ahead, before it was put back, and so before
// those named for a time that has been. Where the clock may be the one that is
// wrong they stay in the order of their names: the latest of all aren't taken
// for the oldest. The one just made is the last either way. By their names
// alone it was the oldest, and went as soon as it was whole.
func scheduledBackupSnapshotsAsMade(names []string, made string, now time.Time) []string {
	from, unsure := scheduledBackupNameAhead(now), scheduledBackupClockUnsure(now)
	early, since, last := []string{}, []string{}, []string{}
	for _, name := range names {
		switch {
		case name == made:
			last = append(last, name)
		case name > from && !unsure:
			early = append(early, name)
		default:
			since = append(since, name)
		}
	}
	return slices.Concat(early, since, last)
}

// scheduledBackupNameAhead is the name past which a snapshot was named for a
// time still to come.
func scheduledBackupNameAhead(now time.Time) string {
	return now.Add(clockback.Slack).UTC().Format(scheduledBackupSnapshotLayout)
}

// wholeScheduledBackupSnapshots names a place's whole snapshots, the oldest
// first, and clears the parts runs left when they stopped.
func wholeScheduledBackupSnapshots(store scheduledBackupStore, root string, now time.Time) ([]string, error) {
	snapshotsRoot := scheduledBackupStoreJoin(root, scheduledBackupSnapshotsName)
	entries, err := store.List(snapshotsRoot)
	if err != nil {
		return nil, err
	}
	whole := []string{}
	for _, entry := range entries {
		path := scheduledBackupStoreJoin(snapshotsRoot, entry.Name)
		if strings.HasPrefix(entry.Name, scheduledBackupIncompletePrefix) {
			if !entry.Modified.IsZero() && now.Sub(entry.Modified) > scheduledBackupAbandonedAge {
				_ = store.RemoveAll(path)
			}
			continue
		}
		if entry.Dir && !strings.HasPrefix(entry.Name, ".") && scheduledBackupManifestPresent(store, path) {
			whole = append(whole, entry.Name)
		}
	}
	sort.Strings(whole)
	return whole, nil
}

// wholeScheduledBackupSnapshotsListed names a place's whole snapshots, the
// oldest first, clearing nothing.
func wholeScheduledBackupSnapshotsListed(store scheduledBackupStore, root string) ([]string, error) {
	snapshotsRoot := scheduledBackupStoreJoin(root, scheduledBackupSnapshotsName)
	entries, err := store.List(snapshotsRoot)
	if err != nil {
		return nil, err
	}
	whole := []string{}
	for _, entry := range entries {
		if entry.Dir && !strings.HasPrefix(entry.Name, ".") &&
			scheduledBackupManifestPresent(store, scheduledBackupStoreJoin(snapshotsRoot, entry.Name)) {
			whole = append(whole, entry.Name)
		}
	}
	sort.Strings(whole)
	return whole, nil
}

func scheduledBackupManifestPresent(store scheduledBackupStore, snapshot string) bool {
	for _, name := range []string{scheduledBackupManifestName, scheduledBackupManifestName + ".sealed"} {
		if scheduledBackupStoreExists(store, scheduledBackupStoreJoin(snapshot, name)) {
			return true
		}
	}
	return false
}

// scheduledBackupPartsInProgress is whether a snapshot is being written in
// the place: one that isn't whole yet, by another server's run, as this
// server's has ended.
func scheduledBackupPartsInProgress(store scheduledBackupStore, root string) bool {
	entries, err := store.List(scheduledBackupStoreJoin(root, scheduledBackupSnapshotsName))
	if err != nil {
		return true
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name, scheduledBackupIncompletePrefix) {
			return true
		}
	}
	return false
}
