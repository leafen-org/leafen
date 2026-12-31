package organization

import (
	"encoding/json"
	"slices"
	"strings"

	leafen "leafen.org/leafen/internal/app"

	"golang.org/x/text/unicode/norm"
)

// What a search for words looks in: what people wrote and named, of each kind
// of item, and nothing else its content has. The places are written down here
// alone, for a page found and for what is cut to its words alike. A field an
// item gets later isn't looked in until it is written down here too: the words
// were looked for in the content as the file writes it, and a search for
// "title" was of every page there is, "status" of every file and "red" of
// every block of that color.

// written is what people wrote and named of an item, each text by itself.
func (item discoveryItem) written() []string {
	texts, content := []string{}, item.Content
	take := func(fields ...string) {
		for _, field := range fields {
			if text, plain := content[field].(string); plain {
				texts = append(texts, text)
			}
		}
	}
	links, _ := content[discoveryLinksKey].([]leafen.EvidenceLink)
	texts = append(texts, discoveryLinksWritten(links)...)
	switch item.Type {
	case "page":
		take("title", "body")
		for name, value := range discoveryPropertiesOf(item) {
			texts = append(texts, discoveryPropertyWritten(name, value)...)
		}
	case "block":
		take("plainText")
		texts = append(texts, leafen.BlockSetWords(content["block"])...)
	case "comment", "deleted_comment", "comment_version":
		// Its plainText says a suggested edit in the server's words around
		// the person's: "Replace: “…”".
		take("pageTitle")
		texts = append(texts, item.said...)
		files, _ := content["attachments"].([]leafen.EvidenceCommentFile)
		for _, file := range files {
			texts = append(texts, file.Name)
		}
	case "file":
		take("name")
	case "page_version":
		take("title", "text")
	}
	return texts
}

// discoveryLinksKey is the field a content, and a text property, has its links in.
const discoveryLinksKey = "links"

// discoveryLinksWritten are the addresses among links that a person wrote.
func discoveryLinksWritten(links []leafen.EvidenceLink) []string {
	addresses := []string{}
	for _, link := range links {
		if link.Outside() {
			addresses = append(addresses, link.URL)
		}
	}
	return addresses
}

func discoveryPropertiesOf(item discoveryItem) map[string]any {
	properties, _ := item.Content["properties"].(map[string]any)
	return properties
}

// discoveryPropertyWritten is a database item's property by its name and by
// what its value says (organization_discovery_values.go), a text whole however
// it is formatted: a person by name and address and a related item by its title,
// and neither by an ID. A checkbox says nothing.
func discoveryPropertyWritten(name string, property any) []string {
	texts := []string{name}
	encoded, err := json.Marshal(property)
	if err != nil {
		return texts
	}
	kind, value := discoveryValue(encoded)
	texts = append(texts, discoveryLinksWritten(discoveryValueLinks(encoded))...)
	for _, person := range valuePeople(kind, value) {
		texts = append(texts, person.Name, person.Person.Email)
	}
	for _, item := range valueRelated(kind, value) {
		if item.Title != nil {
			texts = append(texts, *item.Title)
		}
	}
	switch kind {
	case "title", "rich_text":
		line := strings.Builder{}
		for _, part := range discoveryRead[[]discoveryPropertyPart](value) {
			line.WriteString(part.PlainText)
		}
		texts = append(texts, line.String())
	case "multi_select", "files":
		for _, part := range discoveryRead[[]discoveryPropertyPart](value) {
			texts = append(texts, part.Name, part.External.URL)
		}
	case "select", "status", "place", "location", "date":
		part := discoveryRead[discoveryPropertyPart](value)
		texts = append(texts, part.Name, part.Address, part.Start, part.End)
	case "verification":
		if date := discoveryRead[discoveryPropertyPart](value).Date; date != nil {
			texts = append(texts, date.Start, date.End)
		}
	case "url", "email", "phone_number", "created_time", "last_edited_time":
		texts = append(texts, discoveryRead[string](value))
	case "number":
		texts = append(texts, discoveryNumberText(discoveryRead[json.Number](value)))
	case "unique_id":
		texts = append(texts, discoveryRead[discoveryPropertyPart](value).uniqueID())
	}
	return texts
}

// organizationDiscoveryFolded is a search's words as texts are looked in for
// them.
func organizationDiscoveryFolded(query string) string { return organizationDiscoveryFold.String(query) }

// organizationDiscoveryHolds says whether a text holds words folded already
// (organizationDiscoveryFolded).
func organizationDiscoveryHolds(text, folded string) bool {
	return strings.Contains(organizationDiscoveryFold.String(norm.NFKC.String(text)), folded)
}

// organizationDiscoverySays says whether one of the texts holds a search's
// words; a search with none is of everything.
func organizationDiscoverySays(texts []string, query string) bool {
	folded := organizationDiscoveryFolded(query)
	return query == "" || slices.ContainsFunc(texts, func(text string) bool { return organizationDiscoveryHolds(text, folded) })
}
