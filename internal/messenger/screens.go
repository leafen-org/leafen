package messenger

import (
	"io/fs"
	"net/http"

	"leafen.org/leafen/internal/webscreens"
	messengerweb "leafen.org/leafen/messenger-web"
)

// screens answers the messenger's pages and its web build's files under
// Prefix, as every service's screens are answered (webscreens). Its pages may
// run WebAssembly, as the drive's do: a Word, Excel, PowerPoint or Hangul
// file sent in a conversation is drawn to read by the office's reading
// module, whose engines are WebAssembly.
type screens struct {
	// dist is the web build, nil when the server holds none.
	dist fs.FS
}

func (s screens) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	webscreens.Screens{Prefix: Prefix, Dist: s.dist, Missing: messengerweb.MissingBuildPage, WebAssembly: true}.ServeHTTP(response, request)
}
