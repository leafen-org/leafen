// Package docs carries the guides Leafen's server serves itself, so an agent
// building for a server reads the guide of that server's version, before
// the public one is updated: the app platform's (internal/platform's
// /a/_platform/guide).
package docs

import _ "embed"

// PlatformApps is platform-apps.md, building an app for the app platform.
//
//go:embed platform-apps.md
var PlatformApps []byte
