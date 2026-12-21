//go:build linux && !android

package main

import (
	"log"
	"os"
	"syscall"
	"time"

	"github.com/godbus/dbus/v5"
)

// computerSleepTellWait is how long the computer's sleep is held while the
// app tells the servers it goes to sleep (notices_computer_desktop.go):
// logind waits five seconds at most for the apps that ask it to.
const computerSleepTellWait = 3 * time.Second

// watchComputerSleep has the app hear logind's word that the computer goes to
// sleep, held by a delay lock until the app has told the servers; Wails says
// when it woke (notices_watch_desktop.go).
func watchComputerSleep() {
	system, err := dbus.ConnectSystemBus()
	if err != nil {
		log.Printf("computer sleep: the system bus isn't there: %v", err)
		return
	}
	if err := system.AddMatchSignal(dbus.WithMatchSender("org.freedesktop.login1"), dbus.WithMatchObjectPath("/org/freedesktop/login1"),
		dbus.WithMatchInterface("org.freedesktop.login1.Manager"), dbus.WithMatchMember("PrepareForSleep")); err != nil {
		system.Close()
		return
	}
	heard := make(chan *dbus.Signal, 4)
	system.Signal(heard)
	go func() {
		held := holdSleep(system, "delay", "Leafen tells its servers the computer goes to sleep")
		for signal := range heard {
			if len(signal.Body) == 0 {
				continue
			}
			if sleeps, _ := signal.Body[0].(bool); sleeps {
				menuBarComputer.sleeps(computerSleepTellWait)
				if held != nil {
					held.Close()
					held = nil
				}
			} else {
				held = holdSleep(system, "delay", "Leafen tells its servers the computer goes to sleep")
			}
		}
	}()
}

// holdSleep takes one of logind's locks on the computer's sleep — "delay"
// puts it off a moment, "block" keeps the computer awake — held until the
// file it gives is closed; nil where logind gives none.
func holdSleep(system *dbus.Conn, mode, why string) *os.File {
	var lock dbus.UnixFD
	manager := system.Object("org.freedesktop.login1", "/org/freedesktop/login1")
	if err := manager.Call("org.freedesktop.login1.Manager.Inhibit", 0, "sleep", "Leafen", why, mode).Store(&lock); err != nil {
		return nil
	}
	syscall.CloseOnExec(int(lock))
	return os.NewFile(uintptr(lock), "sleep lock")
}
