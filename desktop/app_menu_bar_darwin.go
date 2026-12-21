//go:build darwin && !ios

package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"

	"leafen.org/leafen/internal/app"
)

// The Mac's menu bar. What it shares with Windows' app menu — the events it
// sends the window, the troubleshooting items and the update check — is
// app_menu_desktop.go's.

// showMenu puts the menu bar in the window's language, every language the
// window speaks (shell_words.go), so a Korean window's menus read 파일 · 편집 ·
// 보기 · 기록 · 창 · 도움말. Only macOS has an application menu bar; Windows keeps
// what is the app's own in its tray (app_menu_windows.go). It runs on the main
// thread and builds the menu again only when the language or the update line
// changes; while a download goes on, its line takes the new percent where it
// is, so a menu held open shows it too.
func (background *Background) showMenu(language string) {
	if background.app == nil {
		return
	}
	words := wordsFor(language)
	// The right-press menu and the open panel speak it too (text_menu_darwin.m).
	textMenuWords(words)
	update, percent := updateLine()
	key := words.language + "|" + update
	if background.menuKey == key {
		if update == "downloading" && background.updateItem != nil {
			background.updateItem.SetLabel(downloadingLabel(words, percent))
		}
		return
	}
	background.menuKey = key
	background.updateItem, background.pageItems, background.pagesItems = nil, nil, nil
	menu, settings := applicationMenu(background, words, update, percent)
	background.app.Menu.Set(menu)
	// macOS renames an app-menu item titled as its own "Preferences…" to
	// "Settings…" ("설정…") when the menu bar is set; Leafen keeps
	// "환경설정…", so the title is given again after.
	settings.SetLabel(settings.Label())
	background.serviceShown(shownInWindow())
	alsoOpensTab()
}

