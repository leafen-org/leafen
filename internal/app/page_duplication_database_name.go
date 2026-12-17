package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A full-page database copied as a page is named as its page's copy is, its
// name's formatting kept on the words the copy keeps ("Name (1)", " (1)"
// plain, the database's and its source's name alike): the one source its
// page names takes the copy's name
// (full_page_database_name.go), and a database its page names keeps its
// formatting on its block (database_page_name_spans.go). One of two or more
// sources of its own, which its page names apart from them, keeps its own
// name, or none, and numbers each source instead ("D" of "A" and "B" copied
// as "D" of "A (1)" and "B (1)"; one without a name of its own copied
// without one, read "A (1) and B (1)"), however it is copied.

// pageDuplicationCopyTitle is a page's copy's name: its own, numbered as a
// copy (duplicateCopyTitle) when numbered asks. A full-page database whose own
// sources are all in the trash keeps its name: the copy takes none of them
// (database_copy_trash.go), so its copy is unnumbered too, from its parent
// page's block menu and from its own top bar alike.
// One its page names apart from its several sources keeps its name too, its
// sources taking the numbers (pageDuplicationSourceName). A linked database
// page is numbered as any page.
func pageDuplicationCopyTitle(app core.App, page *core.Record, numbered bool) (string, error) {
	title := page.GetString("title")
	if !numbered {
		return title, nil
	}
	if isFullPageDatabase(page) {
		top, found, err := loadDatabasePageBlock(app, page.GetString("owner"), page.Id)
		if err != nil {
			return "", err
		}
		if found && databaseCopyNaming([]byte(top.Content)) != "" {
			return title, nil
		}
	}
	named, _ := duplicateCopyTitle(title)
	return named, nil
}

// pageDuplicationRoot is a full-page database page being copied: its name,
// the source its top database names (none for one its page names), and the
// sources of its own a copy in its workspace numbers.
type pageDuplicationRoot struct {
	title, namingSource string
	numbered            map[string]bool
	ok                  bool
}

// pageDuplicationNumbered reports whether a copy is numbered as one made in
// its workspace is (pageDuplicationCopyTitle): not sent to another workspace,
// and one a copy of blocks carries only when that copy said so as it
// started it (copyBlockCopySubPages).
func pageDuplicationNumbered(app core.App, job storedPageDuplicationJob) (bool, error) {
	if job.SourceWorkspaceID != "" {
		return false, nil
	}
	placeholder, numbered, err := pageDuplicationPlaceholderNumbered(app, job.ID)
	if err != nil || placeholder == "" || numbered != nil {
		return placeholder == "" || numbered != nil && *numbered, err
	}
	// One started before its copy said so asks the copy that left its placeholder.
	return pageCopyNumbered(app, placeholder)
}

// loadPageDuplicationRoot is the copied root's naming; err is it not read,
// which copies nothing rather than name the copy otherwise.
func loadPageDuplicationRoot(app core.App, job storedPageDuplicationJob, sourcePageID string) (pageDuplicationRoot, error) {
	if sourcePageID != job.SourceRootPageID {
		return pageDuplicationRoot{}, nil
	}
	page, err := app.FindRecordById(pagesCollection, sourcePageID)
	if storageFailure(err) {
		return pageDuplicationRoot{}, err
	}
	if err != nil || !isFullPageDatabase(page) {
		return pageDuplicationRoot{}, nil
	}
	top, found, err := loadDatabasePageBlock(app, job.sourceOwner(), sourcePageID)
	if err != nil || !found {
		return pageDuplicationRoot{}, err
	}
	root := pageDuplicationRoot{title: page.GetString("title"), namingSource: databaseNamingSource([]byte(top.Content)), ok: true}
	if several := databaseSeveralOwnSources([]byte(top.Content)); len(several) > 0 {
		numbered, err := pageDuplicationNumbered(app, job)
		if err != nil || !numbered {
			return root, err
		}
		root.numbered = map[string]bool{}
		for _, id := range several {
			root.numbered[id] = true
		}
	}
	return root, nil
}

// pageDuplicationSourceName is the name and formatting a copied source
// takes: the page copy's name for the one source a full-page database's page
// names, its own numbered as a copy for each of several its page names apart
// from them, its own otherwise.
func pageDuplicationSourceName(
	job storedPageDuplicationJob, root pageDuplicationRoot, sourceID, title string, spans []graphTextSpan,
) (string, []graphTextSpan) {
	if root.numbered[sourceID] {
		return duplicateCopyName(title, spans)
	}
	if !root.ok || sourceID != root.namingSource || title != root.title || job.Title == title {
		return title, spans
	}
	return job.Title, copiedNameSpans(spans, title, job.Title)
}

// nameDuplicatedDatabaseBlock gives the copy of the top database of a page
// being copied, when its page names it, its copy's name's formatting.
func nameDuplicatedDatabaseBlock(app core.App, job storedPageDuplicationJob, sourcePageID string, blocks []pageDuplicationSourceBlock) error {
	root, err := loadPageDuplicationRoot(app, job, sourcePageID)
	if err != nil || !root.ok || root.namingSource != "" || job.Title == root.title {
		return err
	}
	top, found, err := loadDatabasePageBlock(app, job.sourceOwner(), sourcePageID)
	if err != nil || !found {
		return err
	}
	for index := range blocks {
		if blocks[index].ID != top.ID {
			continue
		}
		content := map[string]any{}
		if json.Unmarshal([]byte(blocks[index].Content), &content) != nil || content["pageTitleSpans"] == nil {
			return nil
		}
		spans := databasePageNameSpans([]byte(blocks[index].Content), root.title)
		delete(content, "pageTitleSpans")
		if kept := copiedNameSpans(spans, root.title, job.Title); len(kept) > 0 {
			content["pageTitleSpans"] = kept
		}
		if encoded, err := json.Marshal(content); err == nil {
			blocks[index].Content = string(encoded)
		}
		return nil
	}
	return nil
}
