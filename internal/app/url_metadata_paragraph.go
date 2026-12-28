package app

import (
	"strings"

	nethtml "golang.org/x/net/html"
)

// urlMetadataParagraph is what describes a page without a description tag:
// its first paragraph with words in it, as a browser reads the page — its
// words and the links, bold and other inline parts among them run on as
// written ("In geometry, a square", not "In geometry , a square"), a line
// break parting them, and a paragraph ending where HTML ends it (an unclosed
// <p> before a <blockquote> is an empty paragraph, the quotation none).
//
// Only the page's own text describes it: a menu's words, and those the page
// does not show, never do (go.dev/doc keeps a dozen paragraphs in the menu of
// its header, before its text). What stands around the text — a header, a
// footer, an aside — describes a page that has no other paragraph.
func urlMetadataParagraph(page string) string {
	document, err := nethtml.Parse(strings.NewReader(page))
	if err != nil {
		return "" // Nested deeper than the parser goes: its title is its card.
	}
	aroundText := ""
	var read func(parent *nethtml.Node, around bool) string
	read = func(parent *nethtml.Node, around bool) string {
		for node := parent.FirstChild; node != nil; node = node.NextSibling {
			if node.Type != nethtml.ElementNode || urlMetadataUnread(node) {
				continue
			}
			if node.Data != "p" {
				if words := read(node, around || urlMetadataAroundText(node)); words != "" {
					return words
				}
				continue
			}
			words := urlMetadataParagraphWords(node)
			if !around && words != "" {
				return words
			}
			aroundText = firstNonempty(aroundText, words)
		}
		return ""
	}
	return firstNonempty(read(document, false), aroundText)
}

// urlMetadataParagraphWords is a paragraph's text, up to a description's length.
func urlMetadataParagraphWords(paragraph *nethtml.Node) string {
	var words strings.Builder
	var write func(*nethtml.Node)
	write = func(parent *nethtml.Node) {
		for node := parent.FirstChild; node != nil && words.Len() <= 4*urlMetadataMaxDescriptionRunes; node = node.NextSibling {
			switch {
			case node.Type == nethtml.TextNode:
				words.WriteString(node.Data)
			case node.Type != nethtml.ElementNode || urlMetadataUnread(node):
			case node.Data == "br":
				words.WriteString(" ")
			default:
				write(node)
			}
		}
	}
	write(paragraph)
	if strings.TrimSpace(words.String()) == "" {
		return ""
	}
	return words.String()
}

// urlMetadataUnread is an element whose words are none of the page's text: a
// menu, code and other parts that hold no words to show, and what the page
// hides — but the whole of it, which some pages hide until they are ready.
func urlMetadataUnread(node *nethtml.Node) bool {
	switch node.Data {
	case "html", "body":
		return false
	case "nav", "script", "style", "noscript", "template", "head", "svg":
		return true
	}
	for _, attribute := range node.Attr {
		switch strings.ToLower(attribute.Key) {
		case "hidden":
			return true
		case "aria-hidden":
			if strings.EqualFold(strings.TrimSpace(attribute.Val), "true") {
				return true
			}
		case "role":
			if urlMetadataFirstRole(attribute.Val) == "navigation" {
				return true
			}
		case "style":
			style := strings.ToLower(strings.Join(strings.Fields(attribute.Val), ""))
			if strings.Contains(style, "display:none") || strings.Contains(style, "visibility:hidden") {
				return true
			}
		}
	}
	return false
}

// urlMetadataAroundText is an element that stands around a page's text, by
// its name or by the role a page gives another one.
func urlMetadataAroundText(node *nethtml.Node) bool {
	switch node.Data {
	case "header", "footer", "aside":
		return true
	}
	for _, attribute := range node.Attr {
		if strings.EqualFold(attribute.Key, "role") {
			switch urlMetadataFirstRole(attribute.Val) {
			case "banner", "contentinfo", "complementary":
				return true
			}
		}
	}
	return false
}

func urlMetadataFirstRole(value string) string {
	roles := strings.Fields(strings.ToLower(value))
	if len(roles) == 0 {
		return ""
	}
	return roles[0]
}
