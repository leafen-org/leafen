package outbound

import (
	"crypto/sha256"
	"encoding/base64"
	"mime"
	"net/http"
	"path"
	"regexp"
	"strings"
)

// An endpoint's pages, as page plugins' and apps' public endpoints both
// serve them: a public endpoint that declares "pages" may answer with one of
// its package's site/ files — a web app of its own, such as a web vault,
// beside the API the endpoint serves. Leafen sends the file as it is in the
// package, never a body the worker made, under a policy of its own: no
// origin (sandbox), so a page can't read Leafen's storage or cookies;
// scripts only from the endpoint's address; and a page's storage kept in
// memory, since a page with no origin has none. Requests such a page makes
// carry the origin "null", which the endpoint answers for, with credentials
// — its sign-in is the app's own bearer token, never Leafen's.

// StorageShim stands in for localStorage and sessionStorage, which a page
// with no origin can't open, before the page's own scripts run.
const StorageShim = `(()=>{const m=()=>{const i=new Map();return{get length(){return i.size},key:(n)=>[...i.keys()][n]??null,` +
	`getItem:(k)=>i.has(String(k))?i.get(String(k)):null,setItem:(k,v)=>{i.set(String(k),String(v))},removeItem:(k)=>{i.delete(String(k))},` +
	`clear:()=>i.clear()}};for(const n of["localStorage","sessionStorage"]){let ok=false;try{ok=Boolean(window[n])}catch{ok=false}` +
	`if(!ok)Object.defineProperty(window,n,{value:m(),configurable:true})}})()`

var storageShimHash = func() string {
	digest := sha256.Sum256([]byte(StorageShim))
	return "'sha256-" + base64.StdEncoding.EncodeToString(digest[:]) + "'"
}()

// PagePolicy is a page's content security policy: no origin of its own,
// everything from the endpoint's address (the page's 'self'), the storage
// shim by its hash, WebAssembly, and nothing framing it. folders are the
// endpoint's own address at each of the server's addresses
// (appframe.FolderSource), named beside 'self': to a page with no origin
// WebKit's 'self' is none of them, and a WebKitGTK browser ran the page's
// scripts but refused its requests to its own endpoint. They reach no other
// endpoint, app or Leafen's API. websites has it hold any https page in a frame.
func PagePolicy(websites bool, folders ...string) string {
	own := "'self'"
	for _, folder := range folders {
		if folder != "" && !strings.ContainsAny(folder, " ;,'") {
			own += " " + folder
		}
	}
	frames := own
	if websites {
		frames += " https:"
	}
	return strings.Join([]string{
		"sandbox allow-scripts allow-forms allow-popups allow-modals allow-downloads",
		"default-src " + own,
		"script-src " + own + " 'wasm-unsafe-eval' " + storageShimHash,
		"style-src " + own + " 'unsafe-inline'",
		"img-src " + own + " data: blob:",
		"font-src " + own + " data:",
		"media-src " + own + " blob:",
		"connect-src " + own,
		"worker-src " + own + " blob:",
		"frame-src " + frames,
		"object-src 'none'",
		"base-uri 'self'",
		"form-action " + own,
		"frame-ancestors 'none'",
	}, "; ")
}

// PageCORS marks the answer to a page's request, which carries the origin
// "null", for it; it says whether the request is a preflight, which the
// caller answers 204 with nothing more. methods are the endpoint's (GET,
// POST, PUT and DELETE if it names none).
func PageCORS(header http.Header, request *http.Request, methods []string) bool {
	if request.Header.Get("Origin") != "null" {
		return false
	}
	header.Set("Access-Control-Allow-Origin", "null")
	header.Set("Access-Control-Allow-Credentials", "true")
	// When to come again, which another origin's page is told of only so.
	header.Set("Access-Control-Expose-Headers", "Retry-After")
	header.Add("Vary", "Origin")
	if request.Method != http.MethodOptions || request.Header.Get("Access-Control-Request-Method") == "" {
		return false
	}
	if len(methods) == 0 {
		methods = []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete}
	}
	header.Set("Access-Control-Allow-Methods", strings.Join(methods, ", "))
	if asked := request.Header.Get("Access-Control-Request-Headers"); asked != "" && !strings.ContainsAny(asked, "\r\n") {
		header.Set("Access-Control-Allow-Headers", asked)
	}
	header.Set("Access-Control-Max-Age", "600")
	return true
}

// PageHeaders sets the headers of one of the site/ files, and says whether
// it is a document (which gets the storage shim). websites and folders are PagePolicy's.
func PageHeaders(header http.Header, name string, websites bool, folders ...string) bool {
	contentType := PageType(name)
	header.Set("Content-Type", contentType)
	header.Set("Content-Security-Policy", PagePolicy(websites, folders...))
	// To a page with no origin its own files are another origin's.
	header.Set("Cross-Origin-Resource-Policy", "cross-origin")
	return strings.HasPrefix(contentType, "text/html")
}

// PageWithShim puts the storage shim first in a page's head.
func PageWithShim(page []byte, scripts ...string) []byte {
	first := "<script>" + StorageShim + "</script>"
	for _, each := range scripts {
		first += "<script>" + each + "</script>"
	}
	return firstInHead(page, []byte(first))
}

var (
	headTag = regexp.MustCompile(`(?i)<head(\s[^>]*)?>`)
	doctype = regexp.MustCompile(`(?i)^\s*<!doctype[^>]*>`)
)

// firstInHead puts tags first in a page's head: in one that names no head,
// after what says the page is written by the standard, without which a browser
// draws it as pages were before there was one.
func firstInHead(page, tags []byte) []byte {
	at := 0
	if place := headTag.FindIndex(page); place != nil {
		at = place[1]
	} else if place := doctype.FindIndex(page); place != nil {
		at = place[1]
	}
	return append(append(append([]byte{}, page[:at]...), tags...), page[at:]...)
}

// PageType is a page file's type by its name.
func PageType(name string) string {
	switch path.Ext(name) {
	case ".html", ".htm":
		return "text/html; charset=utf-8"
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".json", ".map":
		return "application/json"
	case ".wasm":
		return "application/wasm"
	case ".svg":
		return "image/svg+xml"
	case ".txt", ".md":
		return "text/plain; charset=utf-8"
	}
	if found := mime.TypeByExtension(path.Ext(name)); found != "" {
		return found
	}
	return "application/octet-stream"
}
