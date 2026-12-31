package app

import (
	"strings"
	"unicode"

	"github.com/yuin/goldmark/ast"
	extensionast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/util"
)

// The words in a block of imported Markdown (workspace_import_markdown.go
// reads its blocks): goldmark's inline nodes become the block's plain text and
// its spans — bold, italic, strikethrough and code, links and page, data
// source and date mentions, inline equations — with character references
// and backslash escapes resolved as CommonMark reads them.

// inline reads a block's inline nodes into its plain text and spans; spans
// are nil when the text carries no formatting. The spaces and line breaks
// at the ends of a block's words are not its words, as Notion's Markdown
// import reads a block (seen 2026-11-13: "[](address) words", "&#32;words",
// a line under an empty link and "words&#32;" all lose them, a line's own
// spaces inside the words stay), unless its words open with the spaces mark
// of a converted document (takeSpacesMark).
func (reader *workspaceImportMarkdownReader) inline(parent ast.Node) (string, []graphTextSpan) {
	kept := reader.takeSpacesMark(parent)
	spans := workspaceImportInlineParser{}
	reader.inlineChildren(&spans, parent, workspaceImportInlineStyle{})
	spans.flush()
	if !kept {
		spans.spans = workspaceImportTrimSpans(spans.spans)
	}
	return workspaceImportSpansText(spans.spans)
}

func (reader *workspaceImportMarkdownReader) inlineChildren(spans *workspaceImportInlineParser, parent ast.Node, style workspaceImportInlineStyle) {
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		switch node := child.(type) {
		case *ast.Text:
			spans.emit(reader.text(node.Segment.Value(reader.source), node.IsRaw()), style)
			if node.SoftLineBreak() || node.HardLineBreak() {
				spans.emit("\n", style)
			}
		case *ast.String:
			spans.emit(reader.text(node.Value, node.IsRaw() || node.IsCode()), style)
		case *ast.CodeSpan:
			code := style
			code.code = true
			spans.emit(reader.plain(node), code)
		case *ast.Emphasis:
			inner := style
			if node.Level >= 2 {
				inner.bold = true
			} else {
				inner.italic = true
			}
			reader.inlineChildren(spans, node, inner)
		case *extensionast.Strikethrough:
			inner := style
			inner.strikethrough = true
			reader.inlineChildren(spans, node, inner)
		case *ast.Link:
			reader.link(spans, node, style)
		case *ast.AutoLink:
			// A mail address mails; a web address links as Notion's does.
			label := string(node.Label(reader.source))
			address := workspaceImportAutoLinkAddress(string(node.URL(reader.source)))
			if node.AutoLinkType == ast.AutoLinkEmail {
				address = "mailto:" + label
			}
			if target := workspaceImportLinkTarget(address); target != "" {
				linked := style
				linked.link = target
				spans.emit(label, linked)
			} else {
				spans.emit(label, style)
			}
		case *ast.Image:
			// An image inside text is kept as the text it was written as,
			// but in a list item's words (takePicture); a text color mark
			// styles the words after it.
			if marked, ok := workspaceImportTextStyle(node, style); ok {
				style = marked
				continue
			}
			if reader.takePicture(parent, node) {
				continue
			}
			spans.emit("!["+reader.plain(node)+"]("+string(node.Destination)+")", style)
		case *ast.RawHTML:
			// A <br> is a line break (workspace_import_markdown_breaks.go).
			if reader.lineBreak(node) {
				spans.emit("\n", style)
				child = lineBreakEnd(node)
				continue
			}
			for index := range node.Segments.Len() {
				segment := node.Segments.At(index)
				spans.emit(string(segment.Value(reader.source)), style)
			}
		case *extensionast.TaskCheckBox:
		case *workspaceImportMath:
			reader.inlineMath(spans, parent, node, style)
		default:
			reader.inlineChildren(spans, node, style)
		}
	}
}

// workspaceImportAutoLinkAddress is a bare web or mail address as Notion's
// Markdown import links it: its scheme and host in lower case.
func workspaceImportAutoLinkAddress(address string) string {
	scheme, rest, found := strings.Cut(address, ":")
	if !found {
		return address
	}
	scheme = strings.ToLower(scheme)
	host, hasHost := strings.CutPrefix(rest, "//")
	if !hasHost {
		return scheme + ":" + rest
	}
	end := strings.IndexAny(host, "/?#")
	if end < 0 {
		end = len(host)
	}
	return scheme + "://" + strings.ToLower(host[:end]) + host[end:]
}

