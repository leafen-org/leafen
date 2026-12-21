package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// backupOpening is what a place holds that a code or a password is given
// for: the keys this server opens there already (held), whether none of them
// opens anything there (foreign: another server's backups alone), and the
// key another server's replica there is sealed with.
type backupOpening struct {
	held          []*scheduledBackupKey
	foreign       bool
	othersReplica string
}

// backupOpeningAt reads it at a place, for what this server opens with now.
func backupOpeningAt(app core.App, store scheduledBackupStore, current scheduledBackupSecret) (backupOpening, error) {
	opening := backupOpening{}
	records, err := readScheduledBackupKeyRecords(store, scheduledBackupStoreJoin(scheduledBackupRootName, scheduledBackupKeysName))
	if err != nil {
		return opening, err
	}
	if opening.held, err = scheduledBackupKeysIn(store, scheduledBackupRootName, current); err != nil {
		return opening, err
	}
	opening.foreign = len(records) > 0 && len(opening.held) == 0
	owner, err := readReplicaOwner(store)
	if err != nil {
		return opening, err
	}
	if owner != nil && owner.KeyID != "" {
		holder, err := loadReplicaHolder(app.DataDir())
		if err != nil {
			return opening, err
		}
		if holder.Holder != owner.Holder {
			opening.othersReplica = owner.KeyID
		}
	}
	return opening, nil
}
