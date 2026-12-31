// Package webscreens answers a service's screens: a web app of the service's
// own, built into the server and served under the path the service answers
// under. Every service's screens are answered the one way here, with the
// same guards on their pages, so a service mounts its build and the page it
// shows without one, and keeps nothing of how they are served.
package webscreens

import (
	"crypto/sha256"
	"encoding/base64"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strings"
)

// policy keeps a service's pages to scripts of the server's own, with no
// plugins and no <base>, as the documents' pages are.
const policy = "script-src 'self'; object-src 'none'; base-uri 'none'"

// Screens answers a service's pages and its web build's files under Prefix.
// The screens find their page from the address itself, so every address
// under Prefix that names no file of the build gets the app's page; an
// address shaped like a build file the build hasn't — an older build's
// module a tab still running it asks for — is missing, as the app's page in
// its place would leave the module unloaded. A server built without the
// build answers each page with Missing's.
type Screens struct {
	// Prefix is the path the screens answer under, ending in a slash.
	Prefix string
	// Dist is the web build, nil when the server holds none.
	Dist fs.FS
	// Missing is the page every address is answered with when the server
	// holds no build.
	Missing func() []byte
	// WebAssembly lets the pages compile WebAssembly, as screens that run an
	// engine built to it need; it allows no other script.
	WebAssembly bool
	// Framing are the origins whose pages may hold these pages in a frame,
	// beside the server's own (appframe.PackagedOrigins, where the phone
	// app's page frames them); without any, the server's alone do.
	Framing []string
	// Only are, where it isn't nil, the only origins whose pages may hold
	// these in a frame, the server's own not among them; empty for none.
	Only []string
	// FrameScripts are files of the build a page writes inline into a frame
	// with no origin of its own and hands that frame's files to (no worker
	// answers such a frame, and Chrome keeps nothing it reads): each runs by
	// its hash, no other inline script does, and the scripts it makes of
	// what it is handed run from blob: addresses, which only a script
	// already running can make.
	FrameScripts []string
}

func (s Screens) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		response.Header().Set("Allow", "GET, HEAD")
		http.Error(response, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	header := response.Header()
	header.Set("X-Content-Type-Options", "nosniff")
	if s.Dist == nil {
		header.Set("Content-Type", "text/html; charset=utf-8")
		header.Set("Cache-Control", "no-store")
		_, _ = response.Write(s.Missing())
		return
	}
	name := strings.TrimPrefix(path.Clean("/"+strings.TrimPrefix(request.URL.Path, s.Prefix)), "/")
	if name != "" && name != "index.html" {
		if info, err := fs.Stat(s.Dist, name); err == nil && !info.IsDir() {
			// The bundler names these files by their content: a browser
			// keeps them for a year without asking again.
			if strings.HasPrefix(name, "assets/") {
				header.Set("Cache-Control", "public, max-age=31536000, immutable")
				AnswerEveryOrigin(header)
			}
			if !s.serveGzipped(response, request, name, info) {
				http.ServeFileFS(response, request, s.Dist, name)
			}
			return
		}
		if s.serveKept(response, request, name) {
			return
		}
		if buildFilePath(name) {
			http.NotFound(response, request)
			return
		}
	}
	s.page(response, request, nil)
}

// ServePage answers the build's page as ServeHTTP does, whatever address the
// request has, with what headed makes of it: what is said of the page in its
// head, never a script, which the page's policy lets none run but the build's.
func (s Screens) ServePage(response http.ResponseWriter, request *http.Request, headed func(page string) string) {
	if s.Dist == nil {
		s.ServeHTTP(response, request)
		return
	}
	response.Header().Set("X-Content-Type-Options", "nosniff")
	s.page(response, request, headed)
}

func (s Screens) page(response http.ResponseWriter, request *http.Request, headed func(page string) string) {
	header := response.Header()
	page, err := fs.ReadFile(s.Dist, "index.html")
	if err != nil {
		http.Error(response, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	header.Set("Content-Type", "text/html; charset=utf-8")
	rules := policy
	if s.WebAssembly {
		rules = strings.Replace(rules, "script-src 'self'", "script-src 'self' 'wasm-unsafe-eval'", 1)
	}
	if sources := OwnScriptSources(page); len(sources) > 0 {
		rules = strings.Replace(rules, "script-src 'self'", "script-src 'self' "+strings.Join(sources, " "), 1)
	}
	if sources := frameScriptSources(s.Dist, s.FrameScripts); sources != "" {
		rules = strings.Replace(rules, "script-src 'self'", "script-src 'self' "+sources, 1)
	}
	switch {
	case s.Only != nil && len(s.Only) == 0:
		rules += "; frame-ancestors 'none'"
	case s.Only != nil:
		rules += "; frame-ancestors " + strings.Join(s.Only, " ")
		header.Del("X-Frame-Options")
	case len(s.Framing) > 0:
		// The directive decides, not the server's X-Frame-Options, which can name no other origin.
		rules += "; frame-ancestors 'self' " + strings.Join(s.Framing, " ")
		header.Del("X-Frame-Options")
	}
	header.Set("Content-Security-Policy", rules)
	// The page names this build's modules: a browser asks again before using
	// a copy it kept, which an older build's would name modules the server no
	// longer has.
	header.Set("Cache-Control", "no-cache")
	header.Add("Vary", "Accept-Language")
	page = namedForReader(page, request)
	if headed != nil {
		page = []byte(headed(string(page)))
	}
	_, _ = response.Write(page)
}

// ownScript is a script written in a page of a build, as against one the
// page asks for.
var ownScript = regexp.MustCompile(`<script>([\s\S]*?)</script>`)

// OwnScriptSources are the script sources that let a build's page run what
// its build wrote in it, 'sha256-…' each: what a page looks like is set
// there before any file comes (shared-web/build/servicePage.mjs), and nothing
// else written into a page runs.
func OwnScriptSources(page []byte) []string {
	sources := []string{}
	for _, script := range ownScript.FindAllSubmatch(page, -1) {
		sum := sha256.Sum256(script[1])
		sources = append(sources, "'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'")
	}
	return sources
}

// buildFilePath says whether a name under the screens' path names one of
// the web build's files rather than a page of the app: anything in its
// folder of files, or a file at its root (a name with an extension, as
// favicon.ico).
func buildFilePath(name string) bool {
	if strings.HasPrefix(name, "assets/") {
		return true
	}
	return !strings.Contains(name, "/") && strings.Contains(strings.TrimPrefix(name, "."), ".")
}

// frameScriptSources are the script sources FrameScripts allows: blob: and
// each file's hash, as the page's build has it; none without such a file.
func frameScriptSources(dist fs.FS, names []string) string {
	sources := []string{}
	for _, name := range names {
		if text, err := fs.ReadFile(dist, name); err == nil {
			sum := sha256.Sum256(text)
			sources = append(sources, "'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'")
		}
	}
	if len(sources) == 0 {
		return ""
	}
	return strings.Join(append([]string{"blob:"}, sources...), " ")
}
