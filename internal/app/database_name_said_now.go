package app

import (
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database's or a source's name that goes to a screen as words alone — a
// source in a list of them, a path, a found row's database — says each
// person it mentions by their name now, as one that goes with its spans is
// said on the screen (closedMentions.ts). It said the words it was written
// with, so whoever changed their name kept the old one in search and in the
// lists that offer a source.

func mentionsPerson(spans []graphTextSpan) bool {
	return slices.ContainsFunc(spans, func(span graphTextSpan) bool { return span.Mention == "person" && span.UserID != "" })
}

// spansSaidNow is a name's spans with each person of the workspace's they
// mention by their name now.
func spansSaidNow(app core.App, workspaceID string, spans []graphTextSpan) []graphTextSpan {
	if workspaceID == "" || !mentionsPerson(spans) {
		return spans
	}
	ids := []string{}
	for _, span := range spans {
		if span.Mention == "person" {
			ids = append(ids, span.UserID)
		}
	}
	names, err := personMentionNames(app, workspaceID, ids)
	// dropped read: names only; unread, the people go as kept
	if err != nil || len(names) == 0 {
		return spans
	}
	said := slices.Clone(spans)
	for index, span := range said {
		if span.Mention == "person" {
			said[index].Text = personMentionText(names, span.UserID, span.Text)
		}
	}
	return said
}

// searchNameWordsNow is a name's words as search finds it (searchWordsOf), a
// person it mentions by their name now, as in a page's text.
func searchNameWordsNow(app core.App, workspaceID string, spans []graphTextSpan, title string) string {
	if !mentionsPerson(spans) {
		return searchWordsOf(spans, title)
	}
	said := spansSaidNow(app, workspaceID, spans)
	return searchWordsOf(said, spelledName(said))
}

// nameSaidNow is a name of the workspace's, read for its reader
// (databaseNameSpansAsRead), as words.
func nameSaidNow(app core.App, workspaceID string, read databaseNameRead) string {
	if !mentionsPerson(read.Spans) {
		return read.Title
	}
	return spelledName(spansSaidNow(app, workspaceID, read.Spans))
}

// containerNameSaidNow is nameSaidNow for a name of a database given by its
// ID, its own or one of its sources'.
func containerNameSaidNow(app core.App, containerID string, read databaseNameRead) string {
	if !mentionsPerson(read.Spans) {
		return read.Title
	}
	workspaceID := ""
	// dropped read: names only; unread, the name goes as kept
	if app.DB().NewQuery(`SELECT [[workspace_id]] FROM {{leafen_database_containers}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": containerID}).Row(&workspaceID) != nil {
		return read.Title
	}
	return nameSaidNow(app, workspaceID, read)
}

// inlineDatabaseTitleSpansAsRead puts, on the databases held in pages' bodies
// that a search lists as pages, the spans of the name each is listed by, as
// the reader's closer reads them, while the name holds a mention
// (namedPagesTitleSpansAsReadBy does for the pages).
func inlineDatabaseTitleSpansAsRead(app core.App, closer func() searchMentionCloser, databases []*pageResponse) error {
	ids := make([]string, 0, len(databases))
	for _, database := range databases {
		ids = append(ids, database.ID)
	}
	if len(ids) == 0 {
		return nil
	}
	names, err := databaseContainerNamesFor(app, namedForEveryone, ids)
	if err != nil {
		return err
	}
	for _, database := range databases {
		name := names[database.ID]
		spellings := [][]graphTextSpan{name.Spans}
		if len(name.Sources) > 0 {
			spellings = append(spellings, name.Sources[0].Spans)
		}
		for _, spans := range spellings {
			if !slices.ContainsFunc(spans, func(span graphTextSpan) bool { return span.Mention != "" }) {
				continue
			}
			if read, _ := typedSpansAsRead(spans, closer); spelledName(read) == database.Title {
				database.TitleSpans = read
				break
			}
		}
	}
	return nil
}
