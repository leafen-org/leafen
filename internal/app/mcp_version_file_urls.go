package app

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A version names a stored file by its stable address, as fetch names a
// page's (notion_page_markdown_file_blocks.go), so the same version reads the
// same text every time (2026-12-02: an agent keeping a page's version as
// evidence got another hash at each read, each read sealing new download
// addresses into the text). The download addresses come beside the text, in
// file_urls, one for each address it names, sealed for the reader as the text's
// were and opened only by someone who may read the file still: a version's
// file may be on a block gone or changed since, which
// notion-get-file-download-urls, reading the block as it is now, wouldn't
// find.

// mcpVersionFileURLs maps each stable address the texts name to a fresh
// download address for the reader.
func mcpVersionFileURLs(app core.App, authority mcpAuthority, texts ...string) (map[string]string, error) {
	found := []string{}
	for _, text := range texts {
		found = append(found, mcpFetchFileBlockPattern.FindAllString(text, -1)...)
	}
	if len(found) == 0 {
		return nil, nil
	}
	secret, err := fileDownloadCapabilitySecret(app)
	if err != nil {
		return nil, failedBecause(errMCPToolFailed, err)
	}
	urls, names := map[string]string{}, map[string]string{}
	for _, address := range found {
		if _, done := urls[address]; done {
			continue
		}
		_, fileID, _, ok := notionMarkdownFileBlockReference(address)
		if !ok {
			continue
		}
		name, read := names[fileID]
		if !read {
			// dropped read: a link's last path segment only; unread, it names no file name and still opens
			if record, err := app.FindRecordById(filesCollection, fileID); err == nil {
				name = record.GetString("original_name")
			}
			names[fileID] = name
		}
		token, _, err := sealToolFileToken(app, secret, authority, fileID)
		if err != nil {
			return nil, failedBecause(errMCPToolFailed, err)
		}
		link, err := mcpServerURL(authority.Resource, fileCapabilityNamedPath(token, name))
		if err != nil {
			return nil, err
		}
		urls[address] = link
	}
	return urls, nil
}
