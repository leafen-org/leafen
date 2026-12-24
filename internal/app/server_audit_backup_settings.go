package app

import (
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// recordScheduledBackupSettingsAudit keeps, in the server audit log's
// settings changes, what a save of the backup schedule changed (before →
// after): backups turned on or off, the kind of place they go to and how
// often and how many are kept. A place's address or credentials and the
// backups' password are never written: the place by its kind, the password
// by whether there is one. The schedule is already saved, so a line that
// can't be written is reported to the server's log and the save stands. A
// save of the values already there changes nothing and keeps no line.
func recordScheduledBackupSettingsAudit(event *core.RequestEvent, before, after storedScheduledBackup) {
	actor, _ := authenticatedUser(event)
	if actor == nil {
		return
	}
	if scheduledBackupSaveChangedNothing(before, after) {
		administratorRequestChangedNothing(event)
		return
	}
	on := strconv.FormatBool
	schedule := func(backup storedScheduledBackup) string {
		return strconv.Itoa(backup.IntervalHours) + "h · " + strconv.Itoa(backup.Keep)
	}
	moved := before.Target != after.Target || before.Folder != after.Folder || before.WebDAVURL != after.WebDAVURL ||
		before.S3Endpoint != after.S3Endpoint || before.S3Bucket != after.S3Bucket || before.S3Prefix != after.S3Prefix
	at := time.Now().UnixMilli()
	for _, change := range []struct {
		field, from, to string
		changed         bool
	}{
		{"backups", on(before.Enabled), on(after.Enabled), before.Enabled != after.Enabled},
		{"backup_place", before.Target, after.Target, moved},
		{"backup_schedule", schedule(before), schedule(after), schedule(before) != schedule(after)},
		{"backup_password", on(before.PasswordCipher != ""), on(after.PasswordCipher != ""), before.PasswordCipher != after.PasswordCipher},
	} {
		if !change.changed {
			continue
		}
		if _, err := event.App.DB().Insert("leafen_server_settings_audit_events", dbx.Params{
			"id": core.GenerateDefaultRandomId(), "actor_id": actor.Id, "revision": after.Revision, "field": change.field,
			"from_value": change.from, "to_value": change.to, "details": serverAuditThrough(event.App), "created_at": at,
		}).Execute(); err != nil {
			event.App.Logger().Warn("backup schedule change not kept in the audit log", "field", change.field, "error", err)
		} else {
			keptOwnAuditLine(event)
		}
	}
}

// scheduledBackupSaveChangedNothing is whether a save left every value it
// writes as it was: on or off, the place and its sign-in, how often and how
// many, the password and the key it wraps. A secret given again is sealed
// anew, so it reads as changed.
func scheduledBackupSaveChangedNothing(before, after storedScheduledBackup) bool {
	return before.Enabled == after.Enabled && before.Target == after.Target && before.Folder == after.Folder &&
		before.WebDAVURL == after.WebDAVURL && before.WebDAVUsername == after.WebDAVUsername &&
		before.WebDAVPassword == after.WebDAVPassword && before.S3Endpoint == after.S3Endpoint &&
		before.S3Region == after.S3Region && before.S3Bucket == after.S3Bucket && before.S3Prefix == after.S3Prefix &&
		before.S3AccessKey == after.S3AccessKey && before.S3Secret == after.S3Secret && before.S3PathStyle == after.S3PathStyle &&
		before.IntervalHours == after.IntervalHours && before.Keep == after.Keep && before.PasswordCipher == after.PasswordCipher &&
		before.MasterCipher == after.MasterCipher && before.KeyRecord == after.KeyRecord
}
