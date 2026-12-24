package app

import (
	"bytes"
	"net/http"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/tryapps"
)

// Every page of a server apps are tried on says that it is one, and how far
// ahead the apps' clock stands: the documents' pages and every service's, the
// login screen, a guest's. The one script that draws it (tryapps.MarkPath) is
// put into each page as it is answered, at the server's front, so a page made
// later has it as well; the desktop and the phone app's windows, whose pages are
// their own, ask the server's public settings (shared-web triesMark.ts). A page
// within a page has none: the one around it does, and an app's own screen stays
// as its maker wrote it.

// markTryingPages puts it there, on such a server alone.
func markTryingPages(event *core.ServeEvent) {
	if tryapps.Here() == nil || event.Server == nil || event.Server.Handler == nil {
		return
	}
	answers := event.Server.Handler
	event.Server.Handler = http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet || !opensPage(request) {
			answers.ServeHTTP(response, request)
			return
		}
		// Asked for whole and as it is, to have the mark put in.
		request = request.Clone(request.Context())
		for _, name := range []string{"Accept-Encoding", "If-None-Match", "If-Modified-Since", "Range"} {
			request.Header.Del(name)
		}
		marked := &markedPage{ResponseWriter: response}
		answers.ServeHTTP(marked, request)
		marked.end()
	})
}

// opensPage says whether a request opens a page in a tab of its own. One the
// browser's own worker makes for a tab (web/public/sw.js) names no tab, but takes a page as it does.
func opensPage(request *http.Request) bool {
	switch request.Header.Get("Sec-Fetch-Dest") {
	case "iframe", "frame", "embed", "object":
		return false
	}
	return strings.Contains(request.Header.Get("Accept"), "text/html")
}

// markedPage holds a page back until it is whole; every other answer goes as it comes.
type markedPage struct {
	http.ResponseWriter
	status int
	page   *bytes.Buffer
}

func (marked *markedPage) WriteHeader(status int) {
	if marked.status != 0 {
		return
	}
	marked.status = status
	if header := marked.Header(); strings.HasPrefix(header.Get("Content-Type"), "text/html") && header.Get("Content-Encoding") == "" {
		marked.page = &bytes.Buffer{}
		return
	}
	marked.ResponseWriter.WriteHeader(status)
}

func (marked *markedPage) Write(part []byte) (int, error) {
	if marked.status == 0 {
		if marked.Header().Get("Content-Type") == "" {
			marked.Header().Set("Content-Type", http.DetectContentType(part))
		}
		marked.WriteHeader(http.StatusOK)
	}
	if marked.page != nil {
		return marked.page.Write(part)
	}
	return marked.ResponseWriter.Write(part)
}

func (marked *markedPage) Unwrap() http.ResponseWriter { return marked.ResponseWriter }

func (marked *markedPage) end() {
	if marked.page == nil {
		return
	}
	page, script := marked.page.Bytes(), []byte(`<script src="`+tryapps.MarkPath+`" defer></script>`)
	if at := bytes.LastIndex(page, []byte("</body>")); at >= 0 {
		page = bytes.Join([][]byte{page[:at], script, page[at:]}, nil)
	} else {
		page = append(page, script...)
	}
	header := marked.Header()
	header.Set("Content-Length", strconv.Itoa(len(page)))
	header.Del("ETag")
	header.Del("Last-Modified")
	header.Set("Cache-Control", "no-store")
	marked.ResponseWriter.WriteHeader(marked.status)
	_, _ = marked.ResponseWriter.Write(page)
}
