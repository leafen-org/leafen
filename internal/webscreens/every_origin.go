package webscreens

import (
	"net/http"
	"strings"
)

// AnswerEveryOrigin answers a file that is the same for whoever gets it — an
// app's build file, an editors' package's, one of an installed app's screen —
// alike to every request, whatever Origin it carries or lacks: with the open
// answer the server's CORS gives a page on another origin, and with nothing
// varying by Origin. Varying by it, the copy a browser kept of a page's module
// or style (whose requests carry one) answered nothing else on the page that
// asked for the same file (whose don't): the offline worker, installing on a
// first visit, fetched every file the app starts with over the network again,
// about 1.8 MB more (2026-12-15); and Safari, which doesn't say how large a
// file it had kept is, gave no copy to measure, so that one cut short stayed
// (2026-12-16, shared-web/src/wholeFiles.ts).
func AnswerEveryOrigin(header http.Header) {
	header.Set("Access-Control-Allow-Origin", "*")
	var varies []string
	for _, value := range header.Values("Vary") {
		for _, field := range strings.Split(value, ",") {
			if field = strings.TrimSpace(field); field != "" && !strings.EqualFold(field, "Origin") {
				varies = append(varies, field)
			}
		}
	}
	header.Del("Vary")
	for _, field := range varies {
		header.Add("Vary", field)
	}
}
