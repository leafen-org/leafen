// Package officeweb carries Leafen Drive's office screens — the kinds' homes
// and the editors' pages, the web app in this folder, sharing none of the
// documents' or the drive's screens — into the server, which serves them
// under /office/ (internal/drive), as the web package carries the documents'
// screens.
// `npm run build` here makes the build (dist/). A tree without one still
// builds the server: the office's pages then say the build isn't there.
package officeweb

import (
	"embed"
	"io/fs"
)

// assets holds the build, when the tree has one, and the page served in its
// place when it hasn't (missingBuildPage). The one pattern names both, so it
// always matches a file: a pattern that matches nothing stops the Go build,
// and dist/ is made by the web build, never kept in the repository.
//
//go:embed all:dist*
var assets embed.FS

const missingBuildPage = "dist-missing.html"

// diskDist is nil in every build but a development one: a server built with
// the tag leafen_devweb (embed_devweb.go) sets it to the office's build a
// developer's tree has on disk. Release builds carry no such tag, so they
// always serve the build they embed.
var diskDist fs.FS

// Dist is the office's web build, or nil when this server was built from a
// tree without one.
func Dist() fs.FS {
	if diskDist != nil {
		return diskDist
	}
	if _, err := fs.Stat(assets, "dist/index.html"); err != nil {
		return nil
	}
	dist, err := fs.Sub(assets, "dist")
	if err != nil {
		panic(err)
	}
	return dist
}

// MissingBuildPage is the page the office's pages are answered with when the
// server holds no build of them.
func MissingBuildPage() []byte {
	page, err := assets.ReadFile(missingBuildPage)
	if err != nil {
		panic(err)
	}
	return page
}
