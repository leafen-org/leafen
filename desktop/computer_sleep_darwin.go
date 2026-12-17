//go:build darwin && !ios

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit
void leafenWatchComputerSleep(void);
*/
import "C"

import "time"

// computerSleepTellWait is how long the Mac's sleep is held while the app
// tells the servers it goes to sleep (notices_computer_desktop.go): the
// Mac waits for the ones that hear its sleep notice, up to half a minute.
const computerSleepTellWait = 5 * time.Second

// watchComputerSleep has the app hear the Mac's notice that it goes to sleep,
// and tell the servers before it does.
func watchComputerSleep() { C.leafenWatchComputerSleep() }

//export leafenComputerWillSleep
func leafenComputerWillSleep() { menuBarComputer.sleeps(computerSleepTellWait) }
