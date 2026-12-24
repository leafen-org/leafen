package platform

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// unnamedScripts is the policy's word that lets a page run whatever script stands in it.
const unnamedScripts = "'unsafe-inline'"

// writtenAlone narrows a page's policy to run, of the scripts that stand in
// the page itself, those written in its HTML as it goes out, each named by its
// digest: a script that came into the page any other way — words someone typed
// that the app put in it as HTML, with a handler in an attribute or a <script>
// — runs nowhere. Scripts in files of the app's own run as before. The page is
// as it goes out, with what Leafen writes in it.
func writtenAlone(policy string, page []byte) string {
	directives := strings.Split(policy, "; ")
	for index, directive := range directives {
		sources := strings.Fields(directive)
		at := slices.Index(sources, unnamedScripts)
		if len(sources) == 0 || sources[0] != "script-src" || at < 0 {
			continue
		}
		directives[index] = strings.Join(slices.Replace(sources, at, at+1, writtenScripts(page)...), " ")
	}
	return strings.Join(directives, "; ")
}

// writtenScripts name the scripts written in a page's HTML as a policy does,
// by the digest of each one's text as a browser reads it.
func writtenScripts(page []byte) []string {
	names, tokens, inScript := []string{}, html.NewTokenizer(bytes.NewReader(page)), false
	for {
		switch kind := tokens.Next(); kind {
		case html.ErrorToken:
			return names
		case html.StartTagToken, html.SelfClosingTagToken:
			tag, more := tokens.TagName()
			inScript = string(tag) == "script" && runsWritten(tokens, more)
		case html.TextToken:
			if !inScript {
				continue
			}
			sum := sha256.Sum256(tokens.Text())
			if name := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"; !slices.Contains(names, name) {
				names = append(names, name)
			}
			inScript = false
		default:
			inScript = false
		}
	}
}

// runsWritten says a script's tag is of one that a browser runs from the page
// itself: with no file named, and of a type that is a script's.
func runsWritten(tokens *html.Tokenizer, more bool) bool {
	kind := ""
	for more {
		var name, value []byte
		name, value, more = tokens.TagAttr()
		switch string(name) {
		case "src":
			return false
		case "type":
			kind = strings.ToLower(strings.TrimSpace(string(value)))
		}
	}
	return kind == "" || kind == "module" || kind == "importmap" || strings.Contains(kind, "script")
}
