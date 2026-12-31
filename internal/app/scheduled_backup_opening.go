package app

import (
	"encoding/hex"
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Opening the backups at a place with their recovery code or password: a
// server restoring another's, or one whose own key changed since. What the
// place holds is read first, and what is given is tried on that, so a place
// that can't be read is told apart from a server that couldn't save the key.

// backupOpening is what a place holds that a code or a password is given
// for: its keys' records, those of them this server opens already (held),
// whether none of them opens anything there (foreign: another server's
// backups alone), the key another server's replica there is sealed with, and
// what is wrong with the keys there where only some of them read (damage).
type backupOpening struct {
	records       []scheduledBackupKeyRecord
	held          []*scheduledBackupKey
	foreign       bool
	othersReplica string
	damage        error
}

// backupOpeningAt reads it at a place, for what this server, the replica's
// holder of that name, opens with now.
func backupOpeningAt(store scheduledBackupStore, current scheduledBackupSecret, holder string) (backupOpening, error) {
	opening := backupOpening{}
	var err error
	if opening.records, opening.damage, err = readWholeScheduledBackupKeyRecords(store,
		scheduledBackupStoreJoin(scheduledBackupRootName, scheduledBackupKeysName)); err != nil {
		return opening, err
	}
	if opening.damage != nil && len(opening.records) == 0 {
		return opening, opening.damage
	}
	if len(opening.records) == 0 {
		// No keys, for want of the whole place — a disk taken out — isn't a
		// code or a password that opens nothing there.
		if _, err := store.List(scheduledBackupRootName); err != nil {
			return opening, err
		}
	}
	if opening.held, err = scheduledBackupKeysIn(store, scheduledBackupRootName, current); err != nil && !errors.Is(err, errBackupKeysDamaged) {
		return opening, err
	}
	opening.foreign = len(opening.records) > 0 && len(opening.held) == 0
	owner, err := readReplicaOwner(store)
	if err != nil {
		return opening, err
	}
	if owner != nil && owner.KeyID != "" && owner.Holder != holder {
		opening.othersReplica = owner.KeyID
	}
	return opening, nil
}

// adoptBackupKey makes the backup key a recovery code or a password opens at
// the place this server's own, as a server restoring another's backups
// needs. The code or password is given for what doesn't open here, so a key
// the server holds already is passed over — a server that wraps its own key
// with the same password as the backups it restores would otherwise take
// its own key again, and open nothing — and of the rest the replica's key
// comes first, then the newest; a key a password alone made keeps that
// password instead. Another server's replica this server reads already isn't
// given up for a key it doesn't need. A key opened at another server's place
// (opened), or another server's replica key, is marked so: the server reads
// and restores with it but writes and prunes nothing there until a person
// chooses it does (2026-11-07: opening a lost server's backups and not
// restoring had this server's backups pruning the lost one's).
func adoptBackupKey(app core.App, given string, opening backupOpening) error {
	backupProtectionMu.Lock()
	defer backupProtectionMu.Unlock()
	records := opening.records
	holds := map[string]bool{}
	for _, key := range opening.held {
		holds[key.id] = true
	}
	secret := scheduledBackupSecret{Code: given, Password: given}
	// One that opens only what this server reads already changes nothing.
	opensHeld := false
	for _, record := range records {
		if !holds[record.ID] {
			continue
		}
		if key, _ := openScheduledBackupRecord(record, secret); key != nil {
			opensHeld = true
			break
		}
	}
	keepsReplica := opening.othersReplica != "" && holds[opening.othersReplica]
	order := []scheduledBackupKeyRecord{}
	for at := len(records) - 1; at >= 0; at-- {
		if holds[records[at].ID] {
			continue
		}
		if records[at].ID == opening.othersReplica {
			order = append([]scheduledBackupKeyRecord{records[at]}, order...)
		} else {
			order = append(order, records[at])
		}
	}
	for _, record := range order {
		key, master := openScheduledBackupRecord(record, secret)
		if key == nil {
			continue
		}
		if keepsReplica {
			return nil
		}
		if master == nil {
			cipher, err := encryptAdministratorSetting(app, cipherScheduledBackup, given)
			if err != nil {
				return err
			}
			_, err = app.DB().NewQuery(`UPDATE {{leafen_scheduled_backups}} SET [[password_cipher]] = {:cipher},
				[[revision]] = [[revision]] + 1 WHERE [[id]] = 'default'`).Bind(dbx.Params{"cipher": cipher}).Execute()
			return err
		}
		masterCipher, err := encryptAdministratorSetting(app, cipherScheduledBackup, hex.EncodeToString(master))
		if err != nil {
			return err
		}
		opened := opening.foreign || record.ID == opening.othersReplica
		_, err = app.DB().NewQuery(`UPDATE {{leafen_scheduled_backups}} SET [[backup_master_cipher]] = {:master},
			[[backup_key_record]] = {:record}, [[revision]] = [[revision]] + 1 WHERE [[id]] = 'default'`).Bind(dbx.Params{
			"master": masterCipher, "record": string(mustJSON(storedBackupKeyRecord{record, opened})),
		}).Execute()
		return err
	}
	if opensHeld {
		return nil
	}
	return errBackupOpenerWrong
}

// openBackupsWith opens the backups at the place with a recovery code or a
// password a person gives.
func openBackupsWith(event *core.RequestEvent) error {
	stored, ok, err := backupProtectionRoutesAllowed(event)
	if !ok {
		return err
	}
	input := administratorBackupOpenInput{}
	if err := event.BindBody(&input); err != nil || input.Secret == "" || len(input.Secret) > maxScheduledBackupPasswordLength {
		return apiError(event, http.StatusBadRequest, errorCodeScheduledBackupInputInvalid, "Give the backups' recovery code or password.")
	}
	if !stored.targetSet() {
		return apiError(event, http.StatusConflict, errorCodeScheduledBackupInputInvalid, "Choose where backups go first.")
	}
	// Backups this server couldn't open before are another server's.
	current, err := scheduledBackupSecretOf(event.App, stored)
	if err != nil {
		return backupProtectionError(event, err)
	}
	holder, err := loadReplicaHolder(event.App.DataDir())
	if err != nil {
		return backupProtectionError(event, err)
	}
	store, err := openScheduledBackupStore(event.Request.Context(), event.App, stored)
	if err != nil {
		return answerBackupsUnread(event, stored, err)
	}
	defer closeScheduledBackupStore(store)
	opening, err := backupOpeningAt(restoreBackupStore(event.App, stored, store), current, holder.Holder)
	if err != nil {
		return answerBackupsUnread(event, stored, err)
	}
	err = adoptBackupKey(event.App, strings.TrimSpace(input.Secret), opening)
	if errors.Is(err, errBackupOpenerWrong) {
		// A password with spaces at its ends is tried as given.
		err = adoptBackupKey(event.App, input.Secret, opening)
	}
	if errors.Is(err, errBackupOpenerWrong) && opening.damage != nil {
		// Its key may be one of those that don't read.
		return answerBackupsUnread(event, stored, opening.damage)
	}
	if err != nil {
		return backupProtectionError(event, err)
	}
	notifyScheduledBackupRunner(event.App)
	return answerSchedule(event)
}

// answerBackupsUnread answers backups whose keys their place didn't give, or
// gave as no keys Leafen wrote: its own failure to be read, by the codes a
// restore from there answers with (restoreUnopened), and why, as nothing was
// to be saved yet.
func answerBackupsUnread(event *core.RequestEvent, stored storedScheduledBackup, err error) error {
	code, status, message := restoreUnopened(err), http.StatusServiceUnavailable, "Couldn't read the backups"
	switch code {
	case "":
		code = snapshotListErrorCode(err)
	case errorCodeScheduledBackupSnapshotUnavailable:
		status, message = http.StatusUnprocessableEntity, "The keys kept with the backups are damaged, so no recovery code or password opens them"
	}
	reason := backupFailureReason(err, scheduledBackupSecrets(event.App, stored)...)
	apiErrorBecause(event, reason, backupFailureCause(err))
	if reason != "" {
		message += ": " + reason
	}
	return apiErrorFrom(event, status, code, message+".", err)
}
