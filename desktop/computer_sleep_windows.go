//go:build windows

package main

import "time"

// computerSleepTellWait is how long a suspend is held while the app tells the
// servers the computer goes to sleep (notices_computer_desktop.go): Windows
// gives an app about two seconds to answer it.
const computerSleepTellWait = 1500 * time.Millisecond

// watchComputerSleep: Windows tells the app's windows of a suspend, which the
// app hears where it hears their messages (login_launch_windows.go).
func watchComputerSleep() {}
