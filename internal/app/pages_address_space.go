package app

import (
	"slices"
	"strings"
)

// Everything of the pages has its address under the pages' own, /pages, as
// each of the server's apps has its own under its name, while the root's
// addresses the pages had before go on answering where they are: a page at
// /pages/<ID> as at /p/<ID>, Home at /pages/home as at /home, a site at
// /pages/site/<slug> as at /site/<slug>, and the Notion-compatible APIs at
// /pages/v1, /pages/admin/v1 and /pages/mcp as at /v1, /admin/v1 and /mcp
// (pages_compatibility_doors.go). This file decides both sides of it: what
// an address under /pages/ stands for (pagesAddressAtRoot), read in front of
// every route, and the form the server makes the pages' addresses in
// (pagesAddress), which every link, notice, mail and answer the server makes
// goes through: under /pages/. What the server keeps stays in the root's
// form, which it reads in either, and the root's addresses go on opening —
// the app takes a screen opened at one to its address under /pages/.
//
// The words right under /pages/ are never a page's ID: /pages/home is Home,
// whatever page might have the ID "home", which its /p/ address opens.
// web/src/lib/pagesAddressSpace.mjs reads the same words;
// scripts/check-web-app-boundaries.mjs keeps the two lists one.

// pagesPlaces are the words right under /pages/ that name one of the pages'
// places, each standing for the root's address of the same name: Home, the
// lists and screens, and the kinds of public link.
var pagesPlaces = []string{"home", "my-tasks", "library", "people", "trash", "settings", "developers", "join",
	"workspace", "database", "apps", "site", "share", "form", "view", "app-guest"}

// pagesHeldWords are words right under /pages/ that are no page's ID either:
// the doors' (pages_compatibility_doors.go) and those held for what the
// pages may put there, the root's own that stay at the root among them. An
// address at one no door answers names nothing.
var pagesHeldWords = []string{"v1", "mcp", "admin", "p", "pages", "api", "account", "server", "setup", "login",
	"signup", "device", "oauth", "a", "assets", "search", "inbox", "new", "templates", "help"}

// pagesWord says whether the first part of what follows /pages/ in an
// address is one of the pages' words rather than a page's ID.
func pagesWord(rest string) bool {
	word, _, _ := strings.Cut(rest, "/")
	if end := strings.IndexAny(word, "?#"); end >= 0 {
		word = word[:end]
	}
	return word == "" || word == "." || word == ".." || slices.Contains(pagesPlaces, word) || slices.Contains(pagesHeldWords, word)
}

// pagesAddressPrefix is how an escaped address under /pages/ is read as the
// root's: the prefix it begins with and the one standing in its place —
// /pages/<ID> a page's, "/pages/" for "/p/"; /pages/<place>/… the place's,
// "/pages" for "" — or two empty strings where it stands for none of the
// root's: the pages' entrance itself, a door's (pagesDoorAt), a held word's,
// and anything below a page's ID.
func pagesAddressPrefix(escaped string) (from, to string) {
	rest, under := strings.CutPrefix(escaped, PagesEntrancePath+"/")
	if !under || rest == "" {
		return "", ""
	}
	word, below, _ := strings.Cut(rest, "/")
	switch {
	case slices.Contains(pagesPlaces, word):
		return PagesEntrancePath, ""
	case pagesWord(word) || below != "":
		return "", ""
	}
	return PagesEntrancePath + "/", pagePathPrefix
}

// pagesAddressAtRoot is the root's address an address under /pages/ stands
// for, or "" for one standing for none (pagesAddressPrefix).
func pagesAddressAtRoot(path string) string {
	from, to := pagesAddressPrefix(path)
	if from == "" {
		return ""
	}
	return to + strings.TrimPrefix(path, from)
}

// pagePathPrefix leads a page's address in the form the server makes it.
const pagePathPrefix = "/p/"

// pagesPagePrefixes lead the part of an address that names a page, in either
// form: the root's /p/, and /pages/ where no word of the pages follows it
// (pagesWord).
var pagesPagePrefixes = []string{pagePathPrefix, PagesEntrancePath + "/"}

// pagesPageAt is the part of a path that names a page, after /p/ or after
// /pages/ where no word follows (pagesWord), and whether it names one; the
// part runs to the path's end, its query or its anchor as the path has them.
func pagesPageAt(path string) (string, bool) {
	if part, named := strings.CutPrefix(path, pagePathPrefix); named {
		return part, true
	}
	if part, named := strings.CutPrefix(path, PagesEntrancePath+"/"); named && !pagesWord(part) {
		return part, true
	}
	return "", false
}

