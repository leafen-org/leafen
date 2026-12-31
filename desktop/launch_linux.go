//go:build linux && !android

package main

/*
#cgo pkg-config: glib-2.0

#include <stdlib.h>
#include <glib.h>

void leafenShareWithPages(const char *folder);
*/
import "C"

import (
	"errors"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unsafe"
)

// How the Linux app stands on the computer it runs on: installed as a
// package, or run as an AppImage, one file that carries the libraries its
// window needs (scripts/package-desktop-linux.mjs).

// linuxApplicationID is the name a Linux desktop knows the app's windows and
// its launcher by; a development build pointed at other data has its own, and
// with it its pages' storage (local_data.go).
func linuxApplicationID() string {
	if digest := dataDigest(); digest != "" {
		return signInReturnScheme + ".dev" + digest
	}
	return signInReturnScheme
}

// appImageFile is the AppImage this program runs from, "" for a package's: an
// AppImage's program is in a folder that is there only while it runs.
func appImageFile() string {
	if os.Getenv("APPDIR") == "" {
		return ""
	}
	return os.Getenv("APPIMAGE")
}

// installedProgramPath is the program to start the app again by: the AppImage
// itself, or the package's.
func installedProgramPath() (string, error) {
	if image := appImageFile(); image != "" {
		return image, nil
	}
	return os.Executable()
}

// desktopEntryWord is a word of a launcher's Exec line.
func desktopEntryWord(word string) string {
	if !strings.ContainsAny(word, " \t\"'\\><~|&;$*?#()`%") {
		return word
	}
	quoted := strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", "$", `\\$`, "%", "%%").Replace(word)
	return `"` + quoted + `"`
}

// prepareWindowLibraries has the window's libraries find what they need
// before any of them starts. What they alone read goes to the C library's
// environment and not to Go's, which the programs the app starts — a browser,
// an agent — get theirs from: an AppImage's libraries are no one else's.
func prepareWindowLibraries() {
	// A message box has the app's name on it, not its id.
	name := C.CString("Leafen")
	defer C.free(unsafe.Pointer(name))
	C.g_set_application_name(name)
	if folder := os.Getenv("APPDIR"); folder != "" && appImageFile() != "" {
		libraries := filepath.Join(folder, "usr", "lib")
		share := filepath.Join(folder, "usr", "share")
		others := os.Getenv("XDG_DATA_DIRS")
		if others == "" {
			others = "/usr/local/share:/usr/share"
		}
		// The computer's own themes and desktop settings come first, so that
		// the window looks as its others do.
		setWindowEnvironment("XDG_DATA_DIRS", others+":"+share)
		setWindowEnvironment("GSETTINGS_SCHEMA_DIR", filepath.Join(share, "leafen", "schemas"))
		setWindowEnvironment("GTK_PATH", filepath.Join(libraries, "gtk-4.0"))
		setWindowEnvironment("GDK_PIXBUF_MODULE_FILE", filepath.Join(libraries, "gdk-pixbuf-2.0", "loaders.cache"))
		setWindowEnvironment("GIO_EXTRA_MODULES", filepath.Join(libraries, "gio", "modules"))
		setWindowEnvironment("GST_PLUGIN_SYSTEM_PATH_1_0", filepath.Join(libraries, "gstreamer-1.0"))
		setWindowEnvironment("GST_PLUGIN_SCANNER_1_0", filepath.Join(libraries, "gstreamer-1.0", "gst-plugin-scanner"))
		setWindowEnvironment("WEBKIT_INJECTED_BUNDLE_PATH", filepath.Join(libraries, "webkitgtk-6.0", "injected-bundle"))
		// WebKit's library has its helpers' folder written into it, in an
		// AppImage as one beside it (scripts/package-desktop-linux.mjs).
		if err := os.Chdir(libraries); err != nil {
			log.Printf("app start: the AppImage's libraries aren't where they were: %v", err)
		}
		cFolder := C.CString(folder)
		defer C.free(unsafe.Pointer(cFolder))
		C.leafenShareWithPages(cFolder)
	}
}

