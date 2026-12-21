//go:build windows

package main

import (
	"os/exec"

	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows"

	"leafen.org/leafen/internal/app"
)

// The Windows app has no menu bar: what the Mac's app menu holds that is
// still the app's own — its preferences, the update line and
// 트러블슈팅 — is in the tray icon's menu (tray_desktop.go).

// showMenu: Windows has no menu bar to put in the window's language.
func (*Background) showMenu(string) {}

// showFileInFolder shows a file in Explorer, chosen in its folder.
func showFileInFolder(path string) { _ = exec.Command("explorer.exe", "/select,"+path).Start() }

// showUpdateResult shows what the tray's "업데이트 확인" found in a message
// box captioned with the app's name, the words in its body, where a long
// caption would be cut.
func (*Background) showUpdateResult(title, detail string) {
	caption := appCaption()
	application.InvokeAsync(func() {
		frontMessage(caption, title+"\n\n"+detail, windows.MB_OK|windows.MB_ICONINFORMATION)
	})
}

// updateFound says what the tray's "업데이트 확인" found: a newer version
// fetching in the background, which the tray's update line counts and then
// offers to restart into, as the Mac's does (updater_switch.go). Where the
// program can't be switched — run from inside its zip, or in a folder this
// user can't change (update_system_windows.go) — it fetches nothing and says
// why, as the band does.
func (background *Background) updateFound(words shellWords, current string, release *app.DesktopRelease) {
	said := "update.downloading"
	switch runningPlace() {
	case placeInsideZip:
		said = "update.insideZip"
	case placeLocked:
		said = "update.folderLockedWindows"
	}
	background.showUpdateResult(words.say(said), current+" → "+release.Version)
}

// redrawUpdateLine draws the tray's menu again at once when a download
// moves, starts or ends (updater_switch.go), with the update line as it is
// then.
func redrawUpdateLine() {
	if desktopBackground.app != nil {
		desktopBackground.poke()
	}
}

// frontMessage shows a message box over the app's window, as that window's
// own, and gives the person's answer. One with no window of its own opened
// where Windows put it, at times behind the app's window, the app looking
// as if it had done nothing (the Windows VM, 2026-12-06).
func frontMessage(caption, message string, flags uint32) int32 {
	var owner windows.HWND
	if window := desktopBackground.window; window != nil && windowOpen(window) {
		owner = windows.HWND(hwndOf(window))
	}
	choice, _ := windows.MessageBox(owner, windows.StringToUTF16Ptr(message), windows.StringToUTF16Ptr(caption), flags|windows.MB_SETFOREGROUND)
	return choice
}

// appCaption is the app's name in the window's language, as its message
// boxes are captioned.
func appCaption() string {
	return currentWords().say("appName")
}
