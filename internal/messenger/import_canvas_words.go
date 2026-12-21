package messenger

import (
	"io"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// A canvas of an export as Markdown: Slack gives its canvases as HTML (a
// canvas's download), headings, lines, lists and checklists, quotes, code,
// and the people it names as controls; the canvas here is made of the
// Markdown (canvasdoc.FromMarkdown). Whatever else it holds comes as its
// words.

// canvasPerson is a person a canvas's HTML names (@U…).
var canvasPerson = regexp.MustCompile(`^@([UW][A-Z0-9]+)$`)

// canvasMarkdown is a canvas's HTML as Markdown, the people it names as
// they are here (here, by their IDs on Slack; one not here stays a name).
func canvasMarkdown(page io.Reader, here func(slack string) string) (string, error) {
	root, err := html.Parse(page)
	if err != nil {
		return "", err
	}
	written := &canvasWriter{here: here}
	written.blocks(root, "")
	return strings.TrimSpace(written.out.String()) + "\n", nil
}

type canvasWriter struct {
	out  strings.Builder
	here func(string) string
}

func classOf(node *html.Node) string {
	for _, attr := range node.Attr {
		if attr.Key == "class" {
			return attr.Val
		}
	}
	return ""
}

// blocks writes a node's blocks, each line led by lead (a list's or a
// quote's).
func (w *canvasWriter) blocks(node *html.Node, lead string) {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type != html.ElementNode {
			if words := strings.TrimSpace(child.Data); child.Type == html.TextNode && words != "" {
				w.line(lead, w.inline(child))
			}
			continue
		}
		switch child.Data {
		case "h1", "h2", "h3", "h4", "h5", "h6":
			level := min(int(child.Data[1]-'0'), 3)
			w.line(lead, strings.Repeat("#", level)+" "+w.inline(child))
		case "p":
			w.line(lead, w.inline(child))
		case "ul", "ol":
			w.list(child, lead)
		case "blockquote":
			w.blocks(child, lead+"> ")
		case "pre":
			w.line(lead, "```")
			for _, one := range strings.Split(strings.TrimRight(textOf(child), "\n"), "\n") {
				w.out.WriteString(lead + one + "\n")
			}
			w.line(lead, "```")
		case "hr":
			w.line(lead, "---")
		case "br":
		default:
			w.blocks(child, lead)
		}
	}
}

// list writes a list's items, a checklist's as tasks.
func (w *canvasWriter) list(list *html.Node, lead string) {
	tasks := strings.Contains(classOf(list), "checklist")
	number := 0
	for item := list.FirstChild; item != nil; item = item.NextSibling {
		if item.Type != html.ElementNode || item.Data != "li" {
			continue
		}
		number++
		mark := "- "
		if list.Data == "ol" {
			mark = strconv.Itoa(number) + ". "
		}
		if tasks {
			mark = "- [ ] "
			if strings.Contains(classOf(item), "checked") {
				mark = "- [x] "
			}
		}
		// The item's own words, then what is nested in it.
		words, nested := []string{}, []*html.Node{}
		for part := item.FirstChild; part != nil; part = part.NextSibling {
			if part.Type == html.ElementNode && (part.Data == "ul" || part.Data == "ol") {
				nested = append(nested, part)
				continue
			}
			words = append(words, w.inline(part))
		}
		w.out.WriteString(lead + mark + strings.TrimSpace(strings.Join(words, "")) + "\n")
		for _, inner := range nested {
			w.list(inner, lead+"  ")
		}
	}
	w.out.WriteString("\n")
}

func (w *canvasWriter) line(lead, words string) {
	if strings.TrimSpace(words) == "" {
		return
	}
	w.out.WriteString(lead + strings.TrimSpace(words) + "\n\n")
}

// inline is a node's words with their marks.
func (w *canvasWriter) inline(node *html.Node) string {
	if node.Type == html.TextNode {
		return strings.ReplaceAll(node.Data, "\n", " ")
	}
	if node.Type != html.ElementNode {
		return ""
	}
	inner := func() string {
		words := ""
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			words += w.inline(child)
		}
		return words
	}
	switch node.Data {
	case "br":
		return " "
	case "b", "strong":
		return wrap("**", inner())
	case "i", "em":
		return wrap("_", inner())
	case "s", "del", "strike":
		return wrap("~~", inner())
	case "code":
		return wrap("`", inner())
	case "control":
		// A person it names, as they are here.
		words := strings.TrimSpace(textOf(node))
		if found := canvasPerson.FindStringSubmatch(words); found != nil {
			if id := w.here(found[1]); id != "" {
				return "<@" + id + ">"
			}
		}
		return words
	case "a":
		words := inner()
		for _, attr := range node.Attr {
			if attr.Key == "href" && (strings.HasPrefix(attr.Val, "https://") || strings.HasPrefix(attr.Val, "http://")) {
				return "[" + words + "](" + attr.Val + ")"
			}
		}
		return words
	}
	return inner()
}

// wrap marks words, the spaces around them left outside.
func wrap(mark, words string) string {
	trimmed := strings.TrimSpace(words)
	if trimmed == "" {
		return words
	}
	start := words[:strings.Index(words, trimmed)]
	return start + mark + trimmed + mark + words[len(start)+len(trimmed):]
}

func textOf(node *html.Node) string {
	if node.Type == html.TextNode {
		return node.Data
	}
	words := ""
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		words += textOf(child)
	}
	return words
}
