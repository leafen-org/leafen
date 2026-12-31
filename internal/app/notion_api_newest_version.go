package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/mail"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The public API also takes the version after the one its endpoints are
// written in (notionCurrentAPIVersion): 2026-12-01, which reads seven things
// another way. A request at it is served as the served version's, and what
// differs is asked of its reading (notionAPIReadingOf) where it is read:
//
//   - a data source's query and a search give each page's title alone unless
//     filter_properties names more (notionAnsweredProperties);
//   - a status filter's equals and does_not_equal name options alone, a
//     group having operators of its own (notion_view_filter_status_groups.go);
//   - Markdown is "v2", and "v1" is refused;
//   - replace_content_range is refused, naming update_content;
//   - insert_content's after is an after_content position's anchor;
//   - someone without a name has the name null, not their address;
//   - a person property limited to one takes one.
//
// Nothing stored keeps which version wrote it.

const notionNewestAPIVersion = "2026-12-01"

type notionNewestVersionAskedKey struct{}

// serveNotionAtNewestVersion serves a request at 2026-12-01 as the served
// version's, with what that version reads another way read so.
func serveNotionAtNewestVersion(event *core.RequestEvent, serve func() error) error {
	event.Request = event.Request.WithContext(context.WithValue(event.Request.Context(), notionNewestVersionAskedKey{}, true))
	event.Request.Header.Set("Notion-Version", notionCurrentAPIVersion)
	return serveNotionRenamed(event, serve, notionNewestVersionAnswer)
}

// notionAskedAtNewestVersion reports whether a request came at 2026-12-01.
func notionAskedAtNewestVersion(request *http.Request) bool {
	asked, _ := request.Context().Value(notionNewestVersionAskedKey{}).(bool)
	return asked
}

// notionNewestVersionAnswer gives an answer the names 2026-12-01 gives
// people: their own, and null for someone without one, whom an answer names
// by their address or by nothing. The rest of it stays as written.
func notionNewestVersionAnswer(body []byte) []byte {
	if !bytes.Contains(body, []byte(`"person"`)) {
		return body
	}
	answer := notionJSONAnswer{body: body}
	if _, ok := answer.read(notionJSONSpace(body, 0), 0, 0, false, 0); !ok {
		return body
	}
	var out bytes.Buffer
	written := int32(0)
	for index, node := range answer.nodes {
		if name := answer.namelessPerson(index); node.open == '{' && name > 0 {
			out.Write(body[written:answer.nodes[name].start])
			out.WriteString("null")
			written = answer.nodes[name].end
		}
	}
	if written == 0 {
		return body
	}
	out.Write(body[written:])
	return out.Bytes()
}

// namelessPerson is where the object at index holds its name when it is a
// person without one of their own, and 0 for any other. A reader who isn't
// given the person's address isn't given it as their name either.
func (answer *notionJSONAnswer) namelessPerson(index int) int {
	if string(answer.stringMember(index, "object")) != "user" || string(answer.stringMember(index, "type")) != "person" {
		return 0
	}
	name, email := 0, []byte(nil)
	for child := index + 1; child < int(answer.nodes[index].next); child = int(answer.nodes[child].next) {
		if answer.keyIs(child, "name") && answer.body[answer.nodes[child].start] == '"' {
			name = child
		} else if answer.keyIs(child, "person") {
			email = answer.stringMember(child, "email")
		}
	}
	own := bytes.TrimSpace(answer.stringMember(index, "name"))
	if len(own) == 0 || bytes.EqualFold(own, email) {
		return name
	}
	if address, err := mail.ParseAddress(string(own)); len(email) == 0 && err == nil && address.Address == string(own) {
		return name
	}
	return 0
}

const (
	notionMarkdownVersion1Gone = "`markdown_version` is \"v2\" at Notion-Version " + notionNewestAPIVersion +
		": leave it out or send \"v2\", and write Notion-flavored Markdown."
	notionReplaceRangeGone = "Notion-Version " + notionNewestAPIVersion + " has no `replace_content_range`: " +
		"send `update_content`, with the text to change as `old_str` and what it becomes as `new_str`."
)

// notionReadingRefused is what a request's reading refuses of a query or a
// body its endpoint's shape takes: Markdown in "v1", and a range of a page's
// Markdown replaced.
func notionReadingRefused(reading notionAPIReading, route *notionRouteShape, given *notionValue) string {
	if !reading.MarkdownVersion2 {
		return ""
	}
	switch route.path {
	case "pages", "pages/*/markdown", "comments", "comments/*":
	default:
		return ""
	}
	if version := given.field("markdown_version"); version != nil && version.text != notionMarkdownVersion2 {
		return notionMarkdownVersion1Gone
	}
	if change := given.field("type"); route.path == "pages/*/markdown" && change != nil && change.text == "replace_content_range" {
		return notionReplaceRangeGone
	}
	return ""
}

// markdownVersion is the Markdown version a request writes or reads, given
// the one it names.
func (reading notionAPIReading) markdownVersion(given string) string {
	if given == "" && reading.MarkdownVersion2 {
		return notionMarkdownVersion2
	}
	return given
}

// placedInsert reads insert_content's after as an after_content position's
// anchor, where the reading takes it so.
func (reading notionAPIReading) placedInsert(insert *notionMarkdownInsertContentRequest) {
	if reading.AfterIsAnchor && insert != nil && insert.After != "" && insert.Position == nil {
		insert.Position, insert.After = &notionMarkdownInsertPosition{Type: "after_content", Anchor: insert.After}, ""
	}
}

// notionPropertyHoldsOne reports whether a property is limited to one.
func notionPropertyHoldsOne(config string) bool {
	set := map[string]any{}
	return json.Unmarshal([]byte(config), &set) == nil && databaseRelationLimit(set) == 1
}

// notionNewestVersionObject is an object a webhook sends as 2026-12-01 gives
// it.
func notionNewestVersionObject(object map[string]any) (json.RawMessage, error) {
	var written bytes.Buffer
	encoder := json.NewEncoder(&written)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(object); err != nil {
		return nil, err
	}
	return notionNewestVersionAnswer(bytes.TrimRight(written.Bytes(), "\n")), nil
}
