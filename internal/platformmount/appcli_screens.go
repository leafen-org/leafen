//go:build !leafen_noapps

package platformmount

import (
	"bytes"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"leafen.org/leafen/internal/appwords"
)

// What a screen's pages lack for whoever hears them read or goes by the
// keyboard, of the two that are left out most: a button with no words, such as
// one that is a picture alone, and a field with no name. Only the pages in the
// package are looked at: what the app's script draws, its maker looks at.

// screenNotes are those of an app's pages, each named by its page.
func screenNotes(files map[string][]byte) []string {
	names := []string{}
	for name := range files {
		if strings.HasPrefix(name, "ui/") && strings.HasSuffix(name, ".html") {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	notes := []string{}
	for _, name := range names {
		page, err := html.Parse(bytes.NewReader(files[name]))
		if err != nil {
			continue
		}
		labelled := map[string]bool{}
		for node := range page.Descendants() {
			if node.DataAtom == atom.Label && hasWords(node) {
				labelled[attribute(node, "for")] = true
			}
		}
		for node := range page.Descendants() {
			switch {
			case attribute(node, "aria-label") != "" || attribute(node, "aria-labelledby") != "" || attribute(node, "title") != "":
			case node.DataAtom == atom.Button && !hasWords(node):
				notes = append(notes, fmt.Sprintf("%s has a button with no words (%s): give it text or an aria-label", name, opening(node)))
			case isField(node) && !(attribute(node, "id") != "" && labelled[attribute(node, "id")]) && !withinLabel(node):
				notes = append(notes, fmt.Sprintf("%s has a field with no name (%s): give it a label or an aria-label", name, opening(node)))
			}
		}
	}
	return notes
}

// sdkModules are the SDK's screen modules that its leafen.js reads apart from
// itself, and what a screen calls what they are for.
var sdkModules = []struct {
	file  string
	calls []string
}{{"leafen-room.js", []string{"joinRoom", "joinDoc"}}, {"leafen-doc.js", []string{"joinDoc"}}}

// modulesApart says which of them an app calls and hasn't, as one that took a
// newer leafen.js alone: its screen opens, and only joining a room fails.
func modulesApart(files map[string][]byte) []string {
	const module = "leafen.js"
	notes := []string{}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if path.Base(name) != module {
			continue
		}
		folder := strings.TrimSuffix(name, module)
		for _, each := range sdkModules {
			if _, has := files[folder+each.file]; has || !bytes.Contains(files[name], []byte("./"+each.file)) {
				continue
			}
			if at := slices.IndexFunc(each.calls, func(call string) bool { return callsFrom(files, folder, call) }); at >= 0 {
				notes = append(notes, fmt.Sprintf("%s goes with %s, which isn't beside it, and %s fails without it: put it there from a "+
					"Leafen server's /a/_platform/sdk/, or the folder a new `leafen app init` makes", name, each.file, each.calls[at]))
			}
		}
	}
	return notes
}

// callsFrom is whether a script or a page of a folder, the SDK's own aside, names something.
func callsFrom(files map[string][]byte, folder, name string) bool {
	for file, content := range files {
		kind := path.Ext(file)
		if strings.HasPrefix(file, folder) && (kind == ".js" || kind == ".mjs" || kind == ".html") &&
			!strings.HasPrefix(file, folder+"leafen") && bytes.Contains(content, []byte(name)) {
			return true
		}
	}
	return false
}

// saysLanguages says how many languages an app's screen speaks, which isn't
// amiss in an app: `leafen app dev`, which packs it at every change, leaves it out.
func saysLanguages(folder string, stderr io.Writer) {
	if spoken := appwords.Spoken(folder); spoken != "" {
		fmt.Fprintln(stderr, spoken)
	}
}

func attribute(node *html.Node, name string) string {
	for _, each := range node.Attr {
		if each.Key == name {
			return strings.TrimSpace(each.Val)
		}
	}
	return ""
}

func isField(node *html.Node) bool {
	switch node.DataAtom {
	case atom.Select, atom.Textarea:
		return true
	case atom.Input:
		return !slices.Contains([]string{"hidden", "submit", "reset", "button", "image"}, strings.ToLower(attribute(node, "type")))
	}
	return false
}

// hasWords says whether something in a page says anything: text, or a picture's own words.
func hasWords(node *html.Node) bool {
	for each := range node.Descendants() {
		if each.Type == html.TextNode && strings.TrimSpace(each.Data) != "" || attribute(each, "alt") != "" || attribute(each, "aria-label") != "" {
			return true
		}
	}
	return false
}

func withinLabel(node *html.Node) bool {
	for each := range node.Ancestors() {
		if each.DataAtom == atom.Label && hasWords(each) {
			return true
		}
	}
	return false
}

// opening is an element's tag as its page has it, for its maker to find it by.
func opening(node *html.Node) string {
	said := "<" + node.Data
	for _, each := range node.Attr {
		if each.Key == "id" || each.Key == "class" || each.Key == "name" || each.Key == "type" {
			said += fmt.Sprintf(" %s=%q", each.Key, each.Val)
		}
	}
	return said + ">"
}
