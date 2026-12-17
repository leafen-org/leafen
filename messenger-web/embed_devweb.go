//go:build leafen_devweb

package messengerweb

import (
	"fmt"
	"os"
	"path/filepath"
)

// For development only. A server built with the tag leafen_devweb serves the
// messenger's web build from the folder LEAFEN_DEV_MESSENGER_WEB_DIST names
// (a tree's messenger-web/dist) instead of the one it embeds, reading each
// file when it is asked for: a change to the messenger's screens shows after
// a fresh `vite build` and a reload, with no Go build and no server restart.
// Left unset, the server serves the build it embeds, as a release build does.
//
// Release builds are made without the tag: this file is not compiled into
// them, so they serve only what they embed and never read the variable.

const devWebDistVariable = "LEAFEN_DEV_MESSENGER_WEB_DIST"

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
		fmt.Fprintf(os.Stderr, "leafen: development messenger web build: %s=%s holds no web build: %v\n", devWebDistVariable, folder, err)
		os.Exit(2)
	}
	diskDist = os.DirFS(absolute)
	fmt.Fprintf(os.Stderr, "leafen: development messenger web build: serving the messenger's web files from %s\n", absolute)
}
