// Package platformsdk carries the app platform SDK's files `leafen app init`
// writes into a new app: the worker's helper, the screen's module and the
// notes for agents (Apache-2.0, see LICENSE).
package platformsdk

import "embed"

//go:embed LICENSE AGENTS.md worker/host.go.txt ui/leafen.js ui/leafen-doc.js
var Files embed.FS
