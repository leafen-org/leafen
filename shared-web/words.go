// Package sharedweb carries the shared layer's words the server draws pages
// of its own with, in every language they are translated to: read from the
// catalogs themselves, so a translation needs nothing written again.
package sharedweb

import "embed"

// SignInReturn is the page a login at another service comes back to in
// another browser than it was started in (internal/signinreturn), a file a
// language: src/locales/<language>/signInReturn.json.
//
//go:embed src/locales/*/signInReturn.json
var SignInReturn embed.FS

// SignInEnded is how such a login went, as the short page it comes back to
// says it, a file a language: src/locales/<language>/signInEnded.json.
//
//go:embed src/locales/*/signInEnded.json
var SignInEnded embed.FS
