package app

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/delivery"
)

// When scheduled backups keep failing: from the second failure in a row the
// server's administrators hear of it by mail, when the server sends mail, at
// most once a day while it goes on, and see a band at the top of the app
// until a backup succeeds again. Their open screens hear of both as they
// happen (server_settings_follow.go), rather than at their next read.

const (
	scheduledBackupAlertFailures = 2
	scheduledBackupAlertEvery    = 24 * time.Hour
)

// recordScheduledBackupFailure counts a failed run and, from the second in
// a row, mails the administrators once a day while it goes on.
func recordScheduledBackupFailure(app core.App, code string, now time.Time) error {
	return recordScheduledBackupRunFailure(app, administratorBackupProgress{ErrorCode: code}, now)
}

// recordScheduledBackupRunFailure is recordScheduledBackupFailure for a run
// as it ended, whose mail says why in the place's words and the common cause
// of that answer (backup_failure_reason.go).
func recordScheduledBackupRunFailure(app core.App, run administratorBackupProgress, now time.Time) error {
	if _, err := app.DB().NewQuery(`UPDATE {{leafen_scheduled_backups}} SET [[failure_count]] = [[failure_count]] + 1
		WHERE [[id]] = 'default'`).Execute(); err != nil {
		return err
	}
	var failures, alertedAt int64
	if err := app.DB().NewQuery(`SELECT [[failure_count]], [[alerted_at]] FROM {{leafen_scheduled_backups}} WHERE [[id]] = 'default'`).
		Row(&failures, &alertedAt); err != nil {
		return err
	}
	noteServerSettingsChangedSoon(app)
	if failures < scheduledBackupAlertFailures || (alertedAt > 0 && now.Sub(time.UnixMilli(alertedAt)) < scheduledBackupAlertEvery) {
		return nil
	}
	settings, err := loadAdministratorSettings(app)
	if err != nil || !notificationEmailConfigured(settings) {
		return err
	}
	if _, err := app.DB().NewQuery(`UPDATE {{leafen_scheduled_backups}} SET [[alerted_at]] = {:now} WHERE [[id]] = 'default'`).
		Bind(dbx.Params{"now": now.UnixMilli()}).Execute(); err != nil {
		return err
	}
	return mailServerAdministrators(app, settings, "scheduled-backup-alert-failed", func(recipient, language string) []byte {
		return buildScheduledBackupRunAlert(settings, recipient, language, run, failures)
	})
}

