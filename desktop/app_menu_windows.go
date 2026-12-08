//go:build windows

package main

import (
	"strconv"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"

	"leafen.org/leafen/internal/app"
)

// The Windows app has no menu bar: as Notion's Windows app (7.42.3), the
// strip's app menu button opens the app's menu — 파일, 편집, 보기, 기록, 창,
// 도움말, Notion's items in its order for Windows — under the strip, and the
// menu's keys answer while it is closed (tabKeyBindings). Keys a page answers
// itself — ⌃L, ⌃⌥L, ⌃\ and ⌃[ ⌃], as in a browser — stay the page's, and
// ⌃= ⌃- reach the app from the page (WindowTabs.Zoom), as Wails' keys can't
// name them.

// whatsNewWindowsAddress is where "Windows용 리펜 업데이트 사항 확인" goes.
const whatsNewWindowsAddress = whatsNewAddress

// showMenu: Windows has no menu bar to put in the window's language; its app
// menu is built in it each time it opens (appMenuEntries).
func (*Background) showMenu(string) {}

// showUpdateResult shows what the menu's "업데이트 확인" found in a message
// box captioned with the app's name, the words in its body, where a long
// caption would be cut.
func (*Background) showUpdateResult(title, detail string) {
	caption := appCaption()
	application.InvokeAsync(func() {
		frontMessage(caption, title+"\n\n"+detail, windows.MB_OK|windows.MB_ICONINFORMATION)
	})
}

// updateFound says what the menu's "업데이트 확인" found: a newer version
// fetching in the background, which the app menu's update line counts and
// then offers to restart into, as the Mac's does (updater_switch.go). Where
// the program can't be switched — run from inside its zip, or in a folder
// this user can't change (update_system_windows.go) — it fetches nothing and
// says why, as the band does.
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

// redrawUpdateLine: the app menu is built each time it opens, with the
// update line as it is then.
func redrawUpdateLine() {}

// frontMessage shows a message box over the app's window in front, as that
// window's own, and gives the person's answer. One with no window of its
// own opened where Windows put it, at times behind the app's window, the
// app looking as if it had done nothing (the Windows VM, 2026-12-06).
func frontMessage(caption, message string, flags uint32) int32 {
	var owner windows.HWND
	if frame, _ := desktopTabs.front(); frame != nil && windowOpen(frame.window) {
		owner = windows.HWND(hwndOf(frame.window))
	}
	choice, _ := windows.MessageBox(owner, windows.StringToUTF16Ptr(message), windows.StringToUTF16Ptr(caption), flags|windows.MB_SETFOREGROUND)
	return choice
}

// appCaption is the app's name in the window's language, as its message
// boxes are captioned.
func appCaption() string {
	return currentWords().say("appName")
}

