package app

import "strings"

// A link among an archive's words to a page the archive holds, written as the
// app writes its own (/p/ID, #block-ID), leads to that page here once it is
// brought in, as a mention of it does. One to a page it doesn't hold stays as
// it was, and so does an address with a server's name before it: whose it is
// isn't said.

// workspaceImportArchivePageLink is a link as it leads here.
func workspaceImportArchivePageLink(db workspaceImportArchiveQueryer, link string) (string, error) {
	named, own := strings.CutPrefix(link, pagePathPrefix)
	if !own {
		return link, nil
	}
	pageID, anchor, _ := strings.Cut(named, "#")
	target := pageID
	for _, attribute := range []string{"pageId", "databaseId"} {
		held, err := workspaceImportArchiveMentionReference(db, attribute, pageID)
		if err != nil {
			return "", err
		}
		if held != pageID {
			target = held
			break
		}
	}
	if target == pageID {
		return link, nil
	}
	address := pagePathPrefix + target
	if blockID, block := strings.CutPrefix(anchor, "block-"); block {
		blockID, err := workspaceImportArchiveMentionReference(db, "blockId", blockID)
		return address + "#block-" + blockID, err
	}
	if anchor != "" {
		address += "#" + anchor
	}
	return address, nil
}
