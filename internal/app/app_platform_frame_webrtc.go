//go:build !leafen_noapps

package app

import (
	"bytes"
	"slices"

	"leafen.org/leafen/internal/appframe"
)

// WebRTC for apps that didn't declare it (docs/app-platform.md 9): browsers
// have no policy that turns peer connections off in a frame, and a peer
// connection reaches past the frame's connect-src. So Leafen's own script
// (internal/appframe, which the app platform's apps have too) runs first in
// each of such an app's pages and takes them away. An app that declares
// realtime.webrtc (approved with the app) keeps them and signals through
// its rooms.

// appFrameNoWebRTCPath is where that script stands among an app's files,
// with Leafen's script that keeps whole the files a page reads
// (appframe.KeepWhole); an app that declared WebRTC has that one alone, at
// appFrameWholePath. Each of an app's pages has one of them first, and with
// either the script that keeps it in the light or dark its words are for
// (appframe.Look) and the one that tells the page around it an Escape the
// app's page left unused (appframe.EscapeOut).
const (
	appFrameNoWebRTCPath = "ui/.leafen/no-webrtc.js"
	appFrameWholePath    = "ui/.leafen/whole.js"
)

// appFrameFirstScriptPath is where the script that runs first in each of an
// app's pages stands.
func appFrameFirstScriptPath(webrtc bool) string {
	if webrtc {
		return appFrameWholePath
	}
	return appFrameNoWebRTCPath
}

// appFrameOwnScript is Leafen's own script at a path among an app's files,
// never the package's file of that name; nil for any other path.
func appFrameOwnScript(filePath string) []byte {
	switch filePath {
	case appFrameNoWebRTCPath:
		return slices.Concat(appframe.NoWebRTC, appframe.KeepWhole, appframe.Look, appframe.EscapeOut)
	case appFrameWholePath:
		return slices.Concat(appframe.KeepWhole, appframe.Look, appframe.EscapeOut)
	}
	return nil
}

// appFrameHTML says the frame file is a page.
func appFrameHTML(contentType string) bool {
	return bytes.HasPrefix(bytes.ToLower([]byte(contentType)), []byte("text/html"))
}