// The menu bar: the app's items, editing, what acts on the page the window
// shows (app_menu_page_darwin.go), its window and 트러블슈팅 holding Leafen's
// own tools only. The window's tabs are opened and closed in 파일 and stepped
// through in 창, by the keys window_tab_keys_darwin.go gives them.
func applicationMenu(background *Background, words shellWords, update string, percent int) (*application.Menu, *application.MenuItem) {
	role := func(menu *application.Menu, kind application.Role, key string) *application.MenuItem {
		menu.AddRole(kind)
		item := menu.FindByRole(kind)
		if item != nil {
			item.SetLabel(words.say(key))
		}
		return item
	}
	menu := application.NewMenu()

	app := menu.AddSubmenu("Leafen")
	role(app, application.About, "menu.app.about")
	app.AddSeparator()
	// The app's preferences open over its start screen, and over the pages in
	// their settings.
	settings := app.Add(words.say("menu.app.preferences")).SetAccelerator("CmdOrCtrl+,").OnClick(func(*application.Context) {
		background.openPreferences()
	})
	app.AddSeparator()
	switch update {
	case "downloading":
		// The line while a new version downloads, grayed out.
		background.updateItem = app.Add(downloadingLabel(words, percent)).SetEnabled(false)
		app.AddSeparator()
	case "restart":
		app.Add(words.say("menu.app.restartToUpdate")).OnClick(func(*application.Context) {
			go func() { _ = runningUpdater.RestartNow() }()
		})
		app.AddSeparator()
	case "check":
		app.Add(words.say("menu.app.checkForUpdates")).OnClick(func(*application.Context) {
			go background.checkForUpdates(words)
		})
		app.AddSeparator()
	}
	role(app, application.ServicesMenu, "menu.app.services")
	app.AddSeparator()
	role(app, application.Hide, "menu.app.hide")
	role(app, application.HideOthers, "menu.app.hideOthers")
	role(app, application.UnHide, "menu.app.showAll")
	app.AddSeparator()
	role(app, application.Quit, "menu.app.quit")

	file := menu.AddSubmenu(words.say("menu.file.title"))
	tabItem := func(menu *application.Menu, key, does string) {
		menu.Add(words.say(key)).SetAccelerator(tabKeyFor(does)).OnClick(func(*application.Context) { tabItemPressed(does) })
	}
	tabItem(file, "menu.file.newTab", "new")
	tabItem(file, "menu.file.reopenTab", "reopen")
	file.AddSeparator()
	tabItem(file, "menu.file.closeTab", "close")
	if item := role(file, application.CloseWindow, "menu.file.closeWindow"); item != nil {
		item.SetAccelerator("CmdOrCtrl+Shift+w")
	}
	file.AddSeparator()
	background.pageItem(file, words.say("menu.file.openOnWeb"), func(*application.Context) { go openShownOnWeb() })
	file.AddSeparator()
	// The page's export window, whose PDF is printed or saved from there. No
	// shortcut: ⌘P is the page's search.
	background.pagesItem(file, words.say("menu.file.print"), exportPageEvent)

	edit := menu.AddSubmenu(words.say("menu.edit.title"))
	// Undo, Redo and Select All are the page's own, as ⌘Z, ⇧⌘Z and ⌘A are
	// there, not WebKit's undo:, redo: and selectAll:, which know nothing of
	// the editor's steps and choose the whole page's text at once
	// (web/src/lib/desktopMenuKeys.ts). The page's own keys answer first; a
	// key it leaves reaches these items.
	edit.Add(words.say("menu.edit.undo")).SetAccelerator("CmdOrCtrl+Z").OnClick(edits(undoEvent, "undo:"))
	edit.Add(words.say("menu.edit.redo")).SetAccelerator("CmdOrCtrl+Shift+Z").OnClick(edits(redoEvent, "redo:"))
	edit.AddSeparator()
	role(edit, application.Cut, "menu.edit.cut")
	role(edit, application.Copy, "menu.edit.copy")
	role(edit, application.Paste, "menu.edit.paste")
	role(edit, application.PasteAndMatchStyle, "menu.edit.pasteAndMatchStyle")
	edit.Add(words.say("menu.edit.selectAll")).SetAccelerator("CmdOrCtrl+A").OnClick(edits(selectAllEvent, "selectAll:"))
	edit.AddSeparator()
	speech := edit.AddSubmenu(words.say("menu.edit.speech"))
	role(speech, application.StartSpeaking, "menu.edit.startSpeaking")
	role(speech, application.StopSpeaking, "menu.edit.stopSpeaking")

	background.viewMenu(menu.AddSubmenu(words.say("menu.view.title")), words)
	background.historyMenu(menu.AddSubmenu(words.say("menu.history.title")), words)

	// The window menu as the system's own, so macOS adds its tiling and
	// open-window items there.
	if window := role(menu, application.WindowMenu, "menu.window.title"); window != nil {
		items := window.GetSubmenu()
		items.Clear()
		role(items, application.Minimise, "menu.window.minimize")
		role(items, application.Zoom, "menu.window.zoom")
		items.AddSeparator()
		tabItem(items, "menu.window.nextTab", "next")
		tabItem(items, "menu.window.previousTab", "previous")
		items.AddSeparator()
		role(items, application.Front, "menu.window.bringAllToFront")
	}

	help := menu.AddSubmenu(words.say("menu.help.title"))
	troubleshooting := help.AddSubmenu(words.say("menu.help.troubleshooting"))
	for _, item := range troubleshootingItems(words) {
		troubleshooting.Add(item.label).OnClick(func(*application.Context) { item.do() })
	}
	help.AddSeparator()
	help.Add(words.say("menu.help.documentation")).OnClick(func(*application.Context) {
		_ = background.app.Browser.OpenURL(helpAddress)
	})
	help.Add(words.say("menu.help.whatsNewMac")).OnClick(func(*application.Context) {
		_ = background.app.Browser.OpenURL(whatsNewAddress)
	})
	return menu, settings
}

// redrawUpdateLine draws the app menu's update line again at once when a
// download moves, starts or ends (updater_darwin.go), rather than at the
// background's next look. A download that starts before the app's main
// thread runs is drawn at the background's first look.
func redrawUpdateLine() {
	background := desktopBackground
	background.mu.Lock()
	language, started := background.language, background.started
	background.mu.Unlock()
	if started {
		application.InvokeAsync(func() { background.showMenu(language) })
	}
}

// updateFound says what the menu's "업데이트 확인" found: a newer version
// fetching in the background; the line counts the download meanwhile and
// turns to "업데이트 적용을 위해 다시 시작" once the version is ready
// (redrawUpdateLine). Where the app can't be switched (update_place_darwin.go)
// it fetches nothing and says why, as the band does.
func (background *Background) updateFound(words shellWords, current string, release *app.DesktopRelease) {
	said := "update.downloading"
	switch runningPlace() {
	case placeReadOnly:
		said = "update.moveToApplications"
	case placeLocked:
		said = "update.folderLocked"
	}
	background.showUpdateResult(words.say(said), current+" → "+release.Version)
}

// showUpdateResult shows what the menu's "업데이트 확인" found with the app's
// own icon, where Wails' info
// dialog would show an "i".
func (background *Background) showUpdateResult(title, detail string) {
	application.InvokeAsync(func() {
		dialog := background.app.Dialog.Info().SetTitle(title).SetMessage(detail)
		if icon := appIcon(); len(icon) > 0 {
			dialog.SetIcon(icon)
		}
		dialog.Show()
	})
}
