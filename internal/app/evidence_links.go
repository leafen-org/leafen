package app

import (
	"slices"
	"strings"
)

// Where the links in an evidence file's words go. A page's text and an item's
// came without the addresses they link to, so a file said "here" and not where,
// and a search for an address found none of them; a comment's and a bookmark's
// were in the items file alone. Whatever says something has its links beside
// it, by the words each is on.

// EvidenceLink is a link and the words it is on: "" for an address by itself,
// as a bookmark's, a picture's or a button's.
type EvidenceLink struct {
	Text string `json:"text,omitempty"`
	URL  string `json:"url"`
	// Line is which line of an earlier version's words it is on.
	Line int `json:"-"`
}

// Outside says whether it goes where a person sent it, not to a page of the
// server's by an ID nobody wrote.
func (link EvidenceLink) Outside() bool { return linksOutside(link.URL) }

// evidenceLinksWith adds a piece of text to the links before it: a link over
// pieces formatted apart is one link.
func evidenceLinksWith(links []EvidenceLink, joined bool, piece EvidenceLink) []EvidenceLink {
	if last := len(links) - 1; joined && last >= 0 && links[last].URL == piece.URL {
		links[last].Text += piece.Text
		return links
	}
	return append(links, piece)
}

// evidenceSpanLinks are the links of a text, in its order.
func evidenceSpanLinks(spans []graphTextSpan) []EvidenceLink {
	links, before := []EvidenceLink{}, ""
	for _, span := range spans {
		if span.Link != "" {
			links = evidenceLinksWith(links, span.Link == before, EvidenceLink{Text: span.Text, URL: span.Link})
		}
		before = span.Link
	}
	return links
}

// evidenceRunLinks are those of a text as the page's history keeps it, whose
// first line is the one given.
func evidenceRunLinks(runs []pageHistoryTextRun, line int) []EvidenceLink {
	links, before := []EvidenceLink{}, ""
	for _, run := range runs {
		address, _ := run.Attributes["link"].(string)
		if address != "" {
			links = evidenceLinksWith(links, address == before, EvidenceLink{Text: run.Insert, URL: address, Line: line})
		}
		before = address
		line += strings.Count(run.Insert, "\n")
	}
	return links
}

// blockLinks are a block's links: its text's as its page's document has it, or
// its content does where that has none, and those its content keeps — a
// caption's, a table row's cells', a bookmark's, a picture's, a button's.
func blockLinks(spans []graphTextSpan, content map[string]any) []EvidenceLink {
	links := evidenceSpanLinks(spans)
	if len(spans) > 0 {
		kept := make(map[string]any, len(content))
		for field, value := range content {
			if field != "notionRichTextSpans" && field != "rich" {
				kept[field] = value
			}
		}
		content = kept
	}
	blockContentLinks(content, func(link EvidenceLink) {
		if !slices.Contains(links, link) {
			links = append(links, link)
		}
	})
	return links
}

// blockContentLinks says the links a block's content holds, its fields in a set
// order. An address of the server's own file is no link, and neither is a
// picture written out in its address.
func blockContentLinks(value any, say func(EvidenceLink)) {
	switch typed := value.(type) {
	case []any:
		pending, before := []EvidenceLink{}, ""
		for _, item := range typed {
			piece, _ := item.(map[string]any)
			text, rich := piece["text"].(string)
			address, _ := piece["link"].(string)
			if !rich {
				blockContentLinks(item, func(link EvidenceLink) { pending = append(pending, link) })
				address = ""
			} else if address != "" {
				pending = evidenceLinksWith(pending, address == before, EvidenceLink{Text: text, URL: address})
			}
			before = address
		}
		for _, link := range pending {
			say(link)
		}
	case map[string]any:
		fields := make([]string, 0, len(typed))
		for field := range typed {
			fields = append(fields, field)
		}
		slices.Sort(fields)
		for _, field := range fields {
			address, plain := typed[field].(string)
			if !plain {
				blockContentLinks(typed[field], say)
			} else if blockAddressField(field) && linksOutside(address) && !strings.HasPrefix(strings.ToLower(address), "data:") {
				say(EvidenceLink{URL: address})
			}
		}
	}
}

func blockAddressField(field string) bool {
	return field == "url" || field == "link" || field == "imageLink"
}
