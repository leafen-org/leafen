package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A list names many pages at once, and those whose names hold a mention were
// read one by one: each name's spans by queries of its own, and whether its
// reader may open each page it names asked for that page alone. Their spans
// are read together here, and the pages they name worked out together
// (mention_closer_learning.go), so a list takes a few reads however many of
// its names hold one.

// closerKnowing is a reader's closer told ahead what it will be asked of.
type closerKnowing func(targets []mentionTarget) func() searchMentionCloser

// personCloserKnowing is it for a person reading what they opened.
func personCloserKnowing(app core.App, readerID string) closerKnowing {
	return func(targets []mentionTarget) func() searchMentionCloser {
		if len(targets) == 0 {
			return readerCloser(app, readerID)
		}
		closes := pageReader(readerID).closesKnowing(app, targets)
		return func() searchMentionCloser { return closes }
	}
}

// closerAsGiven is it for a closer made elsewhere, asked one at a time.
func closerAsGiven(closer func() searchMentionCloser) closerKnowing {
	return func([]mentionTarget) func() searchMentionCloser { return closer }
}

// spansMentionTargets adds what the page and database mentions in spans name.
func spansMentionTargets(targets []mentionTarget, spans []graphTextSpan) []mentionTarget {
	for _, span := range spans {
		switch {
		case span.Mention == "page" && span.PageID != "":
			targets = append(targets, mentionTarget{mention: span.Mention, id: span.PageID})
		case span.Mention == "database" && span.DatabaseID != "":
			targets = append(targets, mentionTarget{mention: span.Mention, id: span.DatabaseID})
		}
	}
	return targets
}

// pageNamesSpans is pageNameSpans of many pages, those named with a mention
// (pagesNamedWithMentions): a database page's title cell's and an ordinary
// page's own by one read each, a full-page database's, few, by its own.
func pageNamesSpans(app core.App, pageIDs []string) (map[string][]graphTextSpan, error) {
	names := make(map[string][]graphTextSpan, len(pageIDs))
	if len(pageIDs) == 0 {
		return names, nil
	}
	encoded, err := json.Marshal(pageIDs)
	if err != nil {
		return nil, err
	}
	cells := []struct {
		ID    string `db:"id"`
		Spans string `db:"spans"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[value]].[[row_id]] AS [[id]], [[value]].[[spans]] FROM {{leafen_database_row_values}} [[value]]
		JOIN {{leafen_database_properties}} [[property]] ON [[property]].[[id]] = [[value]].[[property_id]]
		WHERE [[value]].[[row_id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[property]].[[type]] = 'title'
			AND ` + mentionSpansSQL("[[value]].[[spans]]") + `
	`).Bind(dbx.Params{"ids": string(encoded)}).All(&cells); err != nil {
		return nil, err
	}
	for _, cell := range cells {
		names[cell.ID] = databaseStoredSpans(cell.Spans)
	}
	pages := []struct {
		ID    string `db:"id"`
		Title string `db:"title"`
		Spans string `db:"title_spans"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[title]], [[title_spans]] FROM {{leafen_pages}}
		WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[kind]] <> {:kind} AND [[data_source_id]] = ''
			AND ` + mentionSpansSQL("[[title_spans]]") + `
	`).Bind(dbx.Params{"ids": string(encoded), "kind": pageKindDatabase}).All(&pages); err != nil {
		return nil, err
	}
	for _, page := range pages {
		if _, cell := names[page.ID]; cell {
			continue
		}
		if spans := decodeStoredTextSpans(page.Spans); spelledName(spans) == page.Title {
			names[page.ID] = spans
		}
	}
	for _, id := range pageIDs {
		if _, read := names[id]; read {
			continue
		}
		if spans, mentions := pageNameSpans(app, id); mentions {
			names[id] = spans
		}
	}
	return names, nil
}
