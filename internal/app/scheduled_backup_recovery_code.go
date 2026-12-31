package app

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A new recovery code lives once its person says they kept it. Made, it is
// only shown: the server keeps nothing of it, at the backups' place or in its
// own data, so a screen closed, read again or left, or a server that starts
// again, leaves the code there was opening every backup, and no backup opens
// with a code nobody kept. What comes with it to say so with (codeReceipt) holds the
// code sealed by this server, and the codes it was shown against: after
// another was kept meanwhile it changes nothing.
//
// A screen from before codes were kept this way says nothing when its person
// has saved one, so a code asked for without whenKept opens the backups at
// once, beside the codes there were; the next one kept takes their place.

// backupCodeOffer is a code shown and not kept yet, as its receipt holds it.
type backupCodeOffer struct {
	Kind     string `json:"kind"`
	Code     string `json:"code"`
	Replaces string `json:"replaces"`
}

const backupCodeOfferKind = "backup-code"

func createBackupRecoveryCode(event *core.RequestEvent) error {
	stored, ok, err := backupProtectionRoutesAllowed(event)
	if !ok {
		return err
	}
	input := administratorBackupRecoveryCodeInput{}
	if err := event.BindBody(&input); err != nil && !errors.Is(err, io.EOF) {
		return apiError(event, http.StatusBadRequest, errorCodeScheduledBackupInputInvalid, "The recovery code asked for is not valid.")
	}
	if backupKeyOpened(stored) {
		return backupProtectionError(event, errScheduledBackupPlaceOpened)
	}
	code, _, err := newScheduledBackupCode()
	if err != nil {
		return backupProtectionError(event, err)
	}
	if input.WhenKept {
		administratorRequestChangedNothing(event)
	} else {
		if err := changeBackupProtection(event.Request.Context(), event.App,
			backupProtectionChange{By: scheduledBackupWrapCode, Given: code, Beside: true}); err != nil {
			return backupProtectionError(event, err)
		}
		notifyScheduledBackupRunner(event.App)
	}
	saved, err := loadScheduledBackup(event.App)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeAdministratorReadFailed, "Couldn't read the backup schedule.", err)
	}
	receipt, err := encryptAdministratorSetting(event.App, cipherScheduledBackup,
		string(mustJSON(backupCodeOffer{backupCodeOfferKind, code, backupCodesHeld(saved)})))
	if err != nil {
		return backupProtectionError(event, err)
	}
	return event.JSON(http.StatusOK, administratorBackupRecoveryCode{Code: code, CodeReceipt: receipt,
		Schedule: projectScheduledBackupWithRestore(event.App, saved)})
}

// keepBackupRecoveryCode is a person saying they kept the code shown: from
// here it opens the backups, and the ones before it no longer do.
func keepBackupRecoveryCode(event *core.RequestEvent) error {
	stored, ok, err := backupProtectionRoutesAllowed(event)
	if !ok {
		return err
	}
	input, offer := administratorBackupRecoveryCodeKeepInput{}, backupCodeOffer{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeScheduledBackupInputInvalid, "The recovery code kept is not valid.")
	}
	if input.CodeReceipt == "" {
		return refuseMissingInput(event, errorCodeScheduledBackupInputInvalid, "codeReceipt", "what POST /admin/backups/protection/code answered as codeReceipt.")
	}
	opened, err := decryptAdministratorSetting(event.App, input.CodeReceipt)
	if err != nil || json.Unmarshal([]byte(opened), &offer) != nil || offer.Kind != backupCodeOfferKind {
		return apiError(event, http.StatusBadRequest, errorCodeScheduledBackupInputInvalid,
			"That isn't what this server answered with a recovery code. Make another.")
	}
	// Said again after an answer that was lost, it is kept already; a stop
	// before the place let the old one go is finished here.
	if backupCodeAlone(event.App, stored, offer.Code) {
		administratorRequestChangedNothing(event)
		askingNoOne(event)
		settleBackupKeyRecord(event.Request.Context(), event.App)
		return answerSchedule(event)
	}
	if offer.Replaces != backupCodesHeld(stored) {
		return backupProtectionError(event, errBackupCodeSuperseded)
	}
	// A key's call that takes a code away asks its person
	// (user_key_acting_ask.go); the first one takes none.
	if offer.Replaces == "" {
		if held, err := askingNoOne(event); held {
			return err
		}
	} else if asked, err := askBeforeActing(event); asked {
		return err
	}
	if err := keepBackupCode(event, offer.Code, offer.Replaces); err != nil {
		return backupProtectionError(event, err)
	}
	return answerSchedule(event)
}

