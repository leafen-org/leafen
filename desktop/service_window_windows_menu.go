//go:build windows

package main

import (
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

// The window's menu — Alt+Space, or a right press on the title bar — holds
// the bar's buttons at its top while a service shows, "서비스 바꾸기" and "웹으로 열기",
// in the bar's own words, and a choice there does what a press of the button does. So the keys reach
// them as they reach the window's own buttons: the page keeps Tab, and the
// bar's buttons, the window's and not the page's, take no keys
// (service_window_windows_access.go). A screen reader reads them there too.

// The items' ids, which the window hears them chosen by (WM_SYSCOMMAND,
// whose four low bits the system keeps for itself).
const (
	windowMenuSwitchService = 0x4c10
	windowMenuOnWeb         = 0x4c20
	windowMenuLine          = 0x4c30
)

var (
	procInsertMenu    = user32.NewProc("InsertMenuW")
	procDeleteMenu    = user32.NewProc("DeleteMenu")
	procGetMenuItemID = user32.NewProc("GetMenuItemID")
)

// keepOwnWindowMenu gives the window a menu of its own, the system's copied,
// that the bar's items go into: the one it starts with is the system's,
// which no window changes.
func keepOwnWindowMenu(hwnd w32.HWND) {
	w32.GetSystemMenu(hwnd, false)
}

// fillWindowMenu puts the bar's buttons at the top of the window's menu as
// it opens (menu), or takes them out of it while the bar has none.
func (bar *titleBar) fillWindowMenu(menu w32.HMENU) {
	if menu == 0 || menu != w32.GetSystemMenu(bar.hwnd, false) {
		return
	}
	if first, _, _ := procGetMenuItemID.Call(uintptr(menu), 0); uint32(first) == windowMenuSwitchService {
		for range bar.menuItems {
			procDeleteMenu.Call(uintptr(menu), 0, w32.MF_BYPOSITION)
		}
	}
	bar.menuItems = 0
	if bar.words == nil {
		return
	}
	type item struct {
		id    uintptr
		flags uint32
		words string
	}
	items := []item{
		{windowMenuSwitchService, w32.MF_STRING, bar.words.Services},
		{windowMenuOnWeb, w32.MF_STRING, bar.words.OnWeb},
	}
	items = append(items, item{windowMenuLine, w32.MF_SEPARATOR, ""})
	bar.menuItems = len(items)
	for place, item := range items {
		var text *uint16
		if item.words != "" {
			text = windows.StringToUTF16Ptr(item.words)
		}
		procInsertMenu.Call(uintptr(menu), uintptr(place), uintptr(w32.MF_BYPOSITION|item.flags), item.id, uintptr(unsafe.Pointer(text)))
	}
}

// windowMenuChosen does what one of the bar's items chosen in the window's
// menu asks (a WM_SYSCOMMAND's command), and says whether it was one.
func (bar *titleBar) windowMenuChosen(command uintptr) bool {
	switch command & 0xfff0 {
	case windowMenuSwitchService:
		bar.press(partServices)
	case windowMenuOnWeb:
		bar.press(partOnWeb)
	default:
		return false
	}
	return true
}
