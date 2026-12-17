// Package hwpviewer carries the office's Hangul engine into the program: the
// package files of Hangul Documents — its manifest, its screen (ui/, rhwp
// and rhwp-studio in ui/vendor) and its blank document (templates/) — which
// the office serves as its own (internal/drive engine_packages.go) and opens
// a page's HWP and HWPX files with. What this folder holds beside the
// package — the builds' scripts, the studio's bridge sources and this
// README — stays out.
package hwpviewer

import "embed"

// Files are the package files at the paths the package gives them.
//
//go:embed leafen-app.json ui templates
var Files embed.FS
