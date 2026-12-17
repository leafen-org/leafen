package drive

import "net/http"

// unlisted keeps what the drive and the office answer out of search engines
// and their addresses out of other sites. A link anyone may open opens for
// whoever has it, a search engine's reader that met it somewhere too, and
// its address is all it takes: no page, file, picture or archive here is to
// be found by a search, and a site a page leads to is told the server's
// address and not the file's.
func unlisted(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		response.Header().Set("X-Robots-Tag", "noindex, nofollow")
		response.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(response, request)
	})
}
