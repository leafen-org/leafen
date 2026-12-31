package app

import (
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// notionMarkdownKeptFiles are the download addresses a reader's reads gave
// its files, by the block, file and name each names.
type notionMarkdownKeptFiles struct {
	mu        sync.Mutex
	addresses map[string]string
}

// address is the address kept for a file's block, file and name, made by
// seal the first time it is asked for; a nil set seals one each time.
func (kept *notionMarkdownKeptFiles) address(blockID, fileID, name string, seal func() string) string {
	if kept == nil {
		return seal()
	}
	key := blockID + "\x00" + fileID + "\x00" + name
	kept.mu.Lock()
	defer kept.mu.Unlock()
	if address, found := kept.addresses[key]; found {
		return address
	}
	if kept.addresses == nil {
		kept.addresses = map[string]string{}
	}
	kept.addresses[key] = seal()
	return kept.addresses[key]
}

// notionMarkdownReader is who reads a page's Markdown: where its links point,
// whether it names things by their Leafen IDs, as the MCP tools do, and which
// pages it may open.
type notionMarkdownReader struct {
	// Stored reads the text as it is stored, for a change planned on it; any
	// other read gives what was typed last as well (readPageText).
	Stored      bool
	Origin      string
	InternalIDs bool
	// PrincipalID is the person reading, whose download addresses name the
	// page's files, or with StableFiles their stable addresses, as the MCP
	// tools name them (notion_page_markdown_file_blocks.go).
	PrincipalID string
	StableFiles bool
	// FileLifetime is how long those download addresses last: a public API
	// connection's an hour, as its JSON answers' hosted files
	// (notionHostedFileLifetime); 0, the download capability's own.
	FileLifetime time.Duration
	// KeptFiles, when set, names each file in every read through this
	// reader, and its copies, by the download address its first read gave
	// it, as one request's reads of a page must be the same text where the
	// page didn't change (notion_page_markdown_api_anchor.go); nil seals a
	// new address at every read.
	KeptFiles *notionMarkdownKeptFiles
	// Readable is whether the reader may open a page; nil opens every page.
	Readable func(app core.App, pageID string) (bool, error)
	// Sources gives a block written as unknown its address when it has one
	// (a web bookmark's, an embed's), for the server administrator's reading
	// of a page, who decides on content Notion's Markdown doesn't write.
	Sources bool
	// APIForm reads the page as the public API's Markdown does at its
	// default version, "v1" (notion_page_markdown_api_form.go), and Version2
	// as its "v2" and Notion's MCP write it (notion_page_markdown_version2.go);
	// without either, as Leafen's page Markdown — an export's, an
	// administrator's and an import's reading of a page.
	APIForm  bool
	Version2 bool
	// PeopleEmails writes a mentioned person's email in their mention's
	// address, and NoPeople writes no one's name, as the reader may read
	// people (notionIdentityReadsPeople; notion_markdown_person_mentions.go).
	PeopleEmails bool
	NoPeople     bool
	// Discussions names the threads runs of words in a block were left on, for an MCP fetch and write
	// and the API (mcp_write_discussions.go), and Threads reads its names back as those threads; nil, none.
	Discussions func(threads, blockID string) string
	Threads     func(string) string
	// LinksMentioned is a writer that makes the links it writes to the
	// workspace's pages and databases their mentions after reading
	// (notionMarkdownSitePages.LinksMentioned).
	LinksMentioned bool
	// originals, when set, takes down what the read sees of the originals its
	// page's synced references show, for a write planned on it
	// (notion_page_markdown_synced_content.go).
	originals *notionMarkdownOriginalsRead
	// NamesUntitled names a mention of a page without a title as an
	// agent's answers call it (mcp_untitled_names.go), as an MCP tool's
	// reader does; any other leaves its words empty.
	NamesUntitled bool
	// KeepsPages is a writer whose Markdown takes no sub-page or database of
	// the page with it, allow_deleting_content or not: an MCP token held to
	// pages, which the tools that delete and restore pages are closed to
	// (mcpPageScopedTools; 2026-12-30: one put a sub-page in the trash by
	// writing its page over, and no tool of its brought it back).
	KeepsPages bool
}

// pageText is a page's text as the reader reads it, and whether it has any.
func (reader notionMarkdownReader) pageText(app core.App, pageID string) (*crdt.Doc, bool, error) {
	if reader.Stored {
		return loadYgoDoc(app, pageID)
	}
	return readPageText(app, pageID)
}
