// Package sharedweb carries the shared layer's words the server draws pages
// of its own with, in every language they are translated to: read from the
// catalogs themselves, so a translation needs nothing written again. And the
// script such a page and the screens both run.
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

// AppLoginReturn is the page an installed app's login leaves the browser at
// on its person's own computer, which the Leafen app there draws: whether the
// server is to have its answer, and what came of it
// (internal/signinreturn/app_login_page.go), a file a language.
//
//go:embed src/locales/*/appLoginReturn.json
var AppLoginReturn embed.FS

// AppsUnsentMoved is the script by which what the installed apps left in a
// browser as not sent yet follows its server to a new address, a function of
// the names it is kept by (src/appDataKept.ts); lines that are only a comment
// are for who reads it.
//
//go:embed src/appsUnsentMoved.js
var AppsUnsentMoved string
