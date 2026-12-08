package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Text a "v2" change looks for in a page — update_content's old_str and an
// insert_content anchor, from the MCP or the public API — is found as it is
// written (its literal characters' escapes left out or not,
// notion_page_markdown_loose_finds.go) and, when the page doesn't hold it so,
// as the page's Markdown writes what it says: read as the write reads
// Markdown and written back as the page's reader writes those blocks, as
// Notion's finds it (seen
// 2026-11-29, the public API's "v2" on a page of its own, update_content and
// the after_content and before_content anchors alike: "**v0.3**" found
// "<b>v0.3</b>", "*it*", "_it_", "~~gone~~", "***both***" and "`code`" their
// tags, "* item" the page's "- item", "1) first" "1. first", "a*b" and "x<y"
// their escaped "a\*b" and "x\<y", "&amp;" in a link's address its "&",
// "after\," "after,", text mixing written marks with the page's tags too, and
// the spaces at its edges stayed as written; lines a single line break apart
// where the page holds blocks apart, an unclosed "**v0" and the words
// without their marks found nothing). So an agent that wrote "**v0.3**"
// finds those words again in the words it wrote them in, and a line copied
// from fetch is found as before, first, as written. Text whose reading
// changed or kept anything as text, or whose reading written back reads as
// other blocks — an upload's file-upload://<ID>, which places a file only
// when written, among them, as Notion's MCP finds none (seen 2026-11-22) —
// is looked for only as written. The legacy selections — insert_content's after and
// replace_content_range's content_range — are found as written alone, as
// Notion's are (seen 2026-11-29: "Preview **v0.5**...page." found nothing
// where "Preview <b>v0.5</b>...page." did).

// notionMarkdownRereader is text a change looks for, written back as the
// page's Markdown writes the blocks it says, or as written when it can't be.
type notionMarkdownRereader func(written string) string

// notionMarkdownFound is the text a change finds in a page's Markdown for
// text it looks for: as written, a stored file's address the page's own
// (notion_page_markdown_file_matches.go), with the escape before it of the
// character it starts with; then so with the escapes of literal characters
// left out (notion_page_markdown_loose_finds.go); or, when the page holds
// neither, as reread writes it, then so with those escapes left out — as the
// page writes the stretch found.
func notionMarkdownFound(page, text string, reread notionMarkdownRereader) string {
	written := notionMarkdownFileAddressesRebased(page, text)
	if reread == nil || written == "" {
		return written
	}
	if strings.Contains(page, written) {
		return notionMarkdownEscapeTaken(page, written)
	}
	if found := notionMarkdownLooseFound(page, written); found != "" {
		return found
	}
	again := notionMarkdownFileAddressesRebased(page, reread(text))
	if again != "" && strings.Contains(page, again) {
		return again
	}
	if found := notionMarkdownLooseFound(page, again); found != "" {
		return found
	}
	return written
}

// notionMarkdownRereaderFor rereads text as a page's "v2" reader writes it,
// the page's mentions and addresses named as that reader names them; nil for
// another reader: Notion's "v1" finds text by other rules
// (notion_page_markdown_version1_matches.go).
func notionMarkdownRereaderFor(app core.App, reader notionMarkdownReader, internalPageID, publicPageID string) notionMarkdownRereader {
	if !reader.Version2 {
		return nil
	}
	return func(written string) string {
		core := strings.TrimFunc(written, unicode.IsSpace)
		if core == "" {
			return written
		}
		items, read := notionMarkdownVersion2Items(app, core, reader)
		if !read {
			return written
		}
		blocks := make([]workspaceExportMarkdownBlock, 0, len(items))
		for index, item := range items {
			content := map[string]any{}
			if len(item.Content) > 0 && json.Unmarshal(item.Content, &content) != nil {
				return written
			}
			if _, held := content["text"]; !held && item.Text != "" {
				content["text"] = item.Text
			}
			blocks = append(blocks, workspaceExportMarkdownBlock{
				ID: item.ID, ParentID: item.ParentID, Position: fmt.Sprintf("%08d", index), Type: item.Type, Content: content, Spans: item.Spans,
			})
		}
		workspaceID := ""
		// dropped read: a second way of finding text only; unread, its mentions are named without the workspace and it is at worst found as written
		if page, err := app.FindRecordById(pagesCollection, internalPageID); err == nil {
			workspaceID = page.GetString("workspace")
		}
		var failed error
		mentions := reader.mentions(app, workspaceID, &failed)
		mentions.PageID = internalPageID
		projection := renderNotionPageMarkdown(blocks, publicPageID, false, func(string) string { return "" }, nil, mentions, reader.Sources)
		again := strings.TrimFunc(projection.Markdown, unicode.IsSpace)
		if failed != nil || again == "" || len(projection.UnknownBlockIDs) > 0 {
			return written
		}
		// What it writes must read as the same blocks the text does.
		if reread, read := notionMarkdownVersion2Items(app, again, reader); !read ||
			!slices.Equal(notionMarkdownItemShapes(items), notionMarkdownItemShapes(reread)) {
			return written
		}
		lead := written[:strings.Index(written, core)]
		return lead + again + written[len(lead)+len(core):]
	}
}

// notionMarkdownVersion2Items reads "v2" Markdown as a write to the reader's
// page reads it (pageMarkdownReplacement.readWritten); false for one it
// refuses or whose reading changed or kept anything as text.
func notionMarkdownVersion2Items(app core.App, markdown string, reader notionMarkdownReader) ([]workspaceImportStagedItem, bool) {
	internal, warnings, err := notionMarkdownVersion2Input(markdown)
	if err != nil || len(warnings) > 0 {
		return nil, false
	}
	items, err := parseNotionMarkdown(internal, false, reader.sitePages().knowingHere(app))
	return items, err == nil && len(items) > 0
}

// notionMarkdownItemShapes are the blocks Markdown reads as, whatever their
// IDs: each one's parent among them, type, text, marks and content.
func notionMarkdownItemShapes(items []workspaceImportStagedItem) []string {
	index := make(map[string]int, len(items))
	for position, item := range items {
		index[item.ID] = position
	}
	shapes := make([]string, len(items))
	for position, item := range items {
		parent := -1
		if at, ok := index[item.ParentID]; ok {
			parent = at
		}
		spans, _ := json.Marshal(item.Spans)
		shapes[position] = fmt.Sprintf("%d\x00%s\x00%s\x00%s\x00%s", parent, item.Type, item.Text, spans, item.Content)
	}
	return shapes
}
