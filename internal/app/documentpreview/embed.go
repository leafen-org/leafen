// Package documentpreview carries Leafen's file preview page and its light
// view into the program: the documents serve the page for a pressed Word,
// Excel, PowerPoint or PDF file (internal/app document_preview_frame.go), and
// the office's Word, Excel and PowerPoint engine package carries the light
// view — the files named light* and the engines in vendor/ — as its own, the
// view it reads a file with where it doesn't edit it (leafen-drive/drive
// engine_packages.go). It keeps to its files, so either reads them without
// the other's code.
package documentpreview

import "embed"

// Files are the preview's files at their names in this folder.
//
//go:embed *.html *.js *.css vendor vendor/noble-*/_*.js
var Files embed.FS
