//go:build leafen_devweb

package platformweb

import (
	"fmt"
	"os"
	"path/filepath"
)

// For development only. A server built with the tag leafen_devweb serves the
// platform's frame from the folder LEAFEN_DEV_PLATFORM_WEB_DIST names (a
// tree's platform-web/dist) instead of the one it embeds, reading each file
// when it is asked for: a change to the platform's frame shows after a fresh
// `vite build` and a reload, with no Go build and no server restart. Left
// unset, the server serves the build it embeds, as a release build does.
//
// Release builds are made without the tag: this file is not compiled into
// them, so they serve only what they embed and never read the variable.

const devWebDistVariable = "LEAFEN_DEV_PLATFORM_WEB_DIST"

func init() {
	folder := os.Getenv(devWebDistVariable)
	if folder == "" {
		return
	}
	absolute, err := filepath.Abs(folder)
	if err == nil {
		_, err = os.Stat(filepath.Join(absolute, "index.html"))
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "leafen: development platform web build: %s=%s holds no web build: %v\n", devWebDistVariable, folder, err)
		os.Exit(2)
	}
	diskDist = os.DirFS(absolute)
	fmt.Fprintf(os.Stderr, "leafen: development platform web build: serving the platform's web files from %s\n", absolute)
}
