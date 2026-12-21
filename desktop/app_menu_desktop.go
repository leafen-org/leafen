//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"context"
	"errors"
	"runtime"
	"strconv"

	"leafen.org/leafen/internal/app"
)

// What the menu bar and the tray ask the app's window to do
// (web/src/lib/desktopMenuCommands.ts): open the app's preferences over its
// start screen.
const openSettingsEvent = "leafen:open-settings"

// helpAddress is where "도움말과 설명서 열기" goes: the project's own pages;
// whatsNewAddress where "MacOS용 리펜 업데이트 사항 확인" goes: its releases.
const (
	helpAddress     = "https://github.com/leafen-org/leafen#readme"
	whatsNewAddress = "https://github.com/leafen-org/leafen/releases"
)

// troubleshootingItem is one of 트러블슈팅's, under 도움말 and, on Windows,
// in the tray's menu: the app's logs shown in Finder, Explorer or the file manager, and
// 콘솔 열기 — the window's page in the web inspector, its console in front.
type troubleshootingItem struct {
	label string
	do    func()
}

func troubleshootingItems(words shellWords) []troubleshootingItem {
	label := map[string]string{"darwin": "menu.help.showLogsInFinder", "windows": "menu.help.showLogsInExplorer"}[runtime.GOOS]
	if label == "" {
		label = "menu.help.showLogsInFiles"
	}
	logs := troubleshootingItem{words.say(label), func() {
		if path, err := startupLogPath(); err == nil {
			showFileInFolder(path)
		}
	}}
	console := troubleshootingItem{words.say("menu.help.openConsole"), func() {
		if window := desktopBackground.window; window != nil {
			onMain(func() { openConsole(window) })
		}
	}}
	return []troubleshootingItem{logs, console}
}

// updateLine is the app menu's update line now: none where the app doesn't
// look for updates (a store's app, a company's or the person's switch);
// else the updater's own line (menuLine): "restart" once a
// newer version is ready and "downloading" with its whole percent while one
// is on its way, else "check".
func updateLine() (string, int) {
	if runningUpdater == nil {
		return "", 0
	}
	if enabled, err := runningUpdater.Enabled(); err != nil || !enabled["enabled"] {
		return "", 0
	}
	return runningUpdater.menuLine()
}

// downloadingLabel is the update line while a new version downloads, with
// its whole percent.
func downloadingLabel(words shellWords, percent int) string {
	return words.say("menu.app.downloadingUpdate", "percent", strconv.Itoa(percent))
}

// checkForUpdates looks for a newer version now and says what it found:
// the latest here, a newer version by its
// system (updateFound), or that it couldn't tell. A list out of reach asks
// for the connection to be looked at; a list that came and didn't hold — an
// answer other than the list, a signature or a form that doesn't hold —
// says only that this answer can't be used: the connection was fine, and
// pointing at it sent the person the wrong way (the Windows VM, 2026-12-06).
func (background *Background) checkForUpdates(words shellWords) {
	current := app.ReleaseVersion()
	release, err := runningUpdater.checkNow(context.Background())
	var unreachable updateUnreachable
	switch {
	case errors.As(err, &unreachable):
		background.showUpdateResult(words.say("update.noConnection"), err.Error())
	case err != nil:
		background.showUpdateResult(words.say("update.checkFailed"), err.Error())
	case release != nil:
		background.updateFound(words, current, release)
	default:
		background.showUpdateResult(words.say("update.latest"), current)
	}
}

// openPreferences shows the app's window with its preferences open over
// its start screen (⌘, and the Windows tray's 환경설정…).
func (background *Background) openPreferences() {
	window := background.window
	if window == nil {
		return
	}
	onMain(func() {
		showAppWindow(window)
		bringAppForward()
		// Over the page shown where it is the pages', else over the start screen.
		if id, own := tabs.shownOwn(); windowHasTabs && (id == "" || !own) {
			tabs.ask(TabOpen{Address: "/", From: "app"})
			background.app.Event.Emit(openSettingsEvent, window.Name())
		} else if !tellShown(openSettingsEvent) {
			background.app.Event.Emit(openSettingsEvent, window.Name())
		}
	})
}
