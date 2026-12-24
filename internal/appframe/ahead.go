package appframe

import (
	"html"
	"net/url"
	"path"
	"regexp"
	"strings"
	"sync"
)

// The files an app's page is about to ask for, named in the page as it goes
// out. A page names its script, and the script the modules it imports: each
// was asked for only once the one before had come, a round trip to the server
// for every step from the page to the last of them, and nothing of the app
// was drawn till then — at every opening, as Chrome keeps nothing a frame
// with no origin reads. Named in the page (<link rel="modulepreload">), they
// come beside its script. They are the package's own files at their own
// addresses, read by the browser under the page's own policy as before; what
// is named wrongly, or not at all, costs or saves nothing but its reading.

const (
	// Of each script the start is read, where its imports stand.
	aheadReads = 64 << 10
	// The most modules named in one page.
	aheadMost = 32
)

var (
	pageComment = regexp.MustCompile(`(?s)<!--.*?-->`)
	scriptTag   = regexp.MustCompile(`(?is)<script\b((?:[^>"']|"[^"]*"|'[^']*')*)>`)
	linkTag     = regexp.MustCompile(`(?is)<link\b((?:[^>"']|"[^"]*"|'[^']*')*)>`)
	attribute   = regexp.MustCompile(`(?is)([a-z-]+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
	// An import or an export from another file; never import(…), which is asked for as the script comes to it.
	imported = regexp.MustCompile(`\b(?:import|export)\b\s*(?:[\w$\s{},*]*\bfrom\b\s*)?(?:"([^"\n]+)"|'([^'\n]+)')`)
)

// aheads holds what each page of a package names, which never changes, by
// the package's digest and the page's name in it.
var aheads sync.Map

// ModulesAhead are the names of the modules the scripts of an app's page
// import, themselves and through one another, in the order they are asked
// for: files of the package by their names in it, but those the page names
// itself. name is the page's own, and read gives a file's content, nil for
// one the package lacks.
func ModulesAhead(digest, name string, page []byte, read func(name string) ([]byte, error)) []string {
	key := digest + " " + name
	if known, ok := aheads.Load(key); ok {
		names, _ := known.([]string)
		return names
	}
	names, err := modulesAhead(name, page, read)
	if err == nil {
		aheads.Store(key, names)
	}
	return names
}

func modulesAhead(name string, page []byte, read func(name string) ([]byte, error)) ([]string, error) {
	page = pageComment.ReplaceAll(page, nil)
	// The scripts to look into, those of the page first, and every file seen.
	scripts, seen, ahead := []string{}, map[string]bool{}, []string{}
	add := func(file string) {
		if file != "" && !seen[file] {
			seen[file] = true
			scripts = append(scripts, file)
		}
	}
	for _, tag := range scriptTag.FindAllSubmatch(page, -1) {
		said := attributesOf(tag[1])
		switch strings.ToLower(said["type"]) {
		case "importmap":
			// A map says where names lead, and must come before any module is asked for.
			return nil, nil
		case "module":
			add(fileAt(name, said["src"]))
		}
	}
	for _, tag := range linkTag.FindAllSubmatch(page, -1) {
		if said := attributesOf(tag[1]); strings.EqualFold(said["rel"], "modulepreload") {
			add(fileAt(name, said["href"]))
		}
	}
	own := len(scripts)
	for at := 0; at < len(scripts) && len(ahead) < aheadMost; at++ {
		script, err := read(scripts[at])
		if err != nil {
			return ahead, err
		}
		if script == nil {
			continue
		}
		if at >= own {
			ahead = append(ahead, scripts[at])
		}
		for _, one := range imported.FindAllSubmatch(script[:min(len(script), aheadReads)], -1) {
			if address := string(one[1]) + string(one[2]); strings.HasPrefix(address, "./") || strings.HasPrefix(address, "../") {
				add(fileAt(scripts[at], address))
			}
		}
	}
	return ahead, nil
}

func attributesOf(tag []byte) map[string]string {
	said := map[string]string{}
	for _, each := range attribute.FindAllSubmatch(tag, -1) {
		said[strings.ToLower(string(each[1]))] = string(each[2]) + string(each[3]) + string(each[4])
	}
	return said
}

// fileAt is the package's script an address written in the file from leads
// to, "" for one that isn't among its screens' files or is asked for with
// more than its name.
func fileAt(from, address string) string {
	parsed, err := url.Parse(address)
	if err != nil || address == "" || parsed.IsAbs() || parsed.Host != "" || parsed.RawQuery != "" || strings.HasPrefix(parsed.Path, "/") {
		return ""
	}
	file := path.Join(path.Dir(from), parsed.Path)
	if !strings.HasPrefix(file, "ui/") || path.Ext(file) != ".js" && path.Ext(file) != ".mjs" {
		return ""
	}
	return file
}

// WithAhead puts Leafen's own script at the address first in an app's page,
// as WithFirstScript does, and names beside it what the page is about to ask
// for, in the folder its files are served from: with kept, Handed, which the
// first script may write (Kept), and the modules, by their names in the
// package. The modules stand behind the first script: over a connection that
// takes a few files at a time (HTTP/1.1) it isn't to wait for them. The first
// script takes the links away once the page has loaded.
func WithAhead(page []byte, folder, first string, kept string, modules []string, written ...[]byte) []byte {
	links := []byte{}
	for _, name := range modules {
		address := folder + (&url.URL{Path: strings.TrimPrefix(name, "ui/")}).EscapedPath()
		links = append(links, `<link rel="modulepreload" href="`+html.EscapeString(address)+`" data-leafen>`...)
	}
	page = WithFirstScript(putFirst(page, links), folder+first, written...)
	if kept != "" {
		page = putFirst(page, []byte(`<link rel="preload" as="script" href="`+folder+kept+`" data-leafen>`))
	}
	return page
}
