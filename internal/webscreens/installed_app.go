package webscreens

import (
	"html"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// A service's page names the app a person adds to a home screen or installs:
// its web app manifest, and the title an iPhone's Safari puts under the icon.
// Safari keeps both as the page first came, so a Korean screen that turned to
// the Korean manifest once its script ran was still added as "Drive"
// (2026-12-16). The page goes out with the names in the language the browser
// asks for, as the pages' own does (internal/app/home_screen_name.go): the
// build keeps a manifest for each language it has and the title's words in
// each (shared-web installedApp.ts), and one without them goes as it is.

var (
	installedAppTitle    = regexp.MustCompile(`<meta\b[^>]*\bname="apple-mobile-web-app-title"[^>]*>`)
	installedAppContent  = regexp.MustCompile(`\bcontent="[^"]*"`)
	installedAppManifest = regexp.MustCompile(`(<link\b[^>]*\brel="manifest"[^>]*\bhref="[^"]*/)manifest\.webmanifest`)
	installedAppKorean   = regexp.MustCompile(`\bdata-ko="([^"]*)"`)
)

// namedForReader is a build's page with the installed app's names in the
// language the request asks for first.
func namedForReader(page []byte, request *http.Request) []byte {
	if !asksKoreanFirst(request.Header.Get("Accept-Language")) {
		return page
	}
	page = installedAppManifest.ReplaceAll(page, []byte("${1}manifest.ko.webmanifest"))
	return installedAppTitle.ReplaceAllFunc(page, func(tag []byte) []byte {
		name := installedAppKorean.FindSubmatch(tag)
		if name == nil {
			return tag
		}
		return installedAppContent.ReplaceAllLiteral(tag, []byte(`content="`+html.EscapeString(html.UnescapeString(string(name[1])))+`"`))
	})
}

// asksKoreanFirst is whether a browser's languages, by their weights, name
// Korean first.
func asksKoreanFirst(languages string) bool {
	first, weight := "", 0.0
	for _, part := range strings.Split(languages, ",") {
		tag, parameters, _ := strings.Cut(strings.TrimSpace(part), ";")
		quality := 1.0
		if value, given := strings.CutPrefix(strings.TrimSpace(parameters), "q="); given {
			read, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil {
				continue
			}
			quality = read
		}
		if tag = strings.ToLower(strings.TrimSpace(tag)); tag != "" && quality > weight {
			first, weight = tag, quality
		}
	}
	return first == "ko" || strings.HasPrefix(first, "ko-")
}
