//go:build !linux || android

package main

import (
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// newAppWindow makes the app's window; a Linux one first takes its title bar
// (service_window_linux.go).
func newAppWindow(desktop *application.App, options application.WebviewWindowOptions) *application.WebviewWindow {
	return desktop.Window.NewWithOptions(options)
}

// openAddress opens an address by the system's own opener.
func openAddress(address string) error { return application.Get().Browser.OpenURL(address) }

// What lets a second start's press bring the app running in front is a Linux
// desktop's token (app_take_front_linux.go).
func secondStartData() map[string]string { return nil }

func keepFrontToken(map[string]string) {}

func takeFrontToken(*application.WebviewWindow) {}

// applicationDataFolder is where the person's apps keep their data.
func applicationDataFolder() (string, error) { return os.UserConfigDir() }

// prepareWindowLibraries: the system's own web view needs nothing set
// (launch_linux.go).
func prepareWindowLibraries() {}

// windowStopsHere is a Linux computer's that can't keep the window's pages in
// a sandbox (sandbox_linux.go).
func windowStopsHere() bool { return false }

// keepAppImageLauncher is an AppImage's (launch_linux.go).
func keepAppImageLauncher() {}

// linuxApplicationID is a Linux desktop's name for the app (launch_linux.go).
func linuxApplicationID() string { return "" }

// startedProgramPath is the program the app starts itself again by, and
// typedByName the program as a terminal types it; a Linux AppImage's are its
// file's.
func startedProgramPath() (string, error) { return os.Executable() }

func typedByName(program string) string { return program }
