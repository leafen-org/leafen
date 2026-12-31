// Package platformsdk carries the app platform SDK's files `leafen app init`
// writes into a new app: the worker's helper, the screen's module and the
// notes for agents (Apache-2.0, see LICENSE).
package platformsdk

import (
	"embed"
	"strings"
)

//go:embed LICENSE AGENTS.md worker/*.go.txt ui/leafen.js ui/leafen-doc.js ui/leafen-room.js
var Files embed.FS

// Paths are the names of the files here by where an app keeps each. The
// worker's end in .txt here alone: they are built with an app's own code, and
// are no part of Leafen's.
func Paths() map[string]string {
	paths := map[string]string{}
	for _, folder := range []string{".", "worker", "ui"} {
		entries, _ := Files.ReadDir(folder)
		for _, entry := range entries {
			if name := strings.TrimPrefix(folder+"/"+entry.Name(), "./"); !entry.IsDir() {
				paths[strings.TrimSuffix(name, ".txt")] = name
			}
		}
	}
	return paths
}