// pagesPageIndex is where, in a link, the first page address's ID starts —
// after /p/ in any case, or after /pages/ where no word follows it — and
// -1 for a link naming none, for readers that find a page's address inside a
// whole link (https://host/p/ID).
func pagesPageIndex(link string) int {
	found := -1
	for _, prefix := range []string{pagePathPrefix, strings.ToUpper(pagePathPrefix)} {
		if at := strings.Index(link, prefix); at >= 0 && (found < 0 || at+len(prefix) < found) {
			found = at + len(prefix)
		}
	}
	prefix := PagesEntrancePath + "/"
	for from := 0; ; {
		at := strings.Index(link[from:], prefix)
		if at < 0 {
			break
		}
		start := from + at + len(prefix)
		if !pagesWord(link[start:]) {
			if found < 0 || start < found {
				found = start
			}
			break
		}
		from = start
	}
	return found
}

// pagesAddress is a path of the pages, written as the root's address — a
// page's /p/<ID>, /home, /settings?section=…, /site/<slug> —, in the form
// the server makes the pages' addresses in: under /pages/, /pages/<ID>,
// /pages/home, /pages/settings?section=…, /pages/site/<slug>. Every address
// of the pages the server hands out goes through it: links in notices and
// mails, the MCP's and the Notion-compatible API's urls, the addresses public
// links and exports carry. What the server keeps — a notice's target, a link
// in a page's text, a key a notice is grouped by — stays in the root's form,
// which it reads in either (pagesPageAt), and goes out through it as well
// (pagesAddressOf). Only the pages' paths move, and only where the address
// under /pages/ is read back as the same (pagesAddressAtRoot): a service's,
// /account's or /server's stay as they are, as does the /p/ address of a page
// whose ID is one of the pages' words (pagesWord) and anything below a page's
// ID; one already under /pages/ is as it is.
func pagesAddress(rootPath string) string {
	path, rest := rootPath, ""
	if end := strings.IndexAny(rootPath, "?#"); end >= 0 {
		path, rest = rootPath[:end], rootPath[end:]
	}
	moved := ""
	if id, page := strings.CutPrefix(path, pagePathPrefix); page {
		moved = PagesEntrancePath + "/" + id
	} else if word, _, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/"); strings.HasPrefix(path, "/") && slices.Contains(pagesPlaces, word) {
		moved = PagesEntrancePath + path
	}
	if moved == "" || pagesAddressAtRoot(moved) != path {
		return rootPath
	}
	return moved + rest
}

// pagesAddressOf is a path the server keeps — a notice's target — as it is
// handed out: a path in the form the server makes the pages' addresses in
// (pagesAddress), anything that is no path as it is.
func pagesAddressOf(kept string) string {
	if !strings.HasPrefix(kept, "/") || strings.HasPrefix(kept, "//") {
		return kept
	}
	return pagesAddress(kept)
}

// pagesAddressForApps is a path the server keeps — a notice's target — as
// it is handed to the Mac and Windows apps, which open it through screens of
// their own version (desktop_notices.go): the root's form, which apps of
// every version open — one made before the pages' addresses moved under
// /pages/ reads a word right under /pages/ as a page's ID and keeps an
// address below one in its own window — and which an app of this version
// takes on to the address under /pages/ as it opens it.
func pagesAddressForApps(kept string) string {
	return kept
}

// pagesAddressForPush is a path the server keeps — a notice's target — as a
// push names it: as the server hands it out (pagesAddressOf), but an app's
// stays in the root's form, /apps/<slug>/…. An app added to a home screen
// before the pages' addresses moved under /pages/ is held to that range, and
// a browser not opened since has a service worker of then, which opens a
// notice at the address it comes with. Today's opens it under /pages/ where
// the app was added there (web/public/sw-notices.js), and a tab or a phone's
// app goes on to it by itself.
func pagesAddressForPush(kept string) string {
	if strings.HasPrefix(kept, "/apps/") {
		return kept
	}
	return pagesAddressOf(kept)
}

// pagesPagePath is a page's address, its ID as given (escaped or not, as
// the caller writes it), in the form the server makes it (pagesAddress).
func pagesPagePath(id string) string {
	return pagesAddress(pagePathPrefix + id)
}

// pagesSettingsAddress is the settings window's address with its query (a
// section, a part, where it was opened from), as the server makes it.
func pagesSettingsAddress(query string) string {
	if query == "" {
		return pagesAddress("/settings")
	}
	return pagesAddress("/settings?" + query)
}

// pagesLinkAtRoot is the root's form of a path in the app that names a page
// under /pages/, its query and anchor kept — /pages/<ID>#block-<ID> is
// /p/<ID>#block-<ID> —, or the link as it is: any other path, another of the
// pages' places, a whole address. A link a text keeps is in the root's form;
// its readers take it through here, so that one kept under /pages/ is the
// same link.
func pagesLinkAtRoot(link string) string {
	if part, under := strings.CutPrefix(link, PagesEntrancePath+"/"); under && !pagesWord(part) {
		return pagePathPrefix + part
	}
	return link
}

// pagesPageAddress says whether a path is a page's address, in either form
// (pagesPageAt), with its ID after the prefix.
func pagesPageAddress(path string) bool {
	part, named := pagesPageAt(path)
	return named && part != ""
}
