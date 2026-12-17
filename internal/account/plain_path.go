package account

import (
	"net/url"
	"path"
	"slices"
	"strings"
)

// PlainPath says whether an address names its route as it stands: its path
// is the one a router would tidy it to, with no "." or ".." part, written
// out or percent-encoded, and no empty one. A router holds "/drive/x/../y"
// to the route "/drive/y", while a handler that reads the path itself — by
// its start, as a WebDAV client's is — takes it as it was written: an app's
// request is held to its scopes by the route it names, so it may name one
// only this way.
func PlainPath(address *url.URL) bool {
	escaped := address.EscapedPath()
	if !strings.HasPrefix(escaped, "/") {
		return false
	}
	if tidy := path.Clean(escaped); escaped != tidy && escaped != tidy+"/" {
		return false
	}
	return !slices.ContainsFunc(strings.Split(address.Path, "/"), func(part string) bool { return part == "." || part == ".." })
}
