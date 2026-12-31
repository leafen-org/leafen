package app

import (
	"regexp"
	"slices"
	"strings"
)

// An MCP write's inline Markdown — a page's title, a database page's title
// or text value, a comment, a reply or a comment's new words, a suggested
// edit's words — is read by one reader (mcpInlineMarkdownSpans): its tags
// first as a page's body reads the tags standing in its text
// (notionMarkdownRepair.tag) — v1's mentions and date (<mention-user>,
// <mention-page>, <mention-database>, <mention-data-source>,
// <mention-date>) as the <mention> or <date> each becomes, HTML put right
// or taken out (<mark>, <kbd>, <div>, <script> …), a tag neither reads kept
// as its words — each said once in the body's words, then as a value reads
// its text (mcpPropertyMarkdownSpans). Notion's MCP keeps the older tags in
// a title, a value and a comment as words and says nothing (seen 2026-11-11
// and 2026-11-16, its reading the Public API's "v2" comment keeps); an agent
// that mentions a person so in a comment is told it succeeded while the
// comment mentions no one and notifies no one (2026-11-24, an agent's real
// use), so Leafen reads them as its body does and says so. An older
// mention's tag whose <mention> mentions nothing — an ID alone for its url,
// as an agent writes one from the IDs the tools give, a url naming no one —
// is one the body refuses; a title or a value keeps it as its words, as it
// keeps such a <mention> (notionMarkdownValueMentionsNothing): closed in
// itself as written, not as the <mention> it would become, a pair the words
// between its tags, and says why in the body's words rather than that it was
// read as a mention (mcpInlineValueTags.keptMention). A comment refuses one,
// as its body does.

// mcpInlineMarkdownSpans reads an MCP write's inline Markdown — a title's,
// a value's or a suggestion's words — into its words and their spans, none
// for plain words, and what reading its tags said.
func mcpInlineMarkdownSpans(value string, site *notionMarkdownSitePages) (string, []graphTextSpan, []notionMarkdownWarning) {
	read, said := mcpInlineMarkdownTagsRead(value, &mcpInlineValueTags{site: site})
	words, spans := mcpPropertyMarkdownSpans(read, site)
	return words, spans, said
}

// mcpInlineMarkdownTags is value with its tags outside code read as a
// page's body reads those standing in its text, and what that said, in the
// body's order (notionMarkdownRepair.ordered): a comment's.
func mcpInlineMarkdownTags(value string) (string, []notionMarkdownWarning) {
	return mcpInlineMarkdownTagsRead(value, nil)
}

// mcpInlineMarkdownTagsRead reads value's tags outside code, a title's or a
// value's as values keeps them (nil for a comment's).
func mcpInlineMarkdownTagsRead(value string, values *mcpInlineValueTags) (string, []notionMarkdownWarning) {
	value = strings.ReplaceAll(strings.ReplaceAll(value, "\r\n", "\n"), "\r", "\n")
	repair := &notionMarkdownRepair{}
	lines := strings.Split(value, "\n")
	for index, line := range lines {
		var out strings.Builder
		at := 0
		for _, code := range notionMarkdownCodeSpan.FindAllStringIndex(line, -1) {
			out.WriteString(mcpInlineTextTags(repair, line[at:code[0]], values))
			out.WriteString(line[code[0]:code[1]])
			at = code[1]
		}
		out.WriteString(mcpInlineTextTags(repair, line[at:], values))
		lines[index] = notionMarkdownRemovedSpaces(out.String())
	}
	return strings.Join(lines, "\n"), repair.ordered()
}

