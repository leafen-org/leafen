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
// window speaks (shell_words.go), as Notion's app does (seen 2026-11-06 in
// Notion 7.42 in Korean: Notion · 파일 · 편집 · 보기 · 기록 · 창 · 도움말;
// 7.44.1 builds its menu again in each locale its window says). Only macOS has an application menu bar; Windows opens
// the app's menu from its strip (app_menu_windows.go). It runs on the main
// thread and builds the menu again only when the language or the update line
// changes; while a download goes on, its line takes the new percent where it
// is, so a menu held open shows it too.
func (background *Background) showMenu(language string) {
	if background.app == nil {
		return
	}
	words := wordsFor(language)
	// A page's right-press menu and the open panel speak it too (text_menu_darwin.m).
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
	background.updateItem = nil
	menu, settings := applicationMenu(background, words, update, percent)
	background.app.Menu.Set(menu)
	// The strip leaves these keys to the menu bar (window_tabs_strip_shortcuts_darwin.go).
	keepMenuBarKeys(menu)
	// macOS renames an app-menu item titled as its own "Preferences…" to
	// "Settings…" ("설정…") when the menu bar is set; Notion's app keeps
	// "환경설정…", so the title is given again after.
	settings.SetLabel(settings.Label())
}

// The menu bar as Notion's app has it (7.42.3, seen 2026-11-09 in Korean and
// read from its English source): its items in its order with the tabs of its
// windows (window_tabs.go) — "새로운 탭", "마지막으로 닫은 탭 다시 열기", "탭
// 닫기", "이전·다음 탭 표시", "탭 저장 없이 종료" — and "개발자 도구 토글"
// (⌥⌘I, the shown page's web inspector, seen in Notion's 2026-11-11), but
// for Notion's own Chromium diagnostics under "트러블슈팅". View's reloading,
// inspecting and zoom are the shown tab's, not the window's strip's.
func applicationMenu(background *Background, words shellWords, update string, percent int) (*application.Menu, *application.MenuItem) {
	role := func(menu *application.Menu, kind application.Role, key string) *application.MenuItem {
		menu.AddRole(kind)
		item := menu.FindByRole(kind)
		if item != nil {
			item.SetLabel(words.say(key))
		}
		return item
	}
	// ask tells the window in front to do what an item is for.
	ask := func(event string) func(*application.Context) {
		return func(*application.Context) {
			if window := background.front(); window != nil {
				background.app.Event.Emit(event, window.Name())
			}
		}
	}
	menu := application.NewMenu()

	app := menu.AddSubmenu("Leafen")
	role(app, application.About, "menu.app.about")
	app.AddSeparator()
	settings := app.Add(words.say("menu.app.preferences")).SetAccelerator("CmdOrCtrl+,").OnClick(func(*application.Context) {
		// Settings open in the window in front, which the event names.
		if window := background.front(); window != nil {
			if !showFront() {
				window.Show()
				window.Focus()
			}
			background.app.Event.Emit(openSettingsEvent, window.Name())
		}
	})
	app.AddSeparator()
	switch update {
	case "downloading":
		// Notion's line while its new version downloads, grayed out.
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
	app.Add(words.say("menu.app.quitWithoutSavingTabs")).OnClick(func(*application.Context) { tabsQuitWithoutSaving() })
	role(app, application.Quit, "menu.app.quit")

	file := menu.AddSubmenu(words.say("menu.file.title"))
	// ⌘T opens search in the shown tab, its page found opening in a new tab
	// at the end, as Notion's app's does.
	file.Add(words.say("menu.file.newTab")).SetAccelerator(newTabKeys).OnClick(func(*application.Context) { tabsNew() })
	// A new window on the start page, as the app's first window opens.
	file.Add(words.say("menu.file.newWindow")).SetAccelerator("CmdOrCtrl+Shift+N").OnClick(func(*application.Context) {
		openNewAppWindow(background.front())
	})
	file.Add(words.say("menu.file.reopenClosedTab")).SetAccelerator("CmdOrCtrl+Shift+T").
		OnClick(func(*application.Context) { tabsReopen() })
	file.AddSeparator()
	// The window's last tab closes the window; ⌘⇧W, which Notion's app has
	// without an item, closes the window and its tabs (tabKeyBindings).
	file.Add(words.say("menu.file.closeTab")).SetAccelerator("CmdOrCtrl+W").OnClick(func(*application.Context) { tabsCloseTab() })
	file.AddSeparator()
	// The shown page's export window, as Notion's app's 인쇄 asks its page
	// ("notion:export-active-page", its 7.43 source; seen 2026-11-16): its
	// PDF is printed from there. No shortcut: ⌘P is the page's search, as
	// in Notion's app.
	file.Add(words.say("menu.file.print")).OnClick(ask(exportPageEvent))

	edit := menu.AddSubmenu(words.say("menu.edit.title"))
	// Undo and Redo are the page's own, as ⌘Z and ⇧⌘Z are there, as in
	// Notion's app: not WebKit's undo: and redo:, which knew nothing of the
	// editor's steps — a split line stayed split, and undone typing came back
	// as a new edit that took Redo away (2026-11-14, the test app). The
	// page's own keys answer first; a key it leaves reaches these items.
	edit.Add(words.say("menu.edit.undo")).SetAccelerator("CmdOrCtrl+Z").OnClick(ask(undoEvent))
	edit.Add(words.say("menu.edit.redo")).SetAccelerator("CmdOrCtrl+Shift+Z").OnClick(ask(redoEvent))
	edit.AddSeparator()
	role(edit, application.Cut, "menu.edit.cut")
	role(edit, application.Copy, "menu.edit.copy")
	// The page's own ⌘L and ⌥⌘L answer first (useAuthenticatedProductShortcuts.ts);
	// these keys reach the menu where the page leaves them.
	edit.Add(words.say("menu.edit.copyPageLink")).SetAccelerator("CmdOrCtrl+L").OnClick(ask(copyPageLinkEvent))
	edit.Add(words.say("menu.edit.copyPageName")).SetAccelerator("CmdOrCtrl+Alt+L").OnClick(ask(copyPageNameEvent))
	role(edit, application.Paste, "menu.edit.paste")
	role(edit, application.PasteAndMatchStyle, "menu.edit.pasteAndMatchStyle")
	// Select All is the page's ⌘A too, as in Notion's app: the caret's line,
	// then its block (seen 2026-11-17), not WebKit's selectAll:, which chose
	// the whole page's text at once; WebKit's is what the page leaves.
	edit.Add(words.say("menu.edit.selectAll")).SetAccelerator("CmdOrCtrl+A").OnClick(ask(selectAllEvent))
	edit.AddSeparator()
	speech := edit.AddSubmenu(words.say("menu.edit.speech"))
	role(speech, application.StartSpeaking, "menu.edit.startSpeaking")
	role(speech, application.StopSpeaking, "menu.edit.stopSpeaking")

	view := menu.AddSubmenu(words.say("menu.view.title"))
	view.Add(words.say("menu.view.reload")).SetAccelerator("CmdOrCtrl+r").OnClick(func(*application.Context) { tabsReload(false) })
	view.Add(words.say("menu.view.forceReload")).SetAccelerator("CmdOrCtrl+Shift+r").OnClick(func(*application.Context) { tabsReload(true) })
	view.Add(words.say("menu.view.developerTools")).SetAccelerator("CmdOrCtrl+Alt+i").OnClick(func(*application.Context) { tabsInspect() })
	view.AddSeparator()
	// The page's ⌘\ answers first outside its text (AppShell.tsx); in its
	// text the key reaches this item, as in Notion's app.
	view.Add(words.say("menu.view.sidebar")).SetAccelerator(sidebarKeys).OnClick(ask(toggleSidebarEvent))
	view.AddSeparator()
	view.Add(words.say("menu.view.zoomIn")).SetAccelerator("CmdOrCtrl+plus").OnClick(func(*application.Context) { tabsZoom(1) })
	view.Add(words.say("menu.view.zoomOut")).SetAccelerator("CmdOrCtrl+-").OnClick(func(*application.Context) { tabsZoom(-1) })
	view.Add(words.say("menu.view.actualSize")).SetAccelerator("CmdOrCtrl+0").OnClick(func(*application.Context) { tabsZoom(0) })
	role(view, application.ToggleFullscreen, "menu.view.fullScreen")

	history := menu.AddSubmenu(words.say("menu.history.title"))
	history.Add(words.say("menu.history.back")).SetAccelerator(backKeys).OnClick(func(*application.Context) {
		if window := background.front(); window != nil {
			window.ExecJS("history.back()")
		}
	})
	history.Add(words.say("menu.history.forward")).SetAccelerator(forwardKeys).OnClick(func(*application.Context) {
		if window := background.front(); window != nil {
			window.ExecJS("history.forward()")
		}
	})

	// The window menu as the system's own, so macOS adds its tiling and
	// open-window items there as in Notion's, with Notion's tab items between
	// zoom and bringing all to front. ⌃Tab and ⌃⇧Tab are the windows' own keys
	// too, which a page's web view would otherwise take (tabKeyBindings).
	if window := role(menu, application.WindowMenu, "menu.window.title"); window != nil {
		items := window.GetSubmenu()
		items.Clear()
		role(items, application.Minimise, "menu.window.minimize")
		role(items, application.Zoom, "menu.window.zoom")
		items.AddSeparator()
		items.Add(words.say("menu.window.previousTab")).SetAccelerator("Ctrl+Shift+Tab").OnClick(func(*application.Context) { tabsStep(-1) })
		items.Add(words.say("menu.window.nextTab")).SetAccelerator("Ctrl+Tab").OnClick(func(*application.Context) { tabsStep(1) })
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
// own icon, as Notion's app shows its message boxes, where Wails' info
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
