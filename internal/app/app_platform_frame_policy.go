//go:build !leafen_noapps

package app

import (
	"strings"

	"leafen.org/leafen/internal/appframe"
)

// appFramePolicy is the frame's content security policy: no origin of its
// own (sandbox), scripts and other files only from this version's ticket,
// and outside addresses only of the kinds the administrator approved; only
// Leafen frames it. A page the screen frames itself (inner) has a parent with
// no origin, which no policy can name, so it says nothing of who frames it;
// it has no origin either, and nothing of Leafen's. Origins are the server's
// addresses its pages are opened at (framingOrigins). The ticket's folder is
// named once, beside every directive's other sources, and each directive
// names the frames' folder (appframe.PolicyNamingFilesOnce), so the headers
// pass a reverse proxy that takes 4 KB of them.
func appFramePolicy(origins []string, ticket string, manifest appManifest, inner bool) string {
	ticketed, folders, rooms := []string{}, []string{}, []string{}
	for _, origin := range origins {
		ticketed = append(ticketed, origin+appFramePrefix+ticket+"/")
		folders = append(folders, origin+appFramePrefix)
		rooms = append(rooms, appRoomsSource(origin, manifest)...)
	}
	direct := map[string][]string{}
	for _, entry := range manifest.Network.Direct {
		source := appframe.CSPSource(entry.URL)
		if source == "" {
			continue
		}
		for _, kind := range entry.Kinds {
			direct[kind] = append(direct[kind], source)
		}
	}
	directives := func(files []string) []string {
		own := strings.Join(files, " ")
		sources := func(kind string, base ...string) string {
			list := append(base, direct[kind]...)
			if len(list) == 0 {
				return "'none'"
			}
			return strings.Join(list, " ")
		}
		// The screen reads its own files too — a WebAssembly module, an engine's
		// data, blobs and data: addresses it made — which reach no one but Leafen,
		// as its scripts already do.
		connect := append(append([]string{}, rooms...), own, "blob:", "data:")
		listed := []string{
			"sandbox allow-scripts allow-forms",
			"default-src 'none'",
			"script-src " + own + map[bool]string{true: " 'wasm-unsafe-eval'"}[manifest.WebAssembly] +
				// Scripts the screen makes, when the app declares it.
				map[bool]string{true: " 'unsafe-eval' 'unsafe-inline'"}[manifest.ScriptEval],
			"style-src " + own + " 'unsafe-inline'",
			"img-src " + sources("img", own, "data:", "blob:"),
			"font-src " + sources("font", own, "data:", "blob:"),
			"media-src " + sources("media", own, "blob:"),
			"connect-src " + sources("connect", connect...),
			"frame-src " + sources("frame", own),
			// A frame with no origin starts workers only from its own blob: copies
			// (classic ones; browsers refuse it module workers).
			"worker-src " + own + " blob:",
			"manifest-src 'none'",
			"object-src 'none'",
			"form-action 'none'",
			"base-uri 'none'",
		}
		if !inner {
			listed = append(listed, frameAncestorsDirective(origins))
		}
		return listed
	}
	return appframe.PolicyNamingFilesOnce(directives, folders, ticketed)
}

// appRoomsSource opens the frame's connections to the rooms socket, for an
// app that declares realtime rooms.
func appRoomsSource(origin string, manifest appManifest) []string {
	if manifest.Realtime == nil {
		return nil
	}
	socket := strings.Replace(strings.Replace(origin, "https://", "wss://", 1), "http://", "ws://", 1)
	return []string{socket + apiRoot + "/app-rooms/"}
}
