//go:build (darwin && !ios) || windows || (linux && !android)

package main

import (
	"fmt"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// trayWanted is what the menu bar's or tray's icon is there for: this
// computer serving, or command search (shown on a Mac while command search
// and its menu bar switch are on, always on Windows, where it is the way
// back to an app kept in the background).
type trayWanted struct {
	serving, commandSearch, menuBarIcon bool
	// Windows' 시작 설정, as the settings are.
	openAtLogin, keepRunning bool
	label, language, key     string
	// The system gave the command search's key to another app: its line
	// names no key, and 명령어 검색 단축키 변경 is beside it.
	keyRefused bool
}

// showTray puts the app's item in the menu bar or tray, or takes it away;
// it runs on the app's main thread. Its press and its menu, in the
// window's language: what the app is doing while it serves, 리펜 열기, the
// command search's 명령어 검색 토글 and 명령어 검색 단축키 변경, on a Mac 메뉴
// 모음에 리펜 표시, on Windows 환경설정…, the update line, 시작 설정 ▸ and
// 트러블슈팅 ▸, and 리펜 종료.
func (background *Background) showTray(wanted trayWanted) {
	show := wanted.serving || (wanted.commandSearch && wanted.menuBarIcon) || runtime.GOOS != "darwin"
	if !show {
		if background.tray != nil {
			background.tray.Destroy()
			background.tray, background.status, background.trayKey = nil, nil, ""
		}
		return
	}
	// One icon, its menu made anew when what it lists changes.
	key := fmt.Sprint(wanted.serving, wanted.commandSearch, wanted.menuBarIcon, wanted.language, wanted.key, wanted.keyRefused)
	if runtime.GOOS != "darwin" {
		update, percent := updateLine()
		key += fmt.Sprint(wanted.openAtLogin, wanted.keepRunning, update, percent)
	}
	if background.tray != nil && background.trayKey == key {
		if background.status != nil {
			background.status.SetLabel(wanted.label)
		}
		return
	}
	if background.tray == nil {
		// New puts the item in the menu bar or tray at once while the app
		// runs (Wails beta.27 to 3.1.0 runs it there). Running it again made a second,
		// empty item, and Destroy then took that one away and left the icon:
		// turned off, the icon stayed, and each time it was put back there
		// was one more.
		tray := background.app.SystemTray.New()
		if runtime.GOOS == "darwin" {
			// The icon's size, which Wails' own SetTemplateIcon does not keep.
			if !setMenuBarIcon(trayMenuBar) {
				tray.SetTemplateIcon(trayMenuBar)
			}
		} else {
			setTaskbarIcon(background.app, tray)
		}
		tray.SetTooltip("Leafen")
		background.tray = tray
	}
	background.tray.SetMenu(background.trayMenu(wanted))
	background.tray.OnClick(background.trayPress(wanted))
	background.trayKey = key
}

// trayPress is what pressing the icon does: the command search while that
// is on; else, on Windows, the app's window back, and on a Mac the menu —
// the icon there is up only to say the computer serves.
// On Windows the icon is the way back to an app kept in the background, so
// with its window not open the press brings it back first, as the Dock icon
// does on a Mac: kept running with command search on — both so from the
// start — the press showed only the search's small window, and the app's
// own seemed gone (2026-12-02).
// No handler leaves the press to the menu (Wails opens it then); the icon's
// right press opens the menu either way.
func (background *Background) trayPress(wanted trayWanted) func() {
	switch {
	case wanted.commandSearch && runtime.GOOS != "darwin":
		return func() {
			if !appWindowOpen() {
				background.Open()
				return
			}
			commandSearchPressed(true)
		}
	case wanted.commandSearch:
		return func() { commandSearchPressed(true) }
	case runtime.GOOS != "darwin":
		return background.Open
	}
	return nil
}

// appWindowOpen says whether the app's window is open, shown or minimized,
// rather than hidden in the background.
func appWindowOpen() bool {
	window := desktopBackground.window
	return window != nil && application.InvokeSyncWithResult(func() bool { return windowOpen(window) })
}

// trayMenu is the icon's menu for what it is there for: 리펜 열기 brings
// the app's window back.
func (background *Background) trayMenu(wanted trayWanted) *application.Menu {
	language := wordsFor(wanted.language)
	words := trayWords(language)
	menu := application.NewMenu()
	background.status = nil
	if wanted.serving {
		background.status = menu.Add(wanted.label).SetEnabled(false)
		menu.AddSeparator()
	}
	menu.Add(words.open).OnClick(func(*application.Context) { background.Open() })
	menu.AddSeparator()
	if wanted.commandSearch {
		toggle := menu.Add(words.toggle).OnClick(func(*application.Context) { commandSearchPressed(true) })
		// A key another app holds does nothing here: the line names none.
		if key, ok := parseHotKey(wanted.key); ok && !wanted.keyRefused {
			toggle.SetAccelerator(key.accelerator())
		}
		menu.Add(words.changeKey).OnClick(func(*application.Context) { openCommandSearchSettings() })
		menu.AddSeparator()
		// The icon also stays while the computer serves, the setting off.
		if runtime.GOOS == "darwin" {
			menu.AddCheckbox(words.menuBar, wanted.menuBarIcon).OnClick(func(*application.Context) {
				background.change(func(settings *backgroundSettings) { settings.MenuBarIcon = !wanted.menuBarIcon })
			})
		}
	}
	if runtime.GOOS != "darwin" {
		// What the Mac's app menu holds: the app's preferences and its update line.
		menu.Add(language.say("menu.app.preferences")).OnClick(func(*application.Context) { background.openPreferences() })
		switch update, percent := updateLine(); update {
		case "downloading":
			menu.Add(downloadingLabel(language, percent)).SetEnabled(false)
		case "restart":
			menu.Add(language.say("menu.app.restartToUpdate")).OnClick(func(*application.Context) {
				go func() { _ = runningUpdater.RestartNow() }()
			})
		case "check":
			menu.Add(language.say("menu.app.checkForUpdates")).OnClick(func(*application.Context) {
				go background.checkForUpdates(language)
			})
		}
		menu.AddSeparator()
		background.launchMenu(menu.AddSubmenu(words.launch), wanted, words)
		menu.AddSeparator()
		// The tray carries the help menu's 트러블슈팅, the same items.
		troubleshooting := menu.AddSubmenu(words.troubleshooting)
		for _, item := range troubleshootingItems(language) {
			troubleshooting.Add(item.label).OnClick(func(*application.Context) { item.do() })
		}
		menu.AddSeparator()
	}
	menu.Add(words.quit).OnClick(func(*application.Context) { background.app.Quit() })
	return menu
}

// launchMenu is Windows' 시작 설정: 로그인 시 리펜
// 열기 and 빠른 검색 활성화, then 백그라운드에서 계속 실행 or 즉시 표시 —
// whether closing the last window hides it or ends the app.
func (background *Background) launchMenu(launch *application.Menu, wanted trayWanted, words trayMenuWords) {
	launch.AddCheckbox(words.openAtLogin, wanted.openAtLogin).OnClick(func(*application.Context) {
		background.change(func(settings *backgroundSettings) { settings.OpenAtLogin = !wanted.openAtLogin })
	})
	launch.AddCheckbox(words.quickSearch, wanted.commandSearch).OnClick(func(*application.Context) {
		background.change(func(settings *backgroundSettings) { settings.CommandSearch = !wanted.commandSearch })
	})
	launch.AddSeparator()
	launch.AddRadio(words.keepInBackground, wanted.keepRunning).OnClick(func(*application.Context) {
		background.change(func(settings *backgroundSettings) { settings.KeepRunning = true })
	})
	launch.AddRadio(words.showImmediately, !wanted.keepRunning).OnClick(func(*application.Context) {
		background.change(func(settings *backgroundSettings) { settings.KeepRunning = false })
	})
}

// trayWords are the icon's menu's, in the window's language (with
// the menu bar's 트러블슈팅).
type trayMenuWords struct {
	open, toggle, changeKey, menuBar, quit                              string
	launch, openAtLogin, quickSearch, keepInBackground, showImmediately string
	troubleshooting                                                     string
}

func trayWords(words shellWords) trayMenuWords {
	return trayMenuWords{words.say("tray.open"), words.say("tray.toggleCommandSearch"), words.say("tray.changeCommandSearchKey"),
		words.say("tray.menuBarIcon"), words.say("tray.quit"), words.say("tray.launch"), words.say("tray.openAtLogin"),
		words.say("tray.quickSearch"), words.say("tray.keepInBackground"), words.say("tray.showImmediately"), words.say("menu.help.troubleshooting")}
}

// change changes one of the settings from the icon's menu, as the window's
// settings do (Set), off the main thread.
func (background *Background) change(edit func(*backgroundSettings)) {
	background.mu.Lock()
	settings := background.settings
	background.mu.Unlock()
	edit(&settings)
	go func() { _, _ = background.Set(settings) }()
}
