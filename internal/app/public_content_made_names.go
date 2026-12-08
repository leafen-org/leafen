package app

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A linked database's own page with no name of its own goes by its source's
// name now, "〈원본〉 보기" (linked_page_made_names.go), which names the
// database it shows.
// To a reader that database is closed to — a public page's visitor, or a
// member or guest the page is shared with alone — the page has no name: its
// bar and window say "제목 없음" (it is a view block,
// database_view_block.go), its link preview the untitled page's line, the
// lists naming it in a workspace — the sidebar, its path, links, search — or
// on a site, the site's tree and search, nothing of that name, and its graph
// keeps no copy of it — as Notion's published page shows such a page
// "Untitled" in its bar, its tab's title and its link preview (seen
// 2026-12-07, its source left unpublished), and Notion's sidebar, path and
// window name it "제목 없음" to a guest the page is shared with alone (seen
// 2026-12-07 in Chrome, two tabs at two times). A reader the database opens
// to reads the made name, as its owner does, as a page or database mention
// in a title is named to whoever may open it (public_content_names.go,
// page_name_mentions.go). Sent back as they read it, with the page's other
// details, it stays the made name (pageTitleWrittenAsStored).

// inviteeTitle is a page's title as one invited to it with no account yet
// reads it — on the sign-up screen, in the invitation email — every
// database closed to them: none for a page named only by the name its
// linked database was made with (madeNameUnreadPages), which the screen
// and the email then call as an untitled page.
func inviteeTitle(app core.App, pageID, title string) string {
	if title == "" || !pageMadeNameUnread(app, func() searchMentionCloser { return everyMentionClosed() }, pageID) {
		return title
	}
	return ""
}

// madeNameUnreadPages is, of the pages, those a reader's closer reads
// without a name: named only by the name their linked database was made
// with, or by none (its source's name now), the database it shows closed to
// them (linked_page_made_names.go) — which search finds by no word of it.
func madeNameUnreadPages(app core.App, closer func() searchMentionCloser, pageIDs []string) map[string]bool {
	unnamed := map[string]bool{}
	for id, name := range linkedPageNames(app, pageIDs) {
		// One whose database is gone shows nothing the name says either.
		if name.goesByMadeName() && !name.opensTo(closer) {
			unnamed[id] = true
		}
	}
	return unnamed
}

// pageMadeNameUnread says whether a reader's closer reads a page without a
// name (madeNameUnreadPages).
func pageMadeNameUnread(app core.App, closer func() searchMentionCloser, pageID string) bool {
	return madeNameUnreadPages(app, closer, []string{pageID})[pageID]
}

// publicSummariesUnnamed takes the name from the pages a public read lists
// that their visitor reads without one.
func publicSummariesUnnamed(app core.App, closer func() searchMentionCloser, summaries []publicContentPageSummary) {
	ids := make([]string, 0, len(summaries))
	for _, summary := range summaries {
		ids = append(ids, summary.ID)
	}
	unnamed := madeNameUnreadPages(app, closer, ids)
	for index := range summaries {
		if unnamed[summaries[index].ID] {
			summaries[index].Title, summaries[index].TitleSpans, summaries[index].SourceTitles = "", nil, nil
		}
	}
}

// publicSearchNamed is, of the pages a site's search found, those it finds
// by their names as the visitor reads them: one read without a name isn't
// found by the words of the name it was made with.
func publicSearchNamed(app core.App, closer func() searchMentionCloser, summaries []publicContentPageSummary) []publicContentPageSummary {
	ids := make([]string, 0, len(summaries))
	for _, summary := range summaries {
		ids = append(ids, summary.ID)
	}
	unnamed := madeNameUnreadPages(app, closer, ids)
	if len(unnamed) == 0 {
		return summaries
	}
	found := make([]publicContentPageSummary, 0, len(summaries))
	for _, summary := range summaries {
		if !unnamed[summary.ID] {
			found = append(found, summary)
		}
	}
	return found
}

// graphMadeNameAsRead puts the name a page goes by without one of its own
// on its graph's database blocks as its reader — a public page's visitor, a
// member — reads it: its source's name now, as its title reads
// (madeNamesAsRead), the web leaving the page's large title empty while its
// title is that name (linkedDatabasePageHead.ts); none where they read the
// page without a name, which leaves no title to leave.
func graphMadeNameAsRead(app core.App, closer func() searchMentionCloser, pageID string, items []graphReadItem) {
	name, found := linkedPageNames(app, []string{pageID})[pageID]
	if !found || !name.goesByMadeName() {
		return
	}
	read := ""
	if name.opensTo(closer) {
		read = name.madeNameNow(madeNameLanguages(app))
	}
	for _, item := range items {
		content, ok := item.Value["content"].(map[string]any)
		if item.Kind != graphReadKindBlock || !ok || item.Value["id"] != name.BlockID {
			continue
		}
		if read == "" {
			delete(content, "generatedPageTitle")
		} else {
			content["generatedPageTitle"] = read
		}
	}
}
