package app

import "errors"

// A sealed backup that what was given doesn't open says which of its ways
// does: a backup place keeps, beside its keys, whether a recovery code, a
// password or both open them (keys.json), so a restore given a password for
// backups only a recovery code opens — the recovery code itself, say, given
// as the password — is told that this backup has no password and to give its
// recovery code, and a wrong recovery code is called a recovery code, not a
// password (2026-12-06: a server with only a recovery code, its code put in
// --password-file as the screen's command asked, was told only "the backup
// password doesn't open this backup").

// scheduledBackupOpenRefusal is a sealed backup the secret doesn't open, in
// words saying which way does; it is errScheduledBackupPassword for every
// caller that tells refusals apart.
type scheduledBackupOpenRefusal struct{ words string }

func (refusal scheduledBackupOpenRefusal) Error() string { return refusal.words }

func (scheduledBackupOpenRefusal) Unwrap() error { return errScheduledBackupPassword }

// Where a restore takes each way, as the command's flags name them.
const (
	scheduledBackupCodeGivenIn     = scheduledBackupRecoveryCodeEnv + " or --recovery-code-file"
	scheduledBackupPasswordGivenIn = scheduledBackupPasswordEnv + " or --password-file"
)

// scheduledBackupNotOpened is the refusal of a sealed backup at the root of
// the store that the secret a person gave doesn't open: what was given that
// the backup has no way for, the way it has named; a wrong recovery code
// called one.
func scheduledBackupNotOpened(store scheduledBackupStore, root string, secret scheduledBackupSecret) error {
	records, err := readScheduledBackupKeyRecords(store, scheduledBackupStoreJoin(root, scheduledBackupKeysName))
	if errors.Is(err, errBackupPlaceRead) {
		return err
	} else if err != nil {
		return errors.Join(errScheduledBackupPassword, err)
	}
	if len(records) == 0 || len(secret.Master) > 0 {
		return errScheduledBackupPassword
	}
	byCode, byPassword := false, false
	for _, record := range records {
		// An older record is a password's alone.
		byPassword = byPassword || record.Wraps == nil
		for _, wrap := range record.Wraps {
			byCode = byCode || wrap.By == scheduledBackupWrapCode
			byPassword = byPassword || wrap.By == scheduledBackupWrapPassword
		}
	}
	codeGiven, passwordGiven := secret.Code != "", secret.Password != ""
	switch {
	case passwordGiven && !codeGiven && byCode && !byPassword:
		return scheduledBackupOpenRefusal{"this backup has no password; give its recovery code in " + scheduledBackupCodeGivenIn}
	case codeGiven && !passwordGiven && byPassword && !byCode:
		return scheduledBackupOpenRefusal{"this backup has no recovery code; give its password in " + scheduledBackupPasswordGivenIn}
	case codeGiven && passwordGiven:
		return scheduledBackupOpenRefusal{"neither the recovery code nor the password given opens this backup"}
	case codeGiven:
		return scheduledBackupOpenRefusal{"the recovery code doesn't open this backup"}
	case byCode && decodedScheduledBackupCode(secret.Password):
		return scheduledBackupOpenRefusal{"the backup password doesn't open this backup; what was given as the password is a recovery code: " +
			"give it in " + scheduledBackupCodeGivenIn}
	}
	return errScheduledBackupPassword
}

// decodedScheduledBackupCode says whether text reads as a recovery code.
func decodedScheduledBackupCode(text string) bool {
	_, err := decodeScheduledBackupCode(text)
	return err == nil
}
