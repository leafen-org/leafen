package appframe

import _ "embed"

// Live is Leafen's own script that runs before an app's own in the pages of
// one with rooms: a room's connection its page opens goes on by plain
// requests where a proxy before the server stops WebSockets, as the screens'
// own do (shared-web/src/liveSocket.ts). The page's other WebSockets are the
// browser's. It asks under the addresses the page's policy has already: the
// page's own files and its rooms (liveline.FrameName).
//
//go:embed live.generated.js
var Live []byte