// tabKeyBindings are the app menu's keys and the tab keys Notion's Windows
// app has without an item: ⌃1–⌃8 show the tab at that place and ⌃9 the
// last, ⌃⇧W closes the window, as Alt+F4 does a tab's page's window; ⌃M
// minimizes it, as 창 › 최소화 says (Notion 7.44.1's Windows app).
func tabKeyBindings() map[string]func(application.Window) {
	in := func(fn func(t *windowTabs, frame *tabFrame, tab *appTab)) func(application.Window) {
		return func(window application.Window) { tabsAskIn(window, fn) }
	}
	step := func(by int) func(application.Window) {
		return in(func(t *windowTabs, frame *tabFrame, _ *appTab) { t.step(frame, by) })
	}
	closeWindow := in(func(t *windowTabs, frame *tabFrame, _ *appTab) { t.closeAsked(frame) })
	bindings := map[string]func(application.Window){
		"ctrl+t":         in(func(t *windowTabs, frame *tabFrame, _ *appTab) { t.newTabSearch(frame) }),
		"ctrl+shift+n":   func(application.Window) { openNewAppWindow(nil) },
		"ctrl+shift+t":   func(application.Window) { tabsReopen() },
		"ctrl+w":         in(func(t *windowTabs, frame *tabFrame, tab *appTab) { t.closeTabs(frame, []*appTab{tab}) }),
		"ctrl+shift+w":   closeWindow,
		"ctrl+m":         in(func(_ *windowTabs, frame *tabFrame, _ *appTab) { frame.window.Minimise() }),
		"alt+f4":         closeWindow,
		"ctrl+shift+q":   func(application.Window) { tabsQuitWithoutSaving() },
		"ctrl+tab":       step(1),
		"ctrl+shift+tab": step(-1),
		"ctrl+r":         func(application.Window) { tabsReload(false) },
		"ctrl+shift+r":   func(application.Window) { tabsReload(true) },
		"ctrl+shift+i":   func(application.Window) { tabsInspect() },
		"ctrl+0":         func(application.Window) { tabsZoom(0) },
		"f11":            in(func(_ *windowTabs, frame *tabFrame, _ *appTab) { frame.window.ToggleFullscreen() }),
	}
	for number := 1; number <= 9; number++ {
		bindings["ctrl+"+strconv.Itoa(number)] = in(func(t *windowTabs, frame *tabFrame, _ *appTab) { t.selectNumber(frame, number) })
	}
	return bindings
}

// tabsAskIn runs fn with the frame a key was pressed in — its strip or a
// tab's page — and its shown tab; else the frame in front.
func tabsAskIn(window application.Window, fn func(t *windowTabs, frame *tabFrame, tab *appTab)) {
	onMain(func() {
		frame, _ := desktopTabs.frameOf(window)
		if frame == nil {
			frame, _ = desktopTabs.front()
		}
		if frame != nil && frame.active != nil {
			fn(desktopTabs, frame, frame.active)
		}
	})
}

// stripSaidHere takes what only a Windows strip says: its app menu button
// was pressed, its empty place pressed twice, or the title bar's menu asked
// for at a point.
func (t *windowTabs) stripSaidHere(frame *tabFrame, said stripMessage) {
	hwnd := hwndOf(frame.window)
	if hwnd == 0 {
		return
	}
	switch said.Do {
	case "appmenu":
		showAppMenu(frame, hwnd)
	case "maximize":
		// A double press on the title bar, as Windows' own.
		frame.window.ToggleMaximise()
	case "resize":
		// The strip's top edge sizes the window from its top while the
		// press begun there is still down. One let go already — a quick
		// press, or the one that closed the app's menu, which Windows hands
		// on once the menu's own loop is over — left the window's top
		// following the pointer till the next press (the Windows VM at
		// 200%, 2026-12-03: the page seemed to scroll with the pointer).
		// Its top left corner (id "left") sizes it both ways.
		if primaryButtonDown() {
			edge := uintptr(w32.HTTOP)
			if said.ID == "left" {
				edge = w32.HTTOPLEFT
			}
			w32.ReleaseCapture()
			w32.PostMessage(hwnd, w32.WM_NCLBUTTONDOWN, edge, 0)
		}
	case "systemmenu":
		scale := dpiScale(hwnd)
		x, y := w32.ClientToScreen(hwnd, int(float64(said.X)*scale), int(float64(said.Y)*scale))
		menu := w32.GetSystemMenu(hwnd, false)
		// What a double press on the title bar does stands bold, as in
		// Notion's Windows app (Windows' own makes 닫기 bold).
		defaultItem := uintptr(w32.SC_MAXIMIZE)
		if w32.IsZoomed(hwnd) {
			defaultItem = w32.SC_RESTORE
		}
		procSetMenuDefaultItem.Call(uintptr(menu), defaultItem, 0)
		if command := w32.TrackPopupMenuCommand(menu, w32.TPM_LEFTALIGN|w32.TPM_TOPALIGN|w32.TPM_RIGHTBUTTON, int32(x), int32(y), hwnd, nil); command != 0 {
			w32.PostMessage(hwnd, w32.WM_SYSCOMMAND, command, 0)
		}
	}
}

