package appframe

import (
	"net/url"
	"slices"
	"strings"
)

// PolicyNamingFilesOnce writes a frame's Content-Security-Policy so that the
// frame's own files — the folder its ticket opens, a long address — are named
// once rather than in each of its directives. Named in each of them, at each
// of the server's addresses, a page plugin's frame came with some 7 KB of
// headers, which a reverse proxy that takes 4 KB (nginx's default, so
// Synology's) refused with its own error page.
//
// directives makes the frame's directives with the given sources standing for
// its own files. own are those files' sources (each a server address and the
// ticket's folder), folders the folder of every frame's files at the same
// addresses (each ending in "/"), which holds them. The answer is two
// policies, both of which the browser holds every load to: the directives
// with the folders for the files, which keep each kind of load to what it may
// be, and default-src with every source the directives name, the files' own
// in place of the folders, which keeps every load to the frame's files or to
// what a directive names for itself. Where both allow a load the one policy
// with the files in each directive allows it too, and the other way round —
// unless a source named for one kind of load reaches into the folders (an
// outside address an administrator approved that is the server's own), which
// would let another kind load another frame's files there: then the answer
// is that one policy, as long as it is.
func PolicyNamingFilesOnce(directives func(files []string) []string, folders, own []string) string {
	whole := directives(own)
	sources := []string{}
	for _, directive := range whole {
		name, list, _ := strings.Cut(directive, " ")
		if !strings.HasSuffix(name, "-src") {
			continue
		}
		for _, source := range strings.Fields(list) {
			if source == "'none'" || slices.Contains(sources, source) {
				continue
			}
			if !slices.Contains(own, source) && reachesInto(source, folders) {
				return strings.Join(whole, "; ")
			}
			sources = append(sources, source)
		}
	}
	if len(sources) == 0 {
		sources = []string{"'none'"}
	}
	return strings.Join(directives(folders), "; ") + ", default-src " + strings.Join(sources, " ")
}

// reachesInto says whether a policy's source may match an address under one
// of the folders, erring towards yes: a keyword, data: and blob: never do; a
// scheme alone or a bare * may; an address does where its host is one of the
// folders' or a wildcard over it, whatever its scheme and port, and its path
// takes in the folder's or lies under it.
func reachesInto(source string, folders []string) bool {
	if strings.HasPrefix(source, "'") || source == "data:" || source == "blob:" {
		return false
	}
	_, address, schemed := strings.Cut(source, "://")
	if !schemed {
		if strings.HasSuffix(source, ":") {
			return true
		}
		address = source
	}
	host, path, pathed := strings.Cut(address, "/")
	if pathed {
		path = "/" + path
	}
	host = strings.ToLower(host)
	if strings.HasPrefix(host, "[") {
		host, _, _ = strings.Cut(strings.TrimPrefix(host, "["), "]")
	} else if colon := strings.LastIndexByte(host, ':'); colon >= 0 {
		host = host[:colon]
	}
	path, err := url.PathUnescape(path)
	if err != nil {
		return true
	}
	wildcard, wild := strings.CutPrefix(host, "*.")
	for _, folder := range folders {
		parsed, err := url.Parse(folder)
		if err != nil {
			return true
		}
		named := strings.ToLower(parsed.Hostname())
		if host != "*" && host != named && !(wild && strings.HasSuffix(named, "."+wildcard)) {
			continue
		}
		if path == "" || strings.HasPrefix(path, parsed.Path) || (strings.HasSuffix(path, "/") && strings.HasPrefix(parsed.Path, path)) {
			return true
		}
	}
	return false
}
