//go:build (!darwin || ios) && !windows

package main

import (
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// A phone has no login item; Linux opens the app at login with
// "--background" (background_linux.go).
const windowWaitsForLaunch = false

func watchLoginLaunch() {}

func openedAtLogin() bool { return len(os.Args) > 1 && os.Args[1] == "--background" }

func windowsOptions() application.WindowsOptions { return application.WindowsOptions{} }
