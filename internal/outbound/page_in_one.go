package outbound

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// An endpoint's page in one document, with everything it names in it, so that
// a browser that kept the document opens it with the line down (platform
// endpoint_keeps.go): a page with no origin asks for each of its files anew,
// past the browser's cache and past any worker of ours, and none comes then.
//
// The scripts the page names, the modules those import by a relative address
// written out, and the style sheets are put in whole; the pictures, sounds and
// fonts the page and its sheets name until they are inOneAtMost together. All
// are the package's own files, as data: addresses. What isn't one of them
// stays the address it was, asked for as before.
//
// A module has one address wherever it is imported, a name of ours the page's
// import map leads to its text (moduleScheme): a relative address leads
// nowhere from a module that has none itself.

const (
	// The most the pictures, sounds and fonts in one document come to.
	inOneAtMost = 8 << 20
	// The most all that is put in one comes to, each time it is: style sheets
	// that name one another twice over are twice as long at every step.
	wholeAtMost  = 40 << 20
	moduleScheme = "leafen-page:/"
)

var (
	importWritten = regexp.MustCompile(`\b(?:import|export)\b\s*(?:[\w$\s{},*]*\bfrom\b\s*)?(?:"([^"\n]+)"|'([^'\n]+)')`)
	importCalled  = regexp.MustCompile("\\bimport\\s*\\(\\s*(?:/\\*[^*]*\\*/\\s*)?(?:\"([^\"\\n]+)\"|'([^'\\n]+)'|`([^`$\\n]+)`)\\s*\\)")
	moduleURL     = regexp.MustCompile(`\bimport\.meta\.url\b`)
	sheetImported = regexp.MustCompile(`(?i)(@import\s+)(?:"([^"\n]+)"|'([^'\n]+)')`)
	sheetURL      = regexp.MustCompile(`(?i)\burl\(\s*(?:"([^"\n]*)"|'([^'\n]*)'|([^"'()\s]+))\s*\)`)
)

// PageInOne is a page with what it names in it, and what the page around it
// says for it: the tab's name and icon, how wide a phone draws it, and the
// language it is written in.
type PageInOne struct {
	Page []byte
	// ImportMap is the text of the page's import map, "" for none: the one
	// script written in it, for the policy to name.
	ImportMap                          string
	Title, Icon, Viewport, Color, Lang string
}

// ErrTooLong is a page that would come to more than one document carries.
var ErrTooLong = errors.New("the page and what it names are too long for one document")

// SiteFile reads one of the package's site/ files by its name there, nil for
// one the package lacks.
type SiteFile func(name string) ([]byte, error)

// InOne puts a page together. name is its own among the site/ files, and asked
// the path it was asked for at under the endpoint's address, folder. A
// relative address in it is a file as the browser would ask for it, else one
// beside the page itself: an endpoint may answer the same page at any path.
func InOne(page []byte, name, asked, folder string, read SiteFile) (PageInOne, error) {
	put := &putting{read: read, folder: folder, beside: []string{path.Dir(asked + "x"), path.Dir(name)}, modules: map[string]string{}, sheets: map[string]string{}}
	made := put.page(page)
	if put.failed != nil {
		return PageInOne{}, put.failed
	}
	return made, nil
}

type putting struct {
	read   SiteFile
	folder string
	// beside are the folders a page's own addresses are relative to.
	beside []string
	// modules are the module's texts as data: addresses, by their names.
	modules map[string]string
	// sheets are the style sheets' texts as data: addresses, by their names,
	// and within those being put in, for one that imports itself.
	sheets map[string]string
	within []string
	// spent is what the pictures, sounds and fonts come to, and whole all of it.
	spent, whole int
	failed       error
}

func (put *putting) file(name string) []byte {
	if put.failed != nil || name == "" || name == "." || name == ".." || strings.HasPrefix(name, "../") || strings.HasPrefix(name, "/") {
		return nil
	}
	content, err := put.read(name)
	if err != nil {
		put.failed = err
	}
	return content
}

// at finds the file an address written in a file of one of the folders is,
// with what follows it in the address (#icon).
func (put *putting) at(address string, folders ...string) (name, after string, content []byte) {
	parsed, err := url.Parse(strings.TrimSpace(address))
	if err != nil || parsed.IsAbs() || parsed.Host != "" || parsed.Path == "" || strings.HasPrefix(parsed.Path, "/") {
		return "", "", nil
	}
	if parsed.Fragment != "" {
		after = "#" + parsed.EscapedFragment()
	}
	for _, folder := range folders {
		if name = path.Join(folder, parsed.Path); !strings.HasSuffix(parsed.Path, "/") {
			if content = put.file(name); content != nil {
				return name, after, content
			}
		}
	}
	return "", "", nil
}

