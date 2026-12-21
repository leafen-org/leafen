//go:build windows

package main

import (
	"bytes"
	"encoding/binary"
	"log"
	"runtime"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

// The tabs' menu and the question before one closes, as the system draws
// them: the row is only as tall as a title bar, so nothing of its own
// reaches over the page.

// showTabMenu shows a tab's menu as the system's own at a place in the row's
// page, waits for it to close and gives what the line chosen does, "" for
// none. It is light or dark as the person's screens are, which may not be
// the system's.
func showTabMenu(window *application.WebviewWindow, parts [][]TabMenuLine, x, y float64) string {
	return application.InvokeSyncWithResult(func() string {
		row, hwnd := tabViews[tabRow], hwndOf(window)
		menu := w32.HMENU(w32.CreatePopupMenu())
		if row == nil || hwnd == 0 || menu == 0 {
			return ""
		}
		defer w32.DestroyMenu(menu)
		lines := []TabMenuLine{}
		for at, part := range parts {
			if at > 0 && len(part) > 0 && len(lines) > 0 {
				w32.AppendMenu(menu, w32.MF_SEPARATOR, 0, nil)
			}
			for _, line := range part {
				flags := uint32(w32.MF_STRING)
				if line.Off {
					flags |= w32.MF_GRAYED
				}
				words := line.Words
				if line.Keys != "" {
					words += "\t" + line.Keys
				}
				lines = append(lines, line)
				w32.AppendMenu(menu, flags, uintptr(len(lines)), windows.StringToUTF16Ptr(words))
			}
		}
		theme := int32(w32.PreferredAppModeForceLight)
		if bar := titleBarOf(window); bar != nil && bar.dark {
			theme = w32.PreferredAppModeForceDark
		}
		themeMenus(theme)
		defer themeMenus(w32.PreferredAppModeAllowDark)
		scale := dpiScale(hwnd)
		left, top := w32.ClientToScreen(row.pane, int(x*scale+0.5), int(y*scale+0.5))
		// A menu closes by a press elsewhere only while its window is in front.
		w32.SetForegroundWindow(hwnd)
		chosen := int(w32.TrackPopupMenuCommand(menu, w32.TPM_RIGHTBUTTON|w32.TPM_NONOTIFY, int32(left), int32(top), hwnd, nil))
		focusShownPage(window)
		if chosen < 1 || chosen > len(lines) {
			return ""
		}
		return lines[chosen-1].Does
	})
}

// themeMenus has the app's menus drawn light, dark or as the system's are.
func themeMenus(theme int32) {
	if w32.SetPreferredAppMode != nil && w32.FlushMenuThemes != nil {
		w32.SetPreferredAppMode(theme)
		w32.FlushMenuThemes()
	}
}

// TASKDIALOGCONFIG's flags and its buttons' ids.
const (
	askCanCancel      = 0x0008 // TDF_ALLOW_DIALOG_CANCELLATION
	askOverItsWindow  = 0x1000 // TDF_POSITION_RELATIVE_TO_WINDOW
	askYes, askNo     = 101, 102
	askConfigSize     = 160
	askButtonsInThere = 2
)

// askOverWindow asks over the window, as its own, and waits for the answer;
// letting go of the question keeps the tab.
func askOverWindow(window *application.WebviewWindow, ask TabAsk) bool {
	text := func(words string) uint64 {
		pointer := windows.StringToUTF16Ptr(words)
		askKept = append(askKept, pointer)
		return uint64(uintptr(unsafe.Pointer(pointer)))
	}
	return application.InvokeSyncWithResult(func() bool {
		defer func() { askKept = nil }()
		buttons := packed(int32(askYes), text(ask.Yes), int32(askNo), text(ask.No))
		config := packed(uint32(askConfigSize), uint64(hwndOf(window)), uint64(0), uint32(askCanCancel|askOverItsWindow), uint32(0),
			text(appCaption()), uint64(0), text(ask.Title), text(ask.Detail),
			uint32(askButtonsInThere), uint64(uintptr(unsafe.Pointer(&buttons[0]))), int32(askNo),
			uint32(0), uint64(0), int32(0), uint64(0), uint64(0), uint64(0), uint64(0), uint64(0), uint64(0), uint64(0), uint64(0), uint32(0))
		button, err := w32.TaskDialogIndirect(config)
		runtime.KeepAlive(buttons)
		focusShownPage(window)
		if err != nil {
			log.Printf("tabs: couldn't ask before a tab closes: %v", err)
		}
		return button == askYes
	})
}

// askKept are the question's words while it shows.
var askKept []*uint16

// packed is fields one after another with no room between, as
// TASKDIALOGCONFIG is laid out.
func packed(fields ...any) []byte {
	var out bytes.Buffer
	for _, field := range fields {
		_ = binary.Write(&out, binary.LittleEndian, field)
	}
	return out.Bytes()
}
