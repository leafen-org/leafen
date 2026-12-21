//go:build linux && !android

package main

import (
	"os/exec"
	"path/filepath"

	"github.com/godbus/dbus/v5"

	"leafen.org/leafen/internal/app"
)

// The Linux app has no menu bar: what the Mac's app menu holds that is the
// app's own — its preferences, the update line and 트러블슈팅 — is in the tray
// icon's menu, as on Windows (tray_desktop.go).

// showMenu: Linux has no menu bar to put in the window's language; the
// spelling checked in its pages follows it (text_menu_linux.go).
func (*Background) showMenu(language string) { followSpellingLanguage(language) }

// showUpdateResult shows what the tray's "업데이트 확인" found.
func (background *Background) showUpdateResult(title, detail string) {
	dialog := background.app.Dialog.Info().SetTitle(title).SetMessage(detail)
	if window := background.window; window != nil && windowOpen(window) {
		dialog.AttachToWindow(window)
	}
	dialog.Show()
}

// updateFound says what the tray's "업데이트 확인" found: a newer version,
// which the person installs, and opens its page where they ask.
func (background *Background) updateFound(words shellWords, current string, release *app.DesktopRelease) {
	dialog := background.app.Dialog.Question().SetTitle(words.say("update.byHand")).SetMessage(current + " → " + release.Version)
	open := dialog.AddButton(words.say("update.openDownload"))
	open.OnClick(func() { _ = runningUpdater.openURL(release.NotesURL) })
	dialog.SetDefaultButton(open)
	dialog.SetCancelButton(dialog.AddButton(words.say("caption.close")))
	if window := background.window; window != nil && windowOpen(window) {
		dialog.AttachToWindow(window)
	}
	dialog.Show()
}

// redrawUpdateLine draws the tray's menu again as the update line changes.
func redrawUpdateLine() {
	if desktopBackground.app != nil {
		desktopBackground.poke()
	}
}

// showFileInFolder shows a file in the desktop's file manager, chosen in its
// folder where the file manager takes such an ask.
func showFileInFolder(path string) {
	if session, err := dbus.SessionBus(); err == nil {
		files := session.Object("org.freedesktop.FileManager1", "/org/freedesktop/FileManager1")
		if files.Call("org.freedesktop.FileManager1.ShowItems", 0, []string{"file://" + path}, "").Err == nil {
			return
		}
	}
	_ = exec.Command("xdg-open", filepath.Dir(path)).Start()
}
