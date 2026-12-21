package app

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The updates say a page, a database, a view's database as each was named at
// the time, in words alone. A page or database mention in such a name is
// closed to some who read the updates, as it is in the name itself
// (page_name_mentions.go), so a line keeps the mentions its names held then
// beside them, and they are read by those and, for a line written before
// lines kept them, by the ones the name holds now.

// workspaceActivityNameMentions are the page and database mentions in the
// formatting names keep as stored, for a line that says them.
func workspaceActivityNameMentions(stored ...string) []graphTextSpan {
	var spans []graphTextSpan
	for _, encoded := range stored {
		spans = append(spans, decodeStoredTextSpans(encoded)...)
	}
	return workspaceActivityMentionsOf(spans)
}

// workspaceActivityDatabaseNameMentions are those of a full-page database's
// name now, which its block, its source or the one it links spells, not its
// page: none for another page.
func workspaceActivityDatabaseNameMentions(app core.App, page *core.Record) []graphTextSpan {
	if page.GetString("kind") != pageKindDatabase {
		return nil
	}
	spans, _ := pageNameMentionSpans(app, page.Id)
	return workspaceActivityMentionsOf(spans)
}

// workspaceActivityPageNameMentions are those of a page's name now, a
// database's page aside, whose title is a cell.
func workspaceActivityPageNameMentions(app core.App, page *core.Record) []graphTextSpan {
	if mentions := workspaceActivityNameMentions(page.GetString("title_spans")); len(mentions) > 0 {
		return mentions
	}
	return workspaceActivityDatabaseNameMentions(app, page)
}

// workspaceActivityMentionsOf are those mentions among spans, each once.
func workspaceActivityMentionsOf(spans []graphTextSpan) []graphTextSpan {
	var mentions []graphTextSpan
	for _, span := range spans {
		if !searchMentionHasNoWords(span.Mention) || span.Text == "" {
			continue
		}
		mention := graphTextSpan{Text: span.Text, Mention: span.Mention, PageID: span.PageID, DatabaseID: span.DatabaseID}
		if !slices.Contains(mentions, mention) {
			mentions = append(mentions, mention)
		}
	}
	return mentions
}

// workspaceActivityNames reads the names a window of lines says for their
// reader: the mentions its pages' names hold now are read together, and the
// pages they and the lines name worked out together.
type workspaceActivityNames struct {
	closer func() searchMentionCloser
	pages  map[string][]graphTextSpan
}

func newWorkspaceActivityNames(
	app core.App, readerID string, rows []storedWorkspaceActivity, targets workspaceActivityTargets, notices []storedWorkspacePermissionNotice,
) *workspaceActivityNames {
	ids, asked := map[string]bool{}, []mentionTarget{}
	for _, row := range rows {
		var metadata workspaceActivityMetadata
		if json.Unmarshal([]byte(row.Metadata), &metadata) != nil {
			continue
		}
		asked = spansMentionTargets(asked, metadata.Mentions)
		for _, id := range []string{metadata.PageID, metadata.SubjectPageID} {
			if id != "" {
				ids[id] = true
			}
		}
	}
	for _, notice := range notices {
		ids[strings.TrimPrefix(notice.PageID, pagePermissionNoticePrefix)] = true
	}
	for _, spans := range targets.sourceSpans {
		asked = spansMentionTargets(asked, spans)
	}
	// dropped read: names only; unread, the lines are read by the mentions they keep
	named, _ := pagesNamedWithMentions(app, slices.Collect(maps.Keys(ids)))
	// dropped read: names only; unread, as above
	pages, _ := pageNamesSpans(app, named)
	if pages == nil {
		pages = map[string][]graphTextSpan{}
	}
	for id, spans := range linkedPagesSourceSpans(app, slices.Collect(maps.Keys(ids))) {
		pages[id] = spans
	}
	for _, spans := range pages {
		asked = spansMentionTargets(asked, spans)
	}
	return &workspaceActivityNames{closer: personCloserKnowing(app, readerID)(asked), pages: pages}
}

// ofPage reads names that were a page's once, by the mentions its name holds now.
func (read *workspaceActivityNames) ofPage(pageID string, names ...*string) {
	if spans := read.pages[pageID]; len(spans) > 0 {
		closedNameWords(read.closer, spans, names...)
	}
}

// ofLine puts the names a line says as the reader reads them: nowPage is the
// page its name is of, "" for a database's, view's or property's, whose
// database's name now holds the mentions sourceSpans.
func (read *workspaceActivityNames) ofLine(item *workspaceActivityRecord, metadata workspaceActivityMetadata, nowPage string, sourceSpans []graphTextSpan) {
	names := []*string{&item.Name, &item.PreviousName, &item.DatabaseName}
	closedNameWords(read.closer, metadata.Mentions, names...)
	closedNameWords(read.closer, sourceSpans, names...)
	read.ofPage(nowPage, names...)
}