// primaryButtonDown says whether the mouse's primary button is down now,
// the right one where the person swapped them.
func primaryButtonDown() bool {
	button := w32.VK_LBUTTON
	if w32.GetSystemMetrics(w32.SM_SWAPBUTTON) != 0 {
		button = w32.VK_RBUTTON
	}
	return w32.GetAsyncKeyState(button)&0x8000 != 0
}

// appMenuTop is where the app's menu's top stands in the window: on the
// strip's bottom line, as Notion 7.44.1's Windows app opens its menu (39,
// measured beside it; its 40px tab bar kept the old bar's 36 + 3).
const appMenuTop = 39

// showAppMenu opens the app's menu under the strip's app menu button, where
// Notion's opens: 12px in, its top at appMenuTop (in a right-to-left
// window, from its other end past the window's buttons).
func showAppMenu(frame *tabFrame, hwnd w32.HWND) {
	x := scaled(hwnd, 12)
	if desktopTabs.look.RTL {
		if client := clientRect(hwnd); client != nil {
			x = client.Right - scaled(hwnd, captionWidth+28)
		}
	}
	screenX, screenY := w32.ClientToScreen(hwnd, int(x), int(scaled(hwnd, appMenuTop)))
	popupMenu(hwnd, appMenuEntries(frame, currentWords()), screenX, screenY)
}

// appMenuByKey opens the app's menu for Alt pressed and let go by itself,
// as Notion's Windows app does, in place of Windows' hidden menu mode, which
// took the next key; Alt with a key (Alt+Space) stays Windows'. It says
// whether it took the window's command. Alt let go in a window that came in
// front while that press was held — the Alt of Alt+F4 that closed the
// window before it — opens nothing: Windows gives the window in front the
// release as Alt by itself, and the menu opened in the window left, where
// it took the next key — a Ctrl+Shift+N pressed then opened no window (the
// Windows VM, 2026-12-06).
func appMenuByKey(chrome *frameChrome, hwnd w32.HWND, command, key uintptr) bool {
	if command&0xfff0 != w32.SC_KEYMENU || key != 0 {
		return false
	}
	held := chrome.altAtFront
	chrome.altAtFront = 0
	if held != 0 && uint16(w32.GetKeyState(w32.VK_MENU))&1 == held&1 {
		// No press of Alt since: its toggle is as it was.
		return true
	}
	for _, frame := range desktopTabs.frames {
		if hwndOf(frame.window) == hwnd {
			showAppMenu(frame, hwnd)
			return true
		}
	}
	return false
}

// altHeldComingInFront is the Alt key's state as a frame comes in front
// (WM_ACTIVATE's activation) if Alt is held then, else zero.
func altHeldComingInFront(activation uintptr) uint16 {
	if activation&0xffff == w32.WA_INACTIVE {
		return 0
	}
	if state := w32.GetKeyState(w32.VK_MENU); state < 0 {
		return uint16(state)
	}
	return 0
}

