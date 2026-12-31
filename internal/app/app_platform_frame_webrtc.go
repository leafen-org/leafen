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
// (appframe.Look), the one that writes days in a language the browser holds
// nothing of (appframe.Language), the one that tells the page around it an Escape the
// app's page left unused (appframe.EscapeOut), the one that leaves the focus
// where the person writes beside it (appframe.FocusBeside), the one that
// tells of the person's presses in it (appframe.Presses), the one that tells
// what of it came (appframe.Came) and the one that has
// it read what the browser kept of it (appframe.Kept), with appFrameKeptPath
// where there is something and appFrameWaitPath while it waits for that. An
// app with rooms has appFrameLivePath after it, which keeps its rooms'
// connections where a proxy stops WebSockets (appframe.Live), and one that
// goes out by itself has appFrameNarrowPath, by which it does no more once
// that is shut (app_platform_frame_ways.go).
const (
	appFrameNoWebRTCPath = "ui/.leafen/no-webrtc.js"
	appFrameWholePath    = "ui/.leafen/whole.js"
	appFrameKeptPath     = "ui/.leafen/kept.js"
	appFrameWaitPath     = "ui/.leafen/wait.js"
	appFrameLivePath     = "ui/.leafen/live.js"
	appFrameNarrowPath   = "ui/.leafen/narrow.js"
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
		return slices.Concat(appframe.NoWebRTC, appFrameOwnScript(appFrameWholePath))
	case appFrameWholePath:
		return slices.Concat(appframe.Came, appframe.Kept, appframe.KeepWhole, appframe.Look, appframe.Language, appframe.Location, appframe.Presses, appframe.EscapeOut,
			appframe.FocusBeside, appframe.Typed)
	case appFrameKeptPath:
		return appframe.Handed
	case appFrameWaitPath:
		return appframe.Wait
	case appFrameLivePath:
		return appframe.Live
	case appFrameNarrowPath:
		return appframe.Narrow
	}
	return nil
}

// appFrameHTML says the frame file is a page.
func appFrameHTML(contentType string) bool {
	return bytes.HasPrefix(bytes.ToLower([]byte(contentType)), []byte("text/html"))
}