func setWindowEnvironment(name, value string) {
	cName, cValue := C.CString(name), C.CString(value)
	defer C.free(unsafe.Pointer(cName))
	defer C.free(unsafe.Pointer(cValue))
	C.setenv(cName, cValue, 1)
}

// keepAppImageLauncher has the desktop know an AppImage as it knows an
// installed app — its icon, its name in the launcher, and leafen: links
// opening in it — by a launcher of the person's own, which follows the file
// where it is moved, as opening at login does. A package brings its own, and
// so does a program that manages AppImages.
func keepAppImageLauncher() {
	image := appImageFile()
	if image == "" || dataDigest() != "" {
		return
	}
	id := linuxApplicationID()
	if _, err := os.Stat(filepath.Join("/usr/share/applications", id+".desktop")); err == nil {
		return
	}
	keepLoginItem(image)
	data, err := userDataFolder()
	if err != nil {
		return
	}
	place := filepath.Join(data, "applications", id+".desktop")
	if launcherOfAnother(place, image) {
		return
	}
	carried := filepath.Join(os.Getenv("APPDIR"), "usr", "share")
	launcher, err := os.ReadFile(filepath.Join(carried, "applications", id+".desktop"))
	if err != nil {
		return
	}
	lines := strings.Split(string(launcher), "\n")
	for index, line := range lines {
		if strings.HasPrefix(line, "Exec=") {
			lines[index] = "Exec=" + desktopEntryWord(image) + " %u"
		}
	}
	lines = append(lines[:len(lines)-1], "TryExec="+image, "")
	changed := keepFile(place, []byte(strings.Join(lines, "\n")))
	icon := filepath.Join("icons", "hicolor", "256x256", "apps", id+".png")
	if picture, err := os.ReadFile(filepath.Join(carried, icon)); err == nil {
		keepFile(filepath.Join(data, icon), picture)
	}
	if changed {
		if program, err := exec.LookPath("update-desktop-database"); err == nil {
			_ = exec.Command(program, filepath.Join(data, "applications")).Run()
		}
	}
}

// launcherOfAnother says whether a launcher that opens this AppImage was made
// by a program that manages AppImages. It is under the same name, and holds
// what the person chose there and the way to remove the app, so it stays as
// it is. Leafen's own has a TryExec line, which such a program leaves out.
func launcherOfAnother(path, image string) bool {
	launcher, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	opens := false
	for _, line := range strings.Split(string(launcher), "\n") {
		if strings.HasPrefix(line, "TryExec=") {
			return false
		}
		if strings.HasPrefix(line, "Exec=") && (strings.Contains(line+" ", image+" ") || strings.Contains(line, image+`"`)) {
			opens = true
		}
	}
	return opens
}

// keepFile writes a file where it holds something else, and says whether it
// did.
func keepFile(path string, content []byte) bool {
	if kept, err := os.ReadFile(path); err == nil && string(kept) == string(content) {
		return false
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if os.MkdirAll(filepath.Dir(path), 0o755) != nil {
		return false
	}
	return os.WriteFile(path, content, 0o644) == nil
}

// applicationDataFolder is where the person's apps keep their data.
func applicationDataFolder() (string, error) { return userDataFolder() }

// userDataFolder is the person's own data folder (XDG_DATA_HOME).
func userDataFolder() (string, error) {
	if folder := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(folder) {
		return folder, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share"), nil
}

// startedProgramPath is the program the app starts itself again by.
func startedProgramPath() (string, error) { return installedProgramPath() }

// typedByName is the program as a terminal types it: by its name alone where
// the package put it among the computer's commands, an AppImage by its file.
func typedByName(program string) string {
	if image := appImageFile(); image != "" {
		return image
	}
	if command, err := exec.LookPath(desktopProgram); err == nil {
		if found, err := filepath.EvalSymlinks(command); err == nil && found == program {
			return desktopProgram
		}
	}
	return program
}
