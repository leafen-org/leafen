package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What finishes a restore — or its undoing, or a replica's — the server
// doesn't start again for by itself: the desktop and phone apps' own server
// (restoreRestartManual), which restores as the app starts it again. Leafen's
// settings have "지금 다시 시작" for it, in a browser as in the phone app's
// window (scheduled_backup_restore_restart.go); an agent that asked had
// nothing in the answer to go on, looked for a command, and quit the app
// itself, which macOS answered "user canceled" (2026-12-09). So the answer
// says the step for its person — that button in the settings, or quitting
// the app and opening it again — and what a browser open on Leafen meanwhile
// shows, named as their screens name them.

// The screens' names in the person's language: the restore's place in the
// settings and its button (serverConsole nav.restore, restore.restartNow),
// and what a device open meanwhile shows (syncStatusBadge restored.title,
// restored.take).
var restoreNextNames = map[string][4]string{
	accountLanguageKo: {"서버 관리 → 복원 및 옮기기", "지금 다시 시작", "서버의 데이터가 바뀌었습니다", "서버에서 다시 불러오기"},
	accountLanguageEn: {"Server admin → Restore and move", "Restart now", "The server’s data changed", "Reload from server"},
}

// scheduledBackupRestoreNext is the step left after a restore was asked, for
// whoever asked (event): "" where the server starts again by itself.
func scheduledBackupRestoreNext(event *core.RequestEvent, restart string) string {
	if restart != restoreRestartManual {
		return ""
	}
	language := accountLanguageEn
	if event.Auth != nil {
		// dropped read: words' language only; unread, the screens are named in English
		if said, err := serverTextLanguage(event.App, event.Auth.Id, event.Request); err == nil {
			language = said
		}
	}
	names, found := restoreNextNames[language]
	if !found {
		names = restoreNextNames[accountLanguageEn]
	}
	return strings.Join([]string{
		"The Leafen app runs this server inside it, so what was asked happens when the app starts the server again: don't quit or restart the app yourself.",
		"Left to do: a line to your person, in their language, carrying all that this says: “" + names[1] + "” on " + names[0] +
			" (in Leafen in their browser, or in the phone app) finishes it, or quitting the Leafen app and opening it again does;",
		"a browser or another device open on Leafen then shows “" + names[2] + "”, and “" + names[3] + "” there opens the data as it now is.",
		"Then GET /admin/backups/schedule says it is done: restorePending empty.",
	}, " ")
}