// takes says whether the document has room for so many bytes more; once it
// has none, nothing more is read for it.
func (put *putting) takes(size int) bool {
	if put.whole += size; put.whole > wholeAtMost && put.failed == nil {
		put.failed = ErrTooLong
	}
	return put.failed == nil
}

// carried is a file as a data: address.
func (put *putting) carried(kind string, content []byte) string {
	if !put.takes(len(content)) {
		return "data:,"
	}
	return "data:" + strings.ReplaceAll(kind, "; ", ";") + ";base64," + base64.StdEncoding.EncodeToString(content)
}

// shown is the address of a picture, a sound or a font in the document: the
// file itself, or, past what a document carries, the address as it was.
func (put *putting) shown(address string, folders ...string) string {
	name, after, content := put.at(address, folders...)
	if content == nil || put.spent+len(content) > inOneAtMost {
		return address
	}
	put.spent += len(content)
	return put.carried(PageType(name), content) + after
}

func theOne(matches ...[]byte) string {
	for _, match := range matches {
		if match != nil {
			return string(match)
		}
	}
	return ""
}

// sheet is a style sheet with what it names in it.
func (put *putting) sheet(content []byte, folders ...string) []byte {
	content = replaceEach(sheetImported, content, func(match [][]byte) []byte {
		return []byte(string(match[1]) + `url("` + strings.ReplaceAll(theOne(match[2:]...), `"`, "%22") + `")`)
	})
	return replaceEach(sheetURL, content, func(match [][]byte) []byte {
		address := theOne(match[1:]...)
		name, _, _ := put.at(address, folders...)
		switch {
		case name == "":
			return match[0]
		case path.Ext(name) == ".css":
			address = put.styles(name)
		default:
			address = put.shown(address, folders...)
		}
		return []byte(`url("` + address + `")`)
	})
}

// styles is the address of one of the package's style sheets, all of it in the address.
func (put *putting) styles(name string) string {
	if slices.Contains(put.within, name) {
		return "data:text/css,"
	}
	if made, held := put.sheets[name]; held {
		if !put.takes(len(made)) {
			return "data:,"
		}
		return made
	}
	put.within = append(put.within, name)
	defer func() { put.within = put.within[:len(put.within)-1] }()
	put.sheets[name] = put.carried("text/css;charset=utf-8", put.sheet(put.file(name), path.Dir(name)))
	return put.sheets[name]
}

// module has a script the page runs as a module in the page's import map, with
// those it imports, and answers the name they import it by.
func (put *putting) module(name string, content []byte) string {
	known := moduleScheme + (&url.URL{Path: name}).EscapedPath()
	if _, held := put.modules[known]; !held {
		put.modules[known] = ""
		put.modules[known] = put.carried("text/javascript;charset=utf-8", put.script(name, content))
	}
	return known
}

// script is a script's text, what it imports of the package by the names the
// page's import map leads on from, and its own address said, which it has none of here.
func (put *putting) script(name string, content []byte) []byte {
	renamed := func(match [][]byte) []byte {
		written := theOne(match[1:]...)
		if !strings.HasPrefix(written, "./") && !strings.HasPrefix(written, "../") {
			return match[0]
		}
		file, _, imported := put.at(written, path.Dir(name))
		if ext := path.Ext(file); imported == nil || ext != ".js" && ext != ".mjs" {
			return match[0]
		}
		at := bytes.LastIndex(match[0], []byte(written))
		return slices.Concat(match[0][:at-1], []byte(`"`+put.module(file, imported)+`"`), match[0][at+len(written)+1:])
	}
	content = replaceEach(importWritten, content, renamed)
	content = replaceEach(importCalled, content, renamed)
	here, _ := json.Marshal(put.folder + (&url.URL{Path: name}).EscapedPath())
	return moduleURL.ReplaceAllLiteral(content, fmt.Appendf(nil, "new URL(%s,document.baseURI).href", here))
}

func replaceEach(pattern *regexp.Regexp, content []byte, with func(match [][]byte) []byte) []byte {
	made, last := []byte(nil), 0
	for _, at := range pattern.FindAllSubmatchIndex(content, -1) {
		match := make([][]byte, len(at)/2)
		for each := range match {
			if at[2*each] >= 0 {
				match[each] = content[at[2*each]:at[2*each+1]]
			}
		}
		made = append(append(made, content[last:at[0]]...), with(match)...)
		last = at[1]
	}
	return append(made, content[last:]...)
}

