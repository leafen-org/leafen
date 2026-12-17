//go:build leafen_devdrive

package drive

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// For development only. A drive built with the tag leafen_devdrive serves the
// Word, Excel and PowerPoint engines from the folder LEAFEN_DEV_OFFICE_ENGINE
// names — a tree's catalog-apps/office-editor, its ui/ as the package's —
// when it is set, so the editors can be tried on a development server
// without building the program again. Release builds carry no such tag.
func init() {
	folder := os.Getenv("LEAFEN_DEV_OFFICE_ENGINE")
	if folder == "" {
		return
	}
	absolute, err := filepath.Abs(folder)
	if err == nil {
		_, err = os.Stat(filepath.Join(absolute, "ui", "craft-host.js"))
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "leafen: development office engines: LEAFEN_DEV_OFFICE_ENGINE=%s holds no Word, Excel and PowerPoint engines: %v\n", folder, err)
		os.Exit(2)
	}
	// As a package's hash does, the name changes with the files, which browsers keep for good.
	sum := sha256.New()
	_ = fs.WalkDir(os.DirFS(absolute), ".", func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			if info, err := entry.Info(); err == nil {
				fmt.Fprintf(sum, "%s|%d|%d\n", path, info.Size(), info.ModTime().UnixNano())
			}
		}
		return nil
	})
	devEngine = &enginePackage{Version: "dev", Hash: fmt.Sprintf("dev-%x", sum.Sum(nil)[:8]), Files: os.DirFS(absolute)}
	fmt.Fprintf(os.Stderr, "leafen: development office engines: serving %s\n", absolute)
}
