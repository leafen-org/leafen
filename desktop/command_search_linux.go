//go:build linux && !android

package main

import (
	"context"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// The Linux app's command search key, Ctrl+Shift+K or the one chosen. On an
// X11 session the app takes it from the X server, which refuses one another
// app holds. On Wayland no app takes keys itself: the desktop's portal for
// them asks the person, in a window of the desktop's own, which keys an app
// may have, so the app asks it only for a key the person chose in its
// settings, never unasked as it starts; a desktop without that portal (GNOME
// before 48) gives none. Until it has a key, the tray's icon opens the search
// (BackgroundState.KeyRefused).

// hotKeyCodes are the keys the setting may name, by the names the windowing
// layer knows them by.
var hotKeyCodes = map[string]string{
	"space": "space", "return": "enter", "backspace": "backspace", "delete": "delete",
	"left": "left", "up": "up", "right": "right", "down": "down",
	";": ";", "=": "=", ",": ",", "-": "-", ".": ".", "/": "/", "`": "`", "[": "[", "\\": "\\", "]": "]", "'": "'",
}

func init() {
	for c := 'a'; c <= 'z'; c++ {
		hotKeyCodes[string(c)] = string(c)
	}
	for c := '0'; c <= '9'; c++ {
		hotKeyCodes[string(c)] = string(c)
	}
	for n := 1; n <= 12; n++ {
		name := "f" + strconv.Itoa(n)
		hotKeyCodes[name] = name
	}
}

// commandSearchKeyHeld is the key held now, as the windowing layer names it.
var commandSearchKeyHeld struct {
	mu  sync.Mutex
	key string
}

// setCommandSearchKey takes the key for the app, or gives it back; false when
// it can't be had.
func setCommandSearchKey(key hotKey, on bool) bool {
	held := &commandSearchKeyHeld
	held.mu.Lock()
	defer held.mu.Unlock()
	shortcuts := application.Get().GlobalShortcut
	name := ""
	if on {
		parts := []string{}
		for _, part := range []struct {
			with bool
			name string
		}{{key.control, "ctrl"}, {key.option, "alt"}, {key.shift, "shift"}} {
			if part.with {
				parts = append(parts, part.name)
			}
		}
		name = strings.Join(append(parts, hotKeyCodes[key.key]), "+")
	}
	if name == held.key {
		return true
	}
	if on && !commandSearchKeyCanBeHad() {
		return false
	}
	before := held.key
	if before != "" {
		_ = shortcuts.Unregister(before)
		held.key = ""
	}
	if !on {
		return true
	}
	if shortcuts.Register(name, func() { commandSearchPressed(false) }) == nil {
		held.key = name
		return true
	}
	if before != "" && shortcuts.Register(before, func() { commandSearchPressed(false) }) == nil {
		held.key = before
	}
	return false
}

// commandSearchKeyCanBeHad says whether a key may be asked for now: on X11
// always, on Wayland once the person chose one, where the desktop has the
// portal for it.
func commandSearchKeyCanBeHad() bool {
	if !onWayland() {
		return true
	}
	desktopBackground.mu.Lock()
	chosen := desktopBackground.settings.CommandSearchShortcut != ""
	desktopBackground.mu.Unlock()
	return chosen && shortcutsPortal()
}

// onWayland says whether the desktop's session is Wayland's.
func onWayland() bool {
	if session := os.Getenv("XDG_SESSION_TYPE"); session == "wayland" || session == "x11" {
		return session == "wayland"
	}
	return os.Getenv("WAYLAND_DISPLAY") != ""
}

// shortcutsPortal says whether the desktop has the portal apps ask for keys.
var shortcutsPortal = sync.OnceValue(func() bool {
	session, err := dbus.SessionBus()
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var version dbus.Variant
	portal := session.Object("org.freedesktop.portal.Desktop", "/org/freedesktop/portal/desktop")
	return portal.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0, "org.freedesktop.portal.GlobalShortcuts", "version").Store(&version) == nil
})

// pointerScreen: on X11 the screen the window is on; on Wayland the desktop
// places windows itself, and the app is told nothing.
func pointerScreen(window *application.WebviewWindow) (screenUnderPointer, bool) {
	if onWayland() {
		return screenUnderPointer{}, false
	}
	screen, err := window.GetScreen()
	if err != nil || screen == nil || screen.WorkArea.Width <= 0 {
		return screenUnderPointer{}, false
	}
	area := screenBox{screen.WorkArea.X, screen.WorkArea.Y, screen.WorkArea.Width, screen.WorkArea.Height}
	return screenUnderPointer{middle: area, work: area, scale: 1, height: window.Height()}, true
}

// placeWindow puts the window at place.
func placeWindow(window *application.WebviewWindow, place screenBox) {
	window.SetSize(place.width, place.height)
	window.SetPosition(place.x, place.y)
}
