package app

import "strings"

// An uploaded file is named the same way by every tool that takes one: by
// its ID alone, as create-file-upload's file_upload_id and a files value's
// file_upload object give it, as file-upload://<ID>, its markdown_source,
// or as leafen-file:<ID>, an import's (2026-11-16: a files value refused
// file-upload://, get-file-download-urls a bare ID and file-upload://).

// mcpUploadedFileID is the file a reference names by its ID in any of those
// forms, or "" when it doesn't name one that way.
func mcpUploadedFileID(raw string) string {
	raw = strings.TrimSpace(raw)
	for _, prefix := range []string{notionMarkdownUploadReference, workspaceImportFileReference} {
		if id, found := strings.CutPrefix(raw, prefix); found {
			raw = strings.TrimSpace(id)
			break
		}
	}
	if raw == "" || strings.ContainsAny(raw, "/:#?<>\"' ") {
		return ""
	}
	return raw
}

// A file in a page is named by its notion-file-block:// address (notion-fetch's
// Markdown, notion-get-comments' attachment-urls), not by an upload's ID: a
// tool that takes an upload's ID, given one, or any tool given one where it
// takes none, says where such a file comes from (2026-12-02: an agent gave
// notion-download-attachment a page's file and heard only which arguments
// it takes).

// mcpFileBlockAddressPrefix starts a file block's address.
const mcpFileBlockAddressPrefix = "notion-file-block://"

// mcpFileBlockWay is where a file a page holds comes from.
const mcpFileBlockWay = "A notion-file-block:// address names a file in a page: notion-get-file-content takes it as file and answers " +
	"what it holds; notion-get-file-download-urls takes it in references and answers a link that opens it."

// mcpNamesFileBlock says whether a call's arguments give a file block's
// address anywhere in them.
func mcpNamesFileBlock(value any) bool {
	switch typed := value.(type) {
	case string:
		return strings.HasPrefix(strings.TrimSpace(typed), mcpFileBlockAddressPrefix)
	case []any:
		for _, item := range typed {
			if mcpNamesFileBlock(item) {
				return true
			}
		}
	case map[string]any:
		for _, item := range typed {
			if mcpNamesFileBlock(item) {
				return true
			}
		}
	}
	return false
}
