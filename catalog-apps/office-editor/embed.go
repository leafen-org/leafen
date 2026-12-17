// Package officeeditor carries the office's Word, Excel and PowerPoint
// engine package into the program: its manifest, its screen (ui/, WordCraft,
// GridCraft and DeckCraft in ui/vendor) and its blank documents
// (templates/), which the office serves as its own (internal/drive
// engine_packages.go) and opens a page's Word, Excel and PowerPoint files
// with. What this folder holds beside the package — the builds' scripts and
// this README — stays out.
package officeeditor

import "embed"

// Files are the package files at the paths the package gives them.
//
//go:embed leafen-app.json ui templates
var Files embed.FS