// keepBackupCode has a code its person kept open the backups in place of the
// ones it was shown against.
func keepBackupCode(event *core.RequestEvent, code, replaces string) error {
	if err := changeBackupProtection(event.Request.Context(), event.App,
		backupProtectionChange{By: scheduledBackupWrapCode, Given: code, Replaces: &replaces}); err != nil {
		return err
	}
	notifyScheduledBackupRunner(event.App)
	return nil
}

// backupCodeAlone is whether the code is the one that opens the backups now.
func backupCodeAlone(app core.App, stored storedScheduledBackup, code string) bool {
	secret, err := scheduledBackupSecretOf(app, stored)
	if err != nil || secret.Record == nil {
		return false
	}
	codes, opens := 0, false
	for _, wrap := range secret.Record.Wraps {
		if wrap.By == scheduledBackupWrapCode {
			codes++
			_, err := wrap.unwrap(secret.Record.ID, code)
			opens = opens || err == nil
		}
	}
	return codes == 1 && opens
}

// answerBackupPlaceKeptOld answers a change the backups' place didn't take,
// by the codes and with the reason a place that can't be read answers with
// (answerBackupsUnread).
func answerBackupPlaceKeptOld(event *core.RequestEvent, err error) error {
	code, message := snapshotListErrorCode(err), "The backup place didn't take the change, so what opened the backups before still does"
	if errors.Is(err, errBackupKeysDamaged) {
		code, message = errorCodeScheduledBackupSnapshotUnavailable, "The keys kept with the backups are damaged, so nothing was changed"
	}
	// dropped read: words only; unread, the reason goes with no secret looked for in it, as none was read
	stored, _ := loadScheduledBackup(event.App)
	reason := backupFailureReason(err, scheduledBackupSecrets(event.App, stored)...)
	apiErrorBecause(event, reason, backupFailureCause(err))
	if reason != "" {
		message += ": " + reason
	}
	if diskFull(err) {
		// The place's disk, which isn't the one the server's own data is short of.
		err = errors.New(err.Error())
	}
	return apiErrorFrom(event, http.StatusServiceUnavailable, code, message+".", err)
}

// backupCodeMadeAt is when the recovery code that opens the backups was made,
// "" where it can't be told. One made before its record said so is the last
// the server's audit log has a line of, unless backups were opened with
// another server's since.
func backupCodeMadeAt(app core.App, stored storedScheduledBackup) string {
	if stored.SetByEnvironment {
		return ""
	}
	made, salt := int64(0), ""
	for _, wrap := range backupKeyWraps(stored) {
		if wrap.By == scheduledBackupWrapCode {
			made, salt = wrap.MadeAt, wrap.Salt
		}
	}
	if salt != "" && made == 0 {
		// Read once for each code: the schedule is read again and again.
		made = app.Store().GetOrSet("leafen.backupCodeMadeAt."+salt, func() any { return auditedBackupCodeMadeAt(app) }).(int64)
	}
	if made <= 0 {
		return ""
	}
	return time.UnixMilli(made).UTC().Format(time.RFC3339)
}

func auditedBackupCodeMadeAt(app core.App) int64 {
	last := struct {
		Change string `db:"to_value"`
		At     int64  `db:"created_at"`
	}{}
	const protection = "/admin/backups/protection/"
	// dropped read: words only; unread, the screen says there is a code and not when it was made
	if err := app.DB().NewQuery(`SELECT [[to_value]], [[created_at]] FROM {{leafen_server_settings_audit_events}}
		WHERE [[field]] = {:field} AND [[to_value]] IN ({:code}, {:open}) ORDER BY [[created_at]] DESC, [[id]] DESC LIMIT 1`).
		Bind(dbx.Params{"field": serverAuditAdministratorChange, "code": "POST " + protection + "code", "open": "POST " + protection + "open"}).
		One(&last); err != nil || last.Change != "POST "+protection+"code" {
		return 0
	}
	return last.At
}
