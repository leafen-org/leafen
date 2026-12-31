//go:build linux && !android

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/godbus/dbus/v5"
)

// Linux opens the app at login from the person's autostart folder (the
// freedesktop autostart standard), behind its window.
func autostartFile() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "autostart", linuxApplicationID()+".desktop"), nil
}

func loginItemState() string {
	path, err := autostartFile()
	if err != nil {
		return "unavailable"
	}
	if _, err := os.Stat(path); err == nil {
		return "on"
	}
	return "off"
}

func setLoginItem(on bool) error {
	path, err := autostartFile()
	if err != nil {
		return err
	}
	if !on {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	program, err := installedProgramPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	entry := "[Desktop Entry]\nType=Application\nName=Leafen\nIcon=" + linuxApplicationID() + "\n" + loginItemExec(program) +
		"\nX-GNOME-Autostart-enabled=true\n"
	return os.WriteFile(path, []byte(entry), 0o600)
}

// loginItemExec is the login item's line that opens the program.
func loginItemExec(program string) string {
	return "Exec=" + desktopEntryWord(program) + " --background"
}

// keepLoginItem has the login item, where it is on, open the AppImage where it
// is now. A program that manages AppImages moves the file to a folder of its
// own, and the item would open nothing with its switch still on. Only the line
// Leafen wrote is changed.
func keepLoginItem(image string) {
	path, err := autostartFile()
	if err != nil {
		return
	}
	item, err := os.ReadFile(path)
	if err != nil {
		return
	}
	lines := strings.Split(string(item), "\n")
	for index, line := range lines {
		if strings.HasPrefix(line, "Exec=") && strings.HasSuffix(line, " --background") {
			lines[index] = loginItemExec(image)
		}
	}
	keepFile(path, []byte(strings.Join(lines, "\n")))
}

// onBatteryPower says whether no power adapter feeds the computer, as the
// kernel has it; a computer without one, a desktop's, isn't on battery.
func onBatteryPower() bool {
	supplies, _ := filepath.Glob("/sys/class/power_supply/*")
	mains := false
	for _, supply := range supplies {
		if kind, _ := os.ReadFile(filepath.Join(supply, "type")); strings.TrimSpace(string(kind)) != "Mains" {
			continue
		}
		mains = true
		if online, _ := os.ReadFile(filepath.Join(supply, "online")); strings.TrimSpace(string(online)) == "1" {
			return false
		}
	}
	return mains
}

// keepAwake keeps the computer from sleeping: by the desktop's session
// manager (GNOME's, which others answer for too), whose own idle timer then
// leaves it awake, and by logind's lock where there is none. The display
// still sleeps.
type keepAwake struct {
	session *dbus.Conn
	lock    *os.File
}

// inhibitSuspend is the session manager's flag for "not to sleep"; its flag
// for the idle display is left out.
const inhibitSuspend = uint32(4)

func (awake *keepAwake) hold(reason string) error {
	if awake.session != nil || awake.lock != nil {
		return nil
	}
	if session, err := dbus.ConnectSessionBus(); err == nil {
		var cookie uint32
		manager := session.Object("org.gnome.SessionManager", "/org/gnome/SessionManager")
		if manager.Call("org.gnome.SessionManager.Inhibit", 0, linuxApplicationID(), uint32(0), reason, inhibitSuspend).Store(&cookie) == nil {
			// Held for as long as this connection lasts.
			awake.session = session
			return nil
		}
		session.Close()
	}
	system, err := dbus.ConnectSystemBus()
	if err != nil {
		return err
	}
	defer system.Close()
	if awake.lock = holdSleep(system, "block", reason); awake.lock == nil {
		return errors.New("this computer gives no lock on its sleep")
	}
	return nil
}

func (awake *keepAwake) release() {
	if awake.session != nil {
		awake.session.Close()
		awake.session = nil
	}
	if awake.lock != nil {
		awake.lock.Close()
		awake.lock = nil
	}
}