// appMenuEntries are the app menu's items, as Notion's Windows app has them
// (7.42.3's menu source and its ko-KR words), but for the developer tools
// outside development builds and Notion's own Chromium diagnostics.
func appMenuEntries(frame *tabFrame, words shellWords) []menuEntry {
	say := words.say
	t := desktopTabs
	shown := func(fn func(tab *appTab)) func() {
		return func() {
			if tab := frame.active; tab != nil && tab.window != nil && containsFrame(t.frames, frame) {
				fn(tab)
			}
		}
	}
	emit := func(event string) func() {
		return shown(func(tab *appTab) { tab.window.EmitEvent(event, tab.window.Name()) })
	}
	keys := func(chord ...uint16) func() {
		return shown(func(tab *appTab) {
			focusTabView(frame, tab)
			sendChord(chord...)
		})
	}
	file := []menuEntry{
		{label: say("menu.file.newTab"), keys: keysText(newTabKeys), do: func() { t.newTabSearch(frame) }},
		{label: say("menu.file.newWindow"), keys: "Ctrl+Shift+N", do: func() { openNewAppWindow(nil) }},
		{label: say("menu.file.reopenClosedTab"), keys: "Ctrl+Shift+T", do: t.reopen},
		{separator: true},
		{label: say("menu.file.closeTab"), keys: "Ctrl+W", do: shown(func(tab *appTab) { t.closeTabs(frame, []*appTab{tab}) })},
		{separator: true},
		// The shown page's export window, as the Mac app's (app_menu_bar_darwin.go).
		{label: say("menu.file.print"), do: emit(exportPageEvent)},
		{separator: true},
	}
	// The update line as the Mac's (updateLine): "업데이트 확인", the
	// download's percent while a newer version downloads, then "업데이트
	// 적용을 위해 다시 시작"; the store's app has none.
	switch update, percent := updateLine(); update {
	case "check":
		file = append(file, menuEntry{label: say("menu.app.checkForUpdates"),
			do: func() { go desktopBackground.checkForUpdates(words) }}, menuEntry{separator: true})
	case "downloading":
		file = append(file, menuEntry{label: downloadingLabel(words, percent), off: true}, menuEntry{separator: true})
	case "restart":
		file = append(file, menuEntry{label: say("menu.app.restartToUpdate"),
			do: func() { go func() { _ = runningUpdater.RestartNow() }() }}, menuEntry{separator: true})
	}
	file = append(file,
		menuEntry{label: say("menu.app.exitWithoutSavingTabs"), keys: "Ctrl+Shift+Q", do: tabsQuitWithoutSaving},
		menuEntry{label: say("menu.app.exit"), do: func() { go application.Get().Quit() }})
	edit := []menuEntry{
		{label: say("menu.edit.undo"), keys: "Ctrl+Z", presses: true, do: keys(w32.VK_CONTROL, 'Z')},
		{label: say("menu.edit.redo"), keys: "Ctrl+Shift+Z", presses: true, do: keys(w32.VK_CONTROL, w32.VK_SHIFT, 'Z')},
		{separator: true},
		{label: say("menu.edit.cut"), keys: "Ctrl+X", presses: true, do: keys(w32.VK_CONTROL, 'X')},
		{label: say("menu.edit.copy"), keys: "Ctrl+C", presses: true, do: keys(w32.VK_CONTROL, 'C')},
		{label: say("menu.edit.copyPageLink"), keys: "Ctrl+L", do: emit(copyPageLinkEvent)},
		{label: say("menu.edit.copyPageName"), keys: "Ctrl+Alt+L", do: emit(copyPageNameEvent)},
		{label: say("menu.edit.paste"), keys: "Ctrl+V", presses: true, do: keys(w32.VK_CONTROL, 'V')},
		{separator: true},
		{label: say("menu.edit.selectAll"), keys: "Ctrl+A", presses: true, do: keys(w32.VK_CONTROL, 'A')},
	}
	view := []menuEntry{
		{label: say("menu.view.reload"), keys: "Ctrl+R", do: func() { tabsReload(false) }},
		{label: say("menu.view.forceReload"), keys: "Ctrl+Shift+R", do: func() { tabsReload(true) }},
		{label: say("menu.view.developerTools"), keys: "Ctrl+Shift+I", do: tabsInspect},
		{separator: true},
		{label: say("menu.view.sidebar"), keys: keysText(sidebarKeys), do: emit(toggleSidebarEvent)},
		{separator: true},
		{label: say("menu.view.zoomIn"), keys: "Ctrl+Plus", do: func() { tabsZoom(1) }},
		{label: say("menu.view.zoomOut"), keys: "Ctrl+-", do: func() { tabsZoom(-1) }},
		{label: say("menu.view.actualSize"), keys: "Ctrl+0", do: func() { tabsZoom(0) }},
		{label: say("menu.view.fullScreen"), keys: "F11", do: func() { frame.window.ToggleFullscreen() }},
	}
	history := []menuEntry{
		{label: say("menu.history.back"), keys: keysText(backKeys), do: shown(func(tab *appTab) { goTab(tab, false) })},
		{label: say("menu.history.forward"), keys: keysText(forwardKeys), do: shown(func(tab *appTab) { goTab(tab, true) })},
	}
	window := []menuEntry{
		// As the window's own button: by the system command, which notes where the keys were (window_tabs_windows_frame.go).
		{label: say("menu.window.minimize"), keys: "Ctrl+M", do: func() { w32.PostMessage(hwndOf(frame.window), w32.WM_SYSCOMMAND, w32.SC_MINIMIZE, 0) }},
		{label: say("menu.window.previousTab"), keys: "Ctrl+Shift+Tab", do: func() { t.step(frame, -1) }},
		{label: say("menu.window.nextTab"), keys: "Ctrl+Tab", do: func() { t.step(frame, 1) }},
		{label: say("menu.window.maximize"), do: func() { frame.window.ToggleMaximise() }},
	}
	var troubleshooting []menuEntry
	for _, item := range troubleshootingItems(words) {
		troubleshooting = append(troubleshooting, menuEntry{label: item.label, do: item.do})
	}
	help := []menuEntry{
		{label: say("menu.app.about"), do: func() {
			frontMessage(say("menu.app.about"), "Leafen "+app.ReleaseVersion(), windows.MB_OK|windows.MB_ICONINFORMATION)
		}},
		{separator: true},
		{label: say("menu.help.troubleshooting"), sub: troubleshooting},
		{separator: true},
		{label: say("menu.help.documentation"), do: func() { _ = application.Get().Browser.OpenURL(helpAddress) }},
		{label: say("menu.help.whatsNewWindows"),
			do: func() { _ = application.Get().Browser.OpenURL(whatsNewWindowsAddress) }},
	}
	return []menuEntry{
		{label: say("menu.file.title"), sub: file},
		{label: say("menu.edit.title"), sub: edit},
		{label: say("menu.view.title"), sub: view},
		{label: say("menu.history.title"), sub: history},
		{label: say("menu.window.title"), sub: window},
		{label: say("menu.help.title"), sub: help},
	}
}

