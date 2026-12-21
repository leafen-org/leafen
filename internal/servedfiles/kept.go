package servedfiles

import (
	"net/http"
	"strings"
)

// keptPolicy is how long a browser keeps a stored file's bytes where their
// service says nothing: it asks again each time, as a file may change at the
// same address — a file edited, a version made the file again. Kept bytes
// the server still has go again as a short "not modified".
const keptPolicy = "private, no-cache"

// Kept writes how a browser keeps a stored file's bytes, for every answer of
// them: as their service said — an address whose bytes never change may keep
// them a long while —, or else as keptPolicy; and under the tag of their
// version, by which the browser asks whether it has them already (ETag) and
// which no clock can mistake, unless the service tags them itself. An answer
// with a time and no policy would let a browser keep them for a part of their
// age, and hand a file edited since as it was.
func Kept(header http.Header, file File) {
	if tag := tagOf(file.Version); tag != "" && header.Get("ETag") == "" {
		header.Set("ETag", tag)
	}
	if header.Get("Cache-Control") == "" {
		header.Set("Cache-Control", keptPolicy)
	}
}

// Unchanged answers that the bytes are not modified, and says it did, where
// the browser asking has those of the file's version already (If-None-Match):
// a service that reads or draws them to answer asks before it does.
func Unchanged(response http.ResponseWriter, request *http.Request, file File) bool {
	tag := tagOf(file.Version)
	if tag == "" || request.Method != http.MethodGet && request.Method != http.MethodHead {
		return false
	}
	for _, each := range strings.Split(request.Header.Get("If-None-Match"), ",") {
		if each = strings.TrimPrefix(strings.TrimSpace(each), "W/"); each == tag || each == "*" {
			Kept(response.Header(), file)
			response.WriteHeader(http.StatusNotModified)
			return true
		}
	}
	return false
}

// tagOf is a version as an entity tag; "" for none, and for one no tag can
// hold.
func tagOf(version string) string {
	version = strings.TrimSpace(version)
	if version == "" || strings.ContainsFunc(version, func(letter rune) bool { return letter == '"' || letter < '!' || letter == 0x7f }) {
		return ""
	}
	return `"` + version + `"`
}
