package app

import (
	"errors"
	"io/fs"
	"sort"
	"strings"
	"time"
)

// pruneScheduledBackups keeps the newest `keep` whole snapshots of this
// server's (scheduled_backup_writer.go), clears the parts runs left when
// they stopped, and removes the contents no snapshot in the place names. It
// answers how many of this server's snapshots stay.
func pruneScheduledBackups(store scheduledBackupStore, root string, keep int, key *scheduledBackupKey, ownership scheduledBackupOwnership, now time.Time) (int, error) {
	snapshotsRoot := scheduledBackupStoreJoin(root, scheduledBackupSnapshotsName)
	all, err := wholeScheduledBackupSnapshots(store, root, now)
	if err != nil {
		return 0, err
	}
	own, others := scheduledBackupSnapshotsOf(store, root, all, ownership, true)
	removed := map[string]bool{}
	for len(own) > keep {
		if err := store.RemoveAll(scheduledBackupStoreJoin(snapshotsRoot, own[0])); err != nil {
			return 0, err
		}
		removed[own[0]] = true
		own = own[1:]
	}
	kept := len(own)
	whole := []string{}
	for _, name := range all {
		if !removed[name] {
			whole = append(whole, name)
		}
	}
	// Another server's run may be copying contents its snapshot doesn't
	// name yet: while another server writes here, a content that no
	// snapshot names goes only once it is a day old.
	writing := others > 0 || scheduledBackupPartsInProgress(store, root)
	if err := scheduledBackupContents.prune(func(remove func(name string, remove func() error) error) error {
		return pruneScheduledBackupContents(store, root, whole, writing, key, now, remove)
	}); err != nil {
		return 0, err
	}
	return kept, nil
}

// pruneScheduledBackupContents removes the contents that neither a whole
// snapshot nor the continuous replica names, each through remove, which
// keeps one the replica is adding (scheduledBackupContents).
func pruneScheduledBackupContents(store scheduledBackupStore, root string, whole []string, writing bool, key *scheduledBackupKey, now time.Time,
	remove func(name string, remove func() error) error) error {
	snapshotsRoot := scheduledBackupStoreJoin(root, scheduledBackupSnapshotsName)
	// What the continuous replica names stays as well; a replica that
	// can't be read keeps every content.
	named, err := replicaFileNames(store, root, key)
	if err != nil {
		return nil
	}
	for _, name := range whole {
		manifest, err := readScheduledBackupManifestIn(store, scheduledBackupStoreJoin(snapshotsRoot, name), key)
		if err != nil {
			// A snapshot that can't be read, as one sealed under another
			// password, keeps every content.
			return nil
		}
		for _, file := range manifest.Files {
			if file.Blob != "" {
				named[file.Blob] = true
			} else {
				named[file.SHA256] = true
			}
		}
	}
	blobs := scheduledBackupStoreJoin(root, scheduledBackupBlobsName, "sha256")
	prefixes, err := store.List(blobs)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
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
			if sha256Pattern.MatchString(content.Name) && !named[content.Name] &&
				(!writing || (!content.Modified.IsZero() && now.Sub(content.Modified) > scheduledBackupAbandonedAge)) {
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