// keyboardInput is INPUT for a key (KEYBDINPUT in INPUT's union).
type keyboardInput struct {
	kind    uint32
	_       uint32
	key     uint16
	scan    uint16
	flags   uint32
	time    uint32
	_       uint32
	extra   uintptr
	padding [8]byte
}

var (
	procSendInput          = windows.NewLazySystemDLL("user32.dll").NewProc("SendInput")
	procSetMenuDefaultItem = windows.NewLazySystemDLL("user32.dll").NewProc("SetMenuDefaultItem")
)

// sendChord presses keys together and lets them go, as the person would:
// the page in front answers them its own way (its undo, its paste), as
// Notion's menu has the page do.
func sendChord(keys ...uint16) {
	var inputs []keyboardInput
	for _, key := range keys {
		inputs = append(inputs, keyboardInput{kind: 1, key: key})
	}
	for index := len(keys) - 1; index >= 0; index-- {
		inputs = append(inputs, keyboardInput{kind: 1, key: keys[index], flags: w32.KEYEVENTF_KEYUP})
	}
	procSendInput.Call(uintptr(len(inputs)), uintptr(unsafe.Pointer(&inputs[0])), unsafe.Sizeof(inputs[0]))
}

// toggleDevTools opens a page's developer tools; WebView2 closes them from their own window.
func toggleDevTools(window *application.WebviewWindow) { window.OpenDevTools() }

// openConsole opens the page's developer tools (WebView2 opens them where
// they were last).
func openConsole(window *application.WebviewWindow) { window.OpenDevTools() }
