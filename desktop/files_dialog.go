//go:build !ios && !android

package main

import (
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// chooseSavePath asks where the file goes with the system's save dialog, ""
// when the person closed it without choosing. On Windows the dialog is the
// asking page's window's own, over it: one with no owner opened as the app
// started again — an export's download picked up where the app had quit —
// stood behind the window shown after it, out of sight, the export saying
// "다운로드 중…" (seen 2026-12-06). A Mac's opens over the app as before.
func chooseSavePath(name string, caller application.Window) (string, error) {
	dialog := application.Get().Dialog.SaveFile().
		SetFilename(name).
		CanCreateDirectories(true)
	if owner := dialogOwner(caller); owner != nil && runtime.GOOS == "windows" {
		dialog.AttachToWindow(owner)
	}
	// Windows' save window shows a name without an ending it knows (".zip")
	// and adds back only the chosen type's: with no type, "All Files (*.*)",
	// a Markdown & CSV export was saved with no ".zip" (2026-12-02). The
	// name's own ending is offered as its type, as the PDF's print is
	// (print_file_windows.go), which ends the name with it.
	if extension := savedFileExtension(name); runtime.GOOS == "windows" && extension != "" {
		dialog.AddFilter(strings.ToUpper(extension)+" (*."+extension+")", "*."+extension)
	}
	return chosenPath(dialog.PromptForSingleSelection())
}

// dialogOwner is the window a page's dialog stands over: the window its tab
// shows in — a tab's own window never shows — or its own.
func dialogOwner(caller application.Window) application.Window {
	if caller == nil {
		return nil
	}
	return application.InvokeSyncWithResult(func() application.Window {
		if frame, _ := desktopTabs.frameOf(caller); frame != nil && frame.window != nil {
			return frame.window
		}
		return caller
	})
}

var savedFileEnding = regexp.MustCompile(`^[A-Za-z0-9]{1,8}$`)

// savedFileExtension is a file name's ending without its dot, "" for none.
func savedFileExtension(name string) string {
	extension := strings.TrimPrefix(filepath.Ext(name), ".")
	if !savedFileEnding.MatchString(extension) {
		return ""
	}
	return strings.ToLower(extension)
}

// finishSave has nothing more to do: the file is where the person chose.
func finishSave(string) error { return nil }

// chooseFolder asks for a folder with the system's open dialog, "" when the
// person closed it without choosing.
func chooseFolder(title string) (string, error) {
	return chosenPath(application.Get().Dialog.OpenFile().
		SetTitle(title).
		CanChooseDirectories(true).
		CanChooseFiles(false).
		CanCreateDirectories(true).
		PromptForSingleSelection())
}

// chosenPath is a file dialog's answer: Windows' dialogs say a closed one as
// an error (Wails v3.1.0's "cancelled by user", which it keeps unexported),
// which is no failure but nothing chosen, as the Mac's dialogs say it.
func chosenPath(path string, err error) (string, error) {
	if err != nil && strings.HasPrefix(err.Error(), "cancelled") {
		return "", nil
	}
	return path, err
}
