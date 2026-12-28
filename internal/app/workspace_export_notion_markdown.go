package app

import (
	"io"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// writeWorkspaceExportNotionMarkdown writes the page — or the block and what
// is under it — as the Notion-compatible page Markdown, the same Markdown the page's API
// read answers (notion_page_markdown.go), as the person exporting reads it.
// Past the record limit it says some blocks were left out.
//
// A file kept, one file of Markdown, names each stored file by its stable
// address, notion-file-block://<block>/<file>?space_id=…&name=… — the one
// Notion's MCP has agents keep when they copy a page's Markdown, rather than
// its signed URLs, and Leafen's MCP fetch writes
// (notion_page_markdown_file_blocks.go) — which never runs out:
// an agent gets a download URL for it with notion-get-file-download-urls, and
// written back to the page the line keeps its block and file. A download
// address, as an API read gives, lasted minutes, and the file kept a link
// that soon opened nothing. The other exports hold no hosted address
// either: Markdown & CSV links a file by its path in the bundle
// ("[name](<page title>/name)", the file beside it, or with files left out
// the link alone), as HTML does the files it holds.
func writeWorkspaceExportNotionMarkdown(app core.App, output io.Writer, job storedJob, payload workspaceExportJobPayload,
	pageID string, blocks []workspaceExportMarkdownBlock) error {
	publicPageID, err := notionPagePublicID(app, pageID)
	if err != nil {
		return err
	}
	reader := notionMarkdownReader{Origin: configuredPublicOrigin(), PrincipalID: job.Owner, StableFiles: true,
		Readable: func(app core.App, target string) (bool, error) {
			// A page an operation holds a while is still theirs, and named so (page_access_hold.go).
			_, err := pageAccessDespiteHold(authorizePage(app, job.Owner, target, permissionWorkspaceRead))
			if isPermissionDenied(err) {
				return false, nil
			}
			return err == nil, err
		}}
	subPages := map[string]bool{}
	for _, block := range blocks {
		if block.Type == graphBlockTypeChildPage {
			subPages[block.ID] = true
		}
	}
	publicBlockID := askedOnce(func(blockID string) string {
		if subPages[blockID] {
			publicID, _ := notionPagePublicID(app, blockID)
			return publicID
		}
		if validNotionBlockID(blockID) {
			return blockID
		}
		publicID, _ := notionBlockPublicID(app, job.WorkspaceID, blockID)
		return publicID
	})
	references, err := loadNotionMarkdownReferences(app, payload.AuthorityOwnerID, job.WorkspaceID, pageID, blocks, reader)
	if err != nil {
		return err
	}
	var mentionErr error
	mentions := reader.mentions(app, job.WorkspaceID, &mentionErr)
	mentions.PageID = pageID
	projection := renderNotionPageMarkdown(blocks, publicPageID, false, publicBlockID, references, mentions, false)
	if mentionErr != nil {
		return mentionErr
	}
	markdown := projection.Markdown
	if projection.Truncated {
		markdown += "\n" + workspaceExportNotionMarkdownOmittedOverflowMarker
	}
	_, err = io.WriteString(output, markdown+"\n")
	return err
}