// mcpInlineTextTags reads the tags of a stretch of text outside code: v1's
// mentions and date renamed and HTML put right as the body puts them, each
// said; a title's or a value's older mention that mentions nothing kept as
// its words (values.keptMention); a tag the body keeps as its words said
// and left for the value's reading to keep so (mcpPropertyTagsAsText);
// "v2"'s own tags, escaped ones and those whose attributes no reading takes
// as written.
func mcpInlineTextTags(repair *notionMarkdownRepair, text string, values *mcpInlineValueTags) string {
	text = repair.dropped(text)
	var out strings.Builder
	at := 0
	// Whether an older mention that mentions nothing is open in a pair.
	kept := false
	for _, found := range notionMarkdownRepairTag.FindAllStringSubmatchIndex(text, -1) {
		out.WriteString(text[at:found[0]])
		tag := text[found[0]:found[1]]
		at = found[1]
		written, attributes := text[found[4]:found[5]], text[found[6]:found[7]]
		name, closing := strings.ToLower(written), found[3] > found[2]
		known := notionMarkdownVersion2Tags[name] || notionMarkdownVersion1Tags[name] != "" || name == "summary"
		if written == name && !closing && !notionMarkdownEscapedAt(text, found[0]) && notionMarkdownRepairAttributes.MatchString(attributes) {
			repair.dateWords(name, attributes)
		}
		switch {
		case notionMarkdownEscapedAt(text, found[0]), written == name && notionMarkdownVersion2Tags[name]:
		case known && !notionMarkdownHTMLTag(name) && !notionMarkdownRepairAttributes.MatchString(attributes):
		case written != name:
			repair.unsupported(written, attributes)
		case strings.HasPrefix(name, "mention-") && notionMarkdownVersion1Renamed[name] != "", notionMarkdownHTMLTag(name):
			if words, nothing := values.keptMention(repair, tag, name, closing, text[found[1]:], &kept); nothing {
				tag = words
			} else {
				tag = repair.tag(tag, name, closing, notionMarkdownAttributes(attributes), false, false)
			}
		case name == "summary":
			repair.tag(tag, name, closing, nil, false, false)
		case !known:
			repair.unsupported(written, attributes)
		}
		out.WriteString(tag)
	}
	out.WriteString(text[at:])
	return out.String()
}

// mcpInlineValueTags reads a title's or a value's tags: site names what its
// mentions may name.
type mcpInlineValueTags struct {
	site *notionMarkdownSitePages
}

// mcpInlineMentionClosing is a closing tag a value's reading reads as a
// <mention>'s (notionMarkdownVersion1Renamed).
var mcpInlineMentionClosing = regexp.MustCompile(`</mention(?:-page|-user|-database|-data-source)?>`)

// keptMention reads an older mention's tag of a title or a value whose
// <mention> mentions nothing (notionMarkdownValueMentionNothingSaid) as its
// words: closed in itself or with no closing tag after it as written, a pair
// as the <mention> it becomes, whose words the value's reading keeps
// (mcpPropertyTagsAsText), its closing tag with it, unsaid; why is said once
// for its name as a tag kept as text (unsupported_tag), in the words the
// body refuses it with. False for any other tag, and for no title's or
// value's, read as the body reads it.
func (values *mcpInlineValueTags) keptMention(
	repair *notionMarkdownRepair, tag, name string, closing bool, after string, open *bool,
) (string, bool) {
	if values == nil || notionMarkdownVersion1Renamed[name] != "mention" {
		return "", false
	}
	if closing {
		if !*open {
			return "", false
		}
		*open = false
		return notionMarkdownVersion1RenamedTag(tag), true
	}
	*open = false
	renamed := notionMarkdownVersion1RenamedTag(tag)
	found := notionMarkdownRepairTag.FindStringSubmatch(renamed)
	said := notionMarkdownValueMentionNothingSaid(notionMarkdownAttributes(found[3]), values.site)
	if said == "" {
		return "", false
	}
	if rest, mention := strings.CutPrefix(said, "<mention>"); mention {
		said = "<" + name + ">" + rest
	}
	repair.say("unsupported_tag", name, said+" It stays as text.")
	if found[4] == "" && mcpInlineMentionClosing.MatchString(after) {
		*open = true
		return renamed, true
	}
	return `\` + tag, true
}

// mcpMarkdownSaid gathers what reading a write's inline Markdown said, each
// once, in the order said, and what the write kept otherwise than it was
// given (kept, mcp_date_minutes.go); nil gathers nothing.
type mcpMarkdownSaid struct {
	warnings []notionMarkdownWarning
	kept     []notionMarkdownWarning
}

func (said *mcpMarkdownSaid) add(warnings []notionMarkdownWarning) {
	if said == nil {
		return
	}
	for _, warning := range warnings {
		if !slices.Contains(said.warnings, warning) {
			said.warnings = append(said.warnings, warning)
		}
	}
}

// answer is what was said as an MCP answer's warnings, nil for nothing.
func (said *mcpMarkdownSaid) answer() []mcpMarkdownWarning {
	if said == nil {
		return nil
	}
	return mcpMarkdownWarnings(said.kept, said.warnings)
}
