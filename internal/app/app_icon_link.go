package app

import (
	"io/fs"
	"regexp"

	"leafen.org/leafen/web"
)

// The app's page names its icon at an address the web build marks with the
// picture's bytes (web/scripts/app-icon-addresses.mjs): a browser keeps the
// picture it took for an icon's address and hands it to every page naming
// that address, for days, without asking again, so a new picture at the bare
// /favicon.ico left the old one in the tabs and bookmarks of every browser
// that had opened Leafen. The pages the server makes itself name the same
// element, read from the page this server serves: naming none, a browser
// takes the bare address, and with it whatever picture it kept for it.

var appIconElement = regexp.MustCompile(`<link rel="icon" href="/favicon\.ico(?:\?v=[0-9A-Za-z]+)?" />`)

const appIconElementBare = `<link rel="icon" href="/favicon.ico" />`

// ownIconPath is where the server has the icon.
const ownIconPath = "/favicon.ico"

// appIconPolicy is the directive a page the server makes itself has in its
// Content-Security-Policy beside appIconLink: its policy starts from
// default-src 'none', under which a browser refuses the icon the page names,
// with an error in the console. 'self' is the server's own address alone, and
// none of these pages shows anything a person wrote, so nothing but the
// page's own pictures comes in by it.
const appIconPolicy = "img-src 'self'"

// appIconLink is the app page's icon element as this server's web build names it.
func appIconLink() string {
	page, err := fs.ReadFile(web.Dist(), "index.html")
	if err != nil {
		return appIconElementBare
	}
	if element := appIconElement.Find(page); element != nil {
		return string(element)
	}
	return appIconElementBare
}

// withOwnIcon is document with the app's icon element in place of icon, a
// published site's own; a document without the app's element is kept as it is.
func withOwnIcon(document, icon string) string {
	at := appIconElement.FindStringIndex(document)
	if at == nil {
		return document
	}
	return document[:at[0]] + icon + document[at[1]:]
}
