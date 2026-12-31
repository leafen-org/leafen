package app

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What the native API's own reads give is recorded where they give it, as
// the app's page and item opens are where its collaborative documents open
// (ygo_authorization.go): an item's page read (database_row_page.go), a
// page's words with its graph (content_graph.go), a version of a page
// (page_history.go) and a search preview's lines (workspace_search_preview.go),
// besides the lists already recorded. A call made with a person's session
// token gave an item's page and body to anyone holding that token, and an
// agent's key the same, and neither left a line.

// contentReaderOf is who a call of the native API reads as: the person in
// the app's screens, or the person through the connection whose key the
// call carries — an agent's, an app's or an integration's — named as an
// audit line names it (auditConnectionMetadata). app is the call's
// (event.App), which a key's call wraps with its connection.
func contentReaderOf(app core.App, userID string) contentReader {
	return connectionContentReader(userID, pageHistoryConnectionOf(app))
}

// connectionContentReader is the person reading through a connection, or in
// the app's screens where it is none.
func connectionContentReader(userID string, connection pageHistoryConnection) contentReader {
	if connection.Name == "" {
		return contentReader{UserID: userID, Via: contentReadViaApp, Agent: connection.agent}
	}
	return contentReader{UserID: userID, Via: connectionVia(connection), Client: connection.Name, Connection: connection.ID, Agent: connection.agent}
}

// recordRequestReads notes what a call of the native API gave its reader.
func recordRequestReads(event *core.RequestEvent, workspaceID, userID string, reads ...contentRead) {
	recordContentReads(event.App, workspaceID, contentReaderOf(event.App, userID), reads)
}

// recordGraphReads notes what a page's graph read gave: the rows its
// databases listed, and the page itself when its words came with it (they
// otherwise come with its collaborative document, which records its open).
func recordGraphReads(event *core.RequestEvent, workspaceID, userID string, items []graphReadItem, opened *contentRead) {
	reads := []contentRead{}
	if opened != nil {
		reads = append(reads, *opened)
	}
	for _, item := range items {
		if id, _ := item.Value["id"].(string); item.Kind == "row" && id != "" {
			reads = append(reads, contentRead{Kind: "row", ID: id, How: contentReadList})
		}
	}
	recordRequestReads(event, workspaceID, userID, reads...)
}

// pageOpenedRead is a page, or an item's page, opened; nil for none.
func pageOpenedRead(page *core.Record) *contentRead {
	if page == nil {
		return nil
	}
	read := contentReadOfPage(page)
	return &read
}
