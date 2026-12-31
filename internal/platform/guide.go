package platform

import (
	"io/fs"
	"net/http"
	"strings"

	leafendocs "leafen.org/leafen/docs"
	platformsdk "leafen.org/leafen/sdk/platform"
)

// The platform serves its guide and its SDK's files at addresses of its own,
// to anyone (2026-12-14: an agent asked to make an app had only a link to
// the public guide, which shows the next release's text, and no way to the
// SDK without Leafen's program at hand): an agent making an app for this
// server reads the guide of its version at /a/_platform/guide and takes the
// worker's helper, the screen's module and the notes for agents from
// /a/_platform/sdk/, as `leafen app init` writes them. They are public
// documents and Apache-2.0 code, the same in every server of a version.

// sdkFiles are the SDK's files by the path a new app keeps them at.
var sdkFiles = platformsdk.Paths()

// sdkIndex says what each file is.
const sdkIndex = `The app platform's SDK (Apache-2.0, LICENSE). Its guide: /a/_platform/guide.

AGENTS.md             the short guide, for an agent that writes an app (a new app's folder keeps it)
worker/host.go        the worker's helper: put it and the four below beside the worker's main.go,
                      all five together, in place of the host.go an app from before 1.0.0 has
worker/host_net.go    ... calls outside, and sockets
worker/host_rooms.go  ... rooms, passes and links
worker/host_mail.go   ... people, notices, mail, what is done later, and databases it follows
worker/host_drive.go  ... the app's files, and code others wrote
ui/leafen.js          the screen's module: put it in the app's ui/
ui/leafen-room.js     beside it, for the rooms people meet in (joinRoom, joinDoc)
ui/leafen-doc.js      beside both, for a document people change together (joinDoc)
LICENSE               the SDK's license; keep it as SDK-LICENSE
`

// guide serves the guide.
func guide(response http.ResponseWriter, _ *http.Request) {
	response.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	_, _ = response.Write(leafendocs.PlatformApps)
}

// sdkFile serves the SDK's index or one of its files.
func sdkFile(response http.ResponseWriter, request *http.Request) {
	name := strings.TrimPrefix(request.URL.Path, ownPrefix+"sdk/")
	if name == "" {
		response.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = response.Write([]byte(sdkIndex))
		return
	}
	file, known := sdkFiles[name]
	if !known {
		refuse(response, http.StatusNotFound, "sdk_file_not_found", "The SDK has no such file: "+ownPrefix+"sdk/ lists them.")
		return
	}
	content, err := fs.ReadFile(platformsdk.Files, file)
	if err != nil {
		refuse(response, http.StatusInternalServerError, "sdk_unread", "The SDK's file couldn't be read.")
		return
	}
	kind := "text/plain; charset=utf-8"
	if strings.HasSuffix(name, ".js") {
		kind = "text/javascript; charset=utf-8"
	}
	response.Header().Set("Content-Type", kind)
	_, _ = response.Write(content)
}