func (put *putting) page(page []byte) PageInOne {
	made, whole := PageInOne{}, bytes.Buffer{}
	tokens, inside := html.NewTokenizer(bytes.NewReader(page)), atom.Atom(0)
	for {
		kind := tokens.Next()
		if kind == html.ErrorToken {
			break
		}
		raw := bytes.Clone(tokens.Raw())
		switch kind {
		case html.StartTagToken, html.SelfClosingTagToken:
			token := tokens.Token()
			inside = token.DataAtom
			if said, changed := put.tag(&token, &made); changed {
				raw = []byte(said)
			}
		case html.TextToken:
			switch inside {
			case atom.Style:
				raw = put.sheet(raw, put.beside...)
			case atom.Title:
				if made.Title == "" {
					made.Title = strings.TrimSpace(html.UnescapeString(string(raw)))
				}
			}
		default:
			inside = 0
		}
		whole.Write(raw)
	}
	made.Page = whole.Bytes()
	if len(put.modules) > 0 {
		text, _ := json.Marshal(map[string]any{"imports": put.modules})
		made.ImportMap = string(text)
		made.Page = firstInHead(made.Page, []byte(`<script type="importmap">`+made.ImportMap+`</script>`))
	}
	return made
}

func said(token *html.Token, key string) string {
	for _, attribute := range token.Attr {
		if attribute.Key == key {
			return attribute.Val
		}
	}
	return ""
}

func without(token *html.Token, keys ...string) {
	token.Attr = slices.DeleteFunc(token.Attr, func(each html.Attribute) bool { return slices.Contains(keys, each.Key) })
}

// say changes an attribute that is there.
func say(token *html.Token, key string, with func(string) string) bool {
	for index, attribute := range token.Attr {
		if attribute.Key == key && attribute.Val != "" {
			token.Attr[index].Val = with(attribute.Val)
			return token.Attr[index].Val != attribute.Val
		}
	}
	return false
}

// tag is a tag of the page's with what it names in it, and whether that
// changed it. It notes what the page around says for the page.
func (put *putting) tag(token *html.Token, made *PageInOne) (string, bool) {
	changed := say(token, "style", func(style string) string { return string(put.sheet([]byte(style), put.beside...)) })
	shown := func(address string) string { return put.shown(address, put.beside...) }
	switch token.DataAtom {
	case atom.Html:
		made.Lang = said(token, "lang")
	case atom.Meta:
		switch content := said(token, "content"); strings.ToLower(said(token, "name")) {
		case "viewport":
			made.Viewport = content
		case "theme-color":
			made.Color = content
		}
	case atom.Script:
		name, _, content := put.at(said(token, "src"), put.beside...)
		if content == nil {
			break
		}
		without(token, "integrity", "crossorigin")
		return put.scripted(token, name, content), true
	case atom.Link:
		return put.linked(token, made, changed)
	case atom.Img, atom.Source:
		changed = say(token, "srcset", func(set string) string { return eachPicture(set, shown) }) || changed
		changed = say(token, "src", shown) || changed
	case atom.Video, atom.Audio, atom.Track, atom.Input:
		changed = say(token, "poster", shown) || changed
		changed = say(token, "src", shown) || changed
	case atom.Image:
		changed = say(token, "href", shown) || changed
	}
	return token.String(), changed
}

// scripted is a <script> with its file in it: a module by its name in the
// import map, so that one the others import too is the one module.
func (put *putting) scripted(token *html.Token, name string, content []byte) string {
	address := ""
	if strings.EqualFold(strings.TrimSpace(said(token, "type")), "module") {
		named, _ := json.Marshal(put.module(name, content))
		address = put.carried("text/javascript;charset=utf-8", slices.Concat([]byte("import "), named))
	} else {
		address = put.carried("text/javascript;charset=utf-8", put.script(name, content))
	}
	say(token, "src", func(string) string { return address })
	return token.String()
}

func (put *putting) linked(token *html.Token, made *PageInOne, changed bool) (string, bool) {
	kinds := strings.Fields(strings.ToLower(said(token, "rel")))
	is := func(kind string) bool { return slices.Contains(kinds, kind) }
	name, _, content := put.at(said(token, "href"), put.beside...)
	switch {
	case is("icon"):
		if content != nil && made.Icon == "" {
			made.Icon = put.shown(said(token, "href"), put.beside...)
		}
	case content == nil:
	case is("stylesheet"):
		without(token, "integrity", "crossorigin")
		say(token, "href", func(string) string { return put.styles(name) })
		return token.String(), true
	case is("modulepreload"), is("preload"), is("prefetch"):
		// It is in the page already.
		return "", true
	}
	return token.String(), changed
}

// eachPicture is a srcset with each of its addresses changed.
func eachPicture(set string, with func(string) string) string {
	made := []string{}
	for _, candidate := range strings.Split(set, ",") {
		if address, size, _ := strings.Cut(strings.TrimSpace(candidate), " "); address != "" {
			made = append(made, strings.TrimSpace(with(address)+" "+size))
		}
	}
	return strings.Join(made, ", ")
}
