package app

// Words a page holds as text, with no link, are read in every form of its
// Markdown — the MCP's, the API's "v1" and "v2", a property's value — with
// each address they hold ("1.md", "example.com", "a@b.co") escaped, so that
// what is read writes back as the same words and not as a link: Markdown
// written to a page links the addresses it holds bare
// (notion_markdown_bare_links.go). A file's name in a table's cell, read and
// written back as an agent copies a page, stays its name. A comment's text
// is written as it is (BareWords): its reading keeps an address standing
// bare as words (notionCommentMarkdownSite).

// notionMarkdownSpanWords writes a span's words with a form's escapes, and
// where unlinked an address in words no link or mention holds escaped too.
func notionMarkdownSpanWords(span graphTextSpan, escape func(string) string, unlinked bool) string {
	if unlinked && notionMarkdownLinkTarget(span.Link) == "" && span.Mention == "" {
		return notionMarkdownUnlinkedText(span.Text, escape)
	}
	return escape(span.Text)
}

// notionMarkdownPlainWords writes a block's plain words, which hold no link,
// in the form its reader asks for.
func notionMarkdownPlainWords(plain string, mentions notionMarkdownMentions) string {
	switch {
	case mentions.BareWords && mentions.Version2:
		return notionMarkdownVersion2EscapedText(plain)
	case mentions.BareWords && !mentions.APIForm:
		return notionMarkdownEscapedText(plain)
	case mentions.Version2:
		return notionMarkdownUnlinkedText(plain, notionMarkdownVersion2EscapedText)
	case mentions.APIForm:
		return notionMarkdownVersion1Underscores(notionMarkdownUnlinkedText(plain, notionMarkdownEscapedText),
			notionMarkdownUnlinkedText(plain, func(words string) string { return notionMarkdownEscapedTextWith(words, notionMarkdownEscaped) }))
	}
	return notionMarkdownUnlinkedText(plain, notionMarkdownEscapedText)
}