// mailServerAdministrators mails each of the server's administrators, in
// their language, with the server's mail settings.
func mailServerAdministrators(app core.App, settings storedAdministratorSettings, failure string, build func(recipient, language string) []byte) error {
	password, err := decryptAdministratorSetting(app, settings.SMTPPasswordCipher)
	if err != nil {
		return err
	}
	administrators := []string{}
	if err := app.DB().NewQuery(`SELECT [[user_id]] FROM {{leafen_administrators}} ORDER BY [[user_id]]`).Column(&administrators); err != nil {
		return err
	}
	failed := []error{}
	for _, id := range administrators {
		user, err := app.FindRecordById("users", id)
		if storageFailure(err) {
			failed = append(failed, err)
			continue
		}
		if err != nil || strings.TrimSpace(user.Email()) == "" {
			continue
		}
		language, err := serverTextLanguage(app, id, nil)
		if err != nil {
			language = ""
		}
		recipient := strings.TrimSpace(user.Email())
		if outcome, err := sendConfiguredSMTP(settings, password, recipient, build(recipient, language)); outcome != smtpDeliveryAccepted {
			logNotificationEmailFailure(app, failure, err)
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

// clearScheduledBackupFailures ends the count once a backup succeeds, and
// tells the screens that say it.
func clearScheduledBackupFailures(app core.App) error {
	cleared, err := app.DB().NewQuery(`UPDATE {{leafen_scheduled_backups}} SET [[failure_count]] = 0, [[alerted_at]] = 0
		WHERE [[id]] = 'default' AND ([[failure_count]] != 0 OR [[alerted_at]] != 0)`).Execute()
	if err != nil {
		return err
	}
	if count, err := cleared.RowsAffected(); err == nil && count > 0 {
		noteServerSettingsChangedSoon(app)
	}
	return nil
}

// buildScheduledBackupAlert writes the mail in the administrator's language.
func buildScheduledBackupAlert(settings storedAdministratorSettings, recipient, language, code string, failures int64) []byte {
	return buildScheduledBackupRunAlert(settings, recipient, language, administratorBackupProgress{ErrorCode: code}, failures)
}

// buildScheduledBackupRunAlert is the mail of a run as it ended: why, what
// the place answered and that answer's common cause, as the screen says them.
func buildScheduledBackupRunAlert(settings storedAdministratorSettings, recipient, language string, run administratorBackupProgress, failures int64) []byte {
	count := strconv.FormatInt(failures, 10)
	korean := language == accountLanguageKo
	var subject string
	var body strings.Builder
	if korean {
		subject = "리펜 정기 백업이 계속 실패하고 있습니다"
		body.WriteString("리펜 정기 백업이 " + count + "번 연속 실패했습니다(" + scheduledBackupAlertReason(run.ErrorCode, true) + ").\r\n")
	} else {
		subject = "Leafen’s scheduled backups keep failing"
		body.WriteString("Leafen’s scheduled backup failed " + count + " times in a row (" + scheduledBackupAlertReason(run.ErrorCode, false) + ").\r\n")
	}
	if cause := backupFailureCauseSay(run.ErrorCause, korean); cause != "" {
		body.WriteString(cause + "\r\n")
	}
	if run.ErrorReason != "" {
		details := "Details: "
		if korean {
			details = "자세히: "
		}
		body.WriteString(details + run.ErrorReason + "\r\n")
	}
	if korean {
		body.WriteString("서버 관리 → 백업에서 백업 위치를 확인해 주세요. 백업이 다시 되면 이 알림은 멈춥니다.\r\n")
	} else {
		body.WriteString("Check the backup location in Server admin → Backups. These mails stop once a backup succeeds.\r\n")
	}
	if origin := othersLinkOrigin(); origin != "" {
		body.WriteString("\r\n" + origin + "\r\n")
	}
	return serverAdministratorMail(settings, recipient, subject, body.String())
}

// serverAdministratorMail is a mail from the server to its administrators,
// as plain text and as Leafen's mail page (delivery.WriteMail).
func serverAdministratorMail(settings storedAdministratorSettings, recipient, subject, body string) []byte {
	return writeLeafenMail(settings, recipient, delivery.Mail{
		Subject: subject, Language: delivery.MailLanguageOf(subject), Plain: body, Origin: othersLinkOrigin(),
	})
}

// scheduledBackupAlertReason says why the last run failed, as the settings
// screen does.
func scheduledBackupAlertReason(code string, korean bool) string {
	reasons := map[string][2]string{
		errorCodeBackupStoredFilesAway: {"files Leafen keeps are missing from its data folder: is the disk they are on connected?",
			"리펜이 보관하는 파일이 데이터 폴더에 없음 — 파일이 있는 디스크가 연결되어 있는지 확인 필요"},
		errorCodeScheduledBackupFolderUnavailable:  {"the backup location can’t be reached", "백업 위치에 연결할 수 없음"},
		errorCodeScheduledBackupNoSpace:            {"no space left there", "공간이 부족함"},
		errorCodeScheduledBackupWebDAVUnauthorized: {"the WebDAV server refused access", "WebDAV 서버가 접근을 거부함"},
		errorCodeScheduledBackupS3Unauthorized:     {"the storage refused access", "저장소가 접근을 거부함"},
		errorCodeScheduledBackupPlaceMissing:       {"the backup location isn’t there", "백업 위치가 없음"},
		errorCodeScheduledBackupPlaceMoved:         {"the backup location’s address sends elsewhere", "백업 위치의 주소가 다른 곳으로 넘겨 보냄"},
		errorCodeScheduledBackupPlaceUnreachable:   {"the backup location doesn’t answer", "백업 위치가 응답하지 않음"},
	}
	reason, ok := reasons[code]
	if !ok {
		reason = [2]string{"the backup couldn’t be written", "백업을 저장하지 못함"}
	}
	if korean {
		return reason[1]
	}
	return reason[0]
}

// replicationAlertLead is the replication mail's opening: that changes stopped
// reaching the replica, and why as the band at the top of the app says it
// (serverConsole replication.*) — the replica not in its place, another
// server's there — or else as the backup mail says the place's answer. A
// replica only behind, with nothing failing, needs no more than the opening,
// as the band's line says only that (2026-12-06: the mail said "the backup
// couldn't be written" where the band said the replica wasn't there).
func replicationAlertLead(code string, korean bool) string {
	opening := [2]string{"Leafen’s changes haven’t reached the replica for over a minute", "리펜의 변경이 1분 넘게 복제본에 반영되지 않고 있습니다"}
	bands := map[string][2]string{
		errorCodeReplicaUnavailable: {"This server’s replica isn’t showing at the backup location. Replication goes on automatically once the location " +
			"comes back as it was; if it was emptied or changed, turn replication off and on to start a new one.",
			"백업 위치에서 이 서버의 복제본이 보이지 않습니다. 위치가 그대로 돌아오면 자동으로 다시 복제합니다. 위치가 비었거나 바뀌었다면 복제를 껐다 켜서 새로 시작하세요."},
		errorCodeReplicaOwnedElsewhere: {"Another server’s replica is at this location. Restore from it in Restore and move, or choose another location.",
			"이 위치에는 다른 서버의 복제본이 있습니다. 복원 및 옮기기에서 그것으로 복원하거나 다른 위치를 선택하세요."},
		errorCodeReplicaServerDiskFull: {"This server’s own disk has no room to ready the changes for sending. Make room on it, and the changes that waited go by themselves.",
			"이 서버의 디스크에 공간이 없어 변경을 보낼 준비를 하지 못합니다. 공간을 비우면 밀린 변경이 자동으로 갑니다."},
	}
	say := func(pair [2]string) string {
		if korean {
			return pair[1]
		}
		return pair[0]
	}
	band, ok := bands[code]
	switch {
	case ok:
		return say(opening) + ".\r\n" + say(band) + "\r\n"
	case code == "":
		return say(opening) + ".\r\n"
	case korean:
		return say(opening) + "(" + scheduledBackupAlertReason(code, true) + ").\r\n"
	}
	return say(opening) + " (" + scheduledBackupAlertReason(code, false) + ").\r\n"
}