// link is a page or data source mention for a reference, a link for a web, mail or
// phone address or one of the app's own (workspaceImportMarkdownLinkTarget),
// and otherwise the text it was written as.
func (reader *workspaceImportMarkdownReader) link(spans *workspaceImportInlineParser, link *ast.Link, style workspaceImportInlineStyle) {
	destination := string(link.Destination)
	if pageID := reader.batchPage(link); pageID != "" {
		destination = workspaceImportPageReference + pageID
	}
	pageID, page := strings.CutPrefix(strings.TrimSpace(destination), workspaceImportPageReference)
	if !page {
		pageID, page = strings.CutPrefix(strings.TrimSpace(destination), workspaceImportSubPageReference)
		if page && reader.named != nil && workspaceImportReferenceIDPattern.MatchString(pageID) {
			reader.named[pageID] = true
		}
	}
	if page && workspaceImportReferenceIDPattern.MatchString(pageID) {
		label := reader.plain(link)
		if label == "" {
			label = pageID
		}
		spans.flush()
		spans.spans = append(spans.spans, graphTextSpan{Text: label, Mention: "page", PageID: pageID})
		return
	}
	// A data source's or a date's (workspace_import_data_source_references.go).
	if mention, referenced := workspaceImportReference(destination); referenced {
		spans.flush()
		spans.spans = append(spans.spans, workspaceImportReferenceSpan(mention, reader.plain(link), style))
		return
	}
	if target := workspaceImportMarkdownLinkTarget(destination); target != "" {
		linked := style
		linked.link = target
		reader.inlineChildren(spans, link, linked)
		return
	}
	spans.emit("[", style)
	reader.inlineChildren(spans, link, style)
	written := "](" + destination
	if len(link.Title) > 0 {
		written += ` "` + string(link.Title) + `"`
	}
	spans.emit(written+")", style)
}

// batchPage is the page of the document's batch a link names by its file's
// place, or "" (workspace_import_batch_links.go). A link on a picture is the
// picture's, as the screen reads one (web lib/importReferences.ts LINK).
func (reader *workspaceImportMarkdownReader) batchPage(link *ast.Link) string {
	if reader.reading == nil || reader.reading.pageAt == nil {
		return ""
	}
	for child := link.FirstChild(); child != nil; child = child.NextSibling() {
		if _, picture := child.(*ast.Image); picture {
			return ""
		}
	}
	return reader.reading.pageAt(string(link.Destination))
}

// workspaceImportMarkdownLinkTarget is a [text](address) link's address: a
// web, mail or phone address, or one of the app's own as the editor writes
// it and opens it — a page (/p/ID), a block on one (/p/ID#block-ID) or a
// block on the page it stands on (#block-ID) — kept as written, as Notion's
// Markdown keeps a path in the app and an anchor
// (notionMarkdownSchemelessLinkTarget), and a web address without its
// scheme (//host/path) as written, as Notion's Markdown and HTML import
// link one (seen 2026-11-13).
func workspaceImportMarkdownLinkTarget(raw string) string {
	if target := workspaceImportLinkTarget(raw); target != "" {
		return target
	}
	target := strings.TrimSpace(raw)
	if (strings.HasPrefix(target, "#") || strings.HasPrefix(target, "/")) && validGraphTextLink(target) {
		return target
	}
	return ""
}

// plain is the text of an inline node's children, without formatting.
func (reader *workspaceImportMarkdownReader) plain(node ast.Node) string {
	collected := workspaceImportInlineParser{}
	reader.inlineChildren(&collected, node, workspaceImportInlineStyle{})
	collected.flush()
	plain := strings.Builder{}
	for _, span := range collected.spans {
		plain.WriteString(span.Text)
	}
	return plain.String()
}

// text resolves backslash escapes and character references in one pass, as
// CommonMark reads them, except in code: an escaped character is itself and
// starts nothing, so "\&amp;" is the text "&amp;" (2026-11-13: resolving the
// escapes first made it "&", where the converters escape the "&" of text
// that reads "&amp;").
func (reader *workspaceImportMarkdownReader) text(value []byte, raw bool) string {
	if raw {
		return string(value)
	}
	references := func(part []byte) []byte { return util.ResolveEntityNames(util.ResolveNumericReferences(part)) }
	resolved := make([]byte, 0, len(value))
	start := 0
	for index := 0; index+1 < len(value); index++ {
		if value[index] == '\\' && util.IsPunct(value[index+1]) {
			resolved = append(append(resolved, references(value[start:index])...), value[index+1])
			index++
			start = index + 1
		}
	}
	return string(append(resolved, references(value[start:])...))
}

// workspaceImportTrimSpans drops the spaces and line breaks at the ends of a
// block's words — a no-break and an ideographic space too, as Notion's
// Markdown import drops them; a page mention or an equation ends the dropping.
func workspaceImportTrimSpans(spans []graphTextSpan) []graphTextSpan {
	for len(spans) > 0 && spans[0].Mention == "" && spans[0].Equation == "" {
		if spans[0].Text = strings.TrimLeftFunc(spans[0].Text, unicode.IsSpace); spans[0].Text != "" {
			break
		}
		spans = spans[1:]
	}
	for len(spans) > 0 && spans[len(spans)-1].Mention == "" && spans[len(spans)-1].Equation == "" {
		last := &spans[len(spans)-1]
		if last.Text = strings.TrimRightFunc(last.Text, unicode.IsSpace); last.Text != "" {
			break
		}
		spans = spans[:len(spans)-1]
	}
	return spans
}

// workspaceImportTrimMarkSpace drops the one space a mark leaves before the
// words it marks; the words' own leading spaces stay where the spaces mark
// keeps them, as Notion's API import keeps them (a task box's space goldmark
// takes with the box).
func workspaceImportTrimMarkSpace(plain string, spans []graphTextSpan) (string, []graphTextSpan) {
	plain = strings.TrimPrefix(plain, " ")
	if len(spans) > 0 {
		spans[0].Text = strings.TrimPrefix(spans[0].Text, " ")
		if spans[0].Text == "" {
			spans = spans[1:]
		}
	}
	if len(spans) == 0 {
		return plain, nil
	}
	return plain, spans
}
