package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// mentionPageTitle is the title a page's mention reads with: a row page's
// title cell, what it mentions by name now, any other page's title, a
// custom emoji no longer there left out; "" for a page not found. One
// without a title reads empty, but for a reader naming it (NamesUntitled)
// what an agent's answers call it (mcp_untitled_names.go), as "<mention
// url=…></mention>" said nothing of what it was (2026-11-26, an agent's
// real use); the words a mention is written with are not read back, its
// address alone names it (notion_page_markdown_mentions.go).
func (reader notionMarkdownReader) mentionPageTitle(app core.App, workspaceID string, targets notionMarkdownMentionTargets, closer func() searchMentionCloser, pageID string) string {
	stored, found := targets.page(app, pageID)
	if !found {
		return ""
	}
	title := stored.Title
	switch {
	case stored.DataSourceID != "":
		title = databaseRowPageTitleAsMentioned(app, closer, pageID)
	// Only a title with a ":" may hold a custom emoji, which its record's
	// spans say; any other reads no record (2026-11-25).
	case strings.Contains(stored.Title, ":"):
		// dropped read: a read's names only; unread, the mention keeps its stored title
		if record, err := app.FindRecordById(pagesCollection, pageID); err == nil {
			title = notionTitleWithoutMissingCustomEmoji(app, reader.PrincipalID, workspaceID, stored.Title, ordinaryPageTitleSpans(record))
		}
	}
	if stored.Mentions && stored.DataSourceID == "" {
		title = mentionedNameFor(app, closer, "page", pageID, pageID, title)
	}
	if title != "" || !reader.NamesUntitled {
		return title
	}
	record, err := app.FindRecordById(pagesCollection, pageID)
	// dropped read: a read's names only; unread, the mention keeps its stored title
	if err != nil {
		return title
	}
	return mcpUntitledPageName(app, closer, reader.PrincipalID, record)
}

// closer is what the reader's names are read by: the pages it may open
// (Readable), or its person's where it opens every one.
func (reader notionMarkdownReader) closer(app core.App) func() searchMentionCloser {
	if reader.Readable == nil {
		return readerCloser(app, reader.PrincipalID)
	}
	closes := memoMentionCloser(func(pageID string) bool {
		open, err := reader.Readable(app, pageID)
		return err != nil || !open
	}, app)
	return func() searchMentionCloser { return closes }
}
