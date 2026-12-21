//go:build linux && !android

package main

/*
#cgo pkg-config: gtk4 webkitgtk-6.0

#include <stdbool.h>
#include <stdlib.h>

bool leafenSayStop(const char *application, const char *title, const char *why, const char *what, const char *action, const char *close);
*/
import "C"

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
	"unsafe"
)

// The app's window shows web pages it doesn't know — a site embedded in a
// page, an app someone else made — and WebKitGTK keeps them in a sandbox,
// away from the person's files. It makes the sandbox with bubblewrap and user
// namespaces, and ends the app without a word where it can't: Ubuntu 24.04
// and later give namespaces only to the programs an AppArmor profile names,
// which the package brings for the installed app (build/linux/apparmor) and an
// AppImage can't. The app doesn't open such pages without the sandbox: it
// says why, before it opens anything, and what to do.

// sandboxPrograms are what WebKitGTK makes its sandbox with, by the place it
// starts them from and their packages' names.
var sandboxPrograms = []struct{ program, name string }{
	{"/usr/bin/bwrap", "bubblewrap"}, {"/usr/bin/xdg-dbus-proxy", "xdg-dbus-proxy"},
}

// installGuideAddress is the install guide's part on Linux.
const installGuideAddress = "https://github.com/leafen-org/leafen/blob/main/docs/install.md#linux"

// windowStopsHere says whether the app's window can't open on this computer,
// having told the person why and what to do, in a window without any web page
// and in the terminal it was started from.
func windowStopsHere() bool {
	missing := []string{}
	for _, each := range sandboxPrograms {
		if _, err := os.Stat(each.program); err != nil {
			missing = append(missing, each.name)
		}
	}
	if len(missing) == 0 && sandboxStarts() {
		return false
	}
	words := wordsFor("")
	title, why := words.say("fatal.sandboxTitle"), words.say("fatal.sandboxWhy")
	what, action, address := words.say("fatal.sandboxGuide"), words.say("fatal.openInstallGuide"), installGuideAddress
	switch {
	case len(missing) > 0:
		programs := strings.Join(missing, ", ")
		why, what = words.say("fatal.sandboxMissing", "programs", programs), words.say("fatal.sandboxInstall", "programs", programs)
	case appImageFile() != "" && takesDebs():
		what, action, address = words.say("fatal.sandboxDeb"), words.say("update.openDownload"), whatsNewAddress+"/latest"
	}
	fmt.Fprintf(os.Stderr, "%s\n%s\n%s\n%s\n", title, why, what, address)
	said := []*C.char{C.CString(linuxApplicationID()), C.CString(title), C.CString(why), C.CString(what), C.CString(action), C.CString(words.say("caption.close"))}
	defer func() {
		for _, each := range said {
			C.free(unsafe.Pointer(each))
		}
	}()
	if C.leafenSayStop(said[0], said[1], said[2], said[3], said[4], said[5]) {
		_ = exec.Command("xdg-open", address).Run()
	}
	return true
}

// sandboxStarts tries the sandbox's first step, as WebKitGTK takes it. A
// person who turned WebKitGTK's sandbox off themselves, by its own variable,
// is asked nothing here.
func sandboxStarts() bool {
	if os.Getenv("WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS") == "1" {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, sandboxPrograms[0].program, "--unshare-user", "--unshare-pid", "--ro-bind", "/", "/", "--proc", "/proc", "/bin/true").Run() == nil
}

// takesDebs says whether the computer's distribution installs .deb packages:
// Debian, Ubuntu and those made from them.
func takesDebs() bool {
	release, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(release), "\n") {
		name, value, _ := strings.Cut(line, "=")
		if name != "ID" && name != "ID_LIKE" {
			continue
		}
		for _, id := range strings.Fields(strings.Trim(value, `"'`)) {
			if id == "debian" || id == "ubuntu" {
				return true
			}
		}
	}
	return false
}
