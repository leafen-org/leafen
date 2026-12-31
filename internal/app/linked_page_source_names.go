package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A linked database's own page goes by its source's name, and that name may
// mention a page closed to someone both databases open to. The name the page
// goes by says the source's name as the source itself does to its reader, and
// is kept with its words when a writer gives it as they read it.

// asRead is what names the page as a reader's closer reads it: its source's
// name with a mention closed to them in marks on a screen, "Untitled" to an
// agent, and the name it was made with, which may spell the source's name in
// words no list knows (respelledMadeName), the same.
func (name linkedPageName) asRead(closer func() searchMentionCloser, screen bool) linkedPageName {
	spans := decodeStoredTextSpans(name.SourceSpans)
	if !name.Source.Valid || !querySpansHoldMention(spans) {
		return name
	}
	for _, span := range spans {
		reach := spanMentionReach(closer(), span)
		if span.Text == "" || reach == mentionOpens {
			continue
		}
		words := unnamedMentionWords(reach, screen)
		name.Made = strings.ReplaceAll(name.Made, span.Text, words)
		name.Source.String = strings.ReplaceAll(name.Source.String, span.Text, words)
	}
	return name
}

// asSearched is what names the page as search finds it: without the words of
// the pages and databases its source's name mentions (searchWordsOf).
func (name linkedPageName) asSearched() linkedPageName {
	spans := decodeStoredTextSpans(name.SourceSpans)
	if !name.Source.Valid || len(spans) == 0 || spelledName(spans) != name.Source.String {
		return name
	}
	name.Source.String = searchWordsOf(spans, name.Source.String)
	for _, span := range spans {
		if searchMentionHasNoWords(span.Mention) && span.Text != "" {
			name.Made = strings.ReplaceAll(name.Made, span.Text, "")
		}
	}
	return name
}

// pageNameMentionSpans is the spans holding the mentions a page's name says
// now: its own (pageNameSpans), or its source's while it goes by the name it
// was made with.
func pageNameMentionSpans(app core.App, pageID string) ([]graphTextSpan, bool) {
	if spans, mentions := pageNameSpans(app, pageID); mentions {
		return spans, true
	}
	spans, found := linkedPagesSourceSpans(app, []string{pageID})[pageID]
	return spans, found
}

// linkedPagesSourceSpans is, of the pages, each that goes by its source's
// name while that name holds a page or database mention, that name's spans.
func linkedPagesSourceSpans(app core.App, pageIDs []string) map[string][]graphTextSpan {
	sources := map[string][]graphTextSpan{}
	for id, name := range linkedPageNames(app, pageIDs) {
		if spans := decodeStoredTextSpans(name.SourceSpans); name.goesByMadeName() && querySpansHoldMention(spans) {
			sources[id] = spans
		}
	}
	return sources
}

// pagesFoundByOtherWords is, of the pages, those search finds by other words
// than their titles are written in (searchNameWords): a name holding a
// mention or an emoji, or a linked database's page's whose source's does.
func pagesFoundByOtherWords(app core.App, pageIDs []string) ([]string, error) {
	named, err := pagesNamedWith(app, pageIDs, searchNameSpansSQL)
	if err != nil {
		return nil, err
	}
	for id := range linkedPagesSourceSpans(app, pageIDs) {
		named = append(named, id)
	}
	return named, nil
}

// graphBlockAsReadWithName is graphBlockAsRead of a block that may keep the
// name its page was made with (generatedPageTitle), its source's name then.
func graphBlockAsReadWithName(app core.App) func(block map[string]any, closer func() searchMentionCloser) {
	return func(block map[string]any, closer func() searchMentionCloser) {
		graphBlockAsRead(block, closer)
		madeNameInBlockAsRead(app, block, closer)
	}
}

// madeNameInBlockAsRead puts that name as a reader's closer reads it. A
// page's whole graph says it by its source's name now (graphMadeNameAsRead);
// one block of it, in a change, an archive or a past version, as it is kept;
// none of it where the database its source is from is closed to them or gone.
func madeNameInBlockAsRead(app core.App, block map[string]any, closer func() searchMentionCloser) {
	content, _ := block["content"].(map[string]any)
	name := linkedPageName{Made: mapString(content, "generatedPageTitle")}
	if name.Made == "" {
		return
	}
	if container := mapString(content, "sourceContainerId"); container != "" && !closer()("database", container).opens() {
		delete(content, "generatedPageTitle")
		return
	}
	// dropped read: names only; unread, the name goes as kept, as its page's title does
	_ = app.DB().NewQuery(`SELECT [[title]] AS [[source_title]], [[title_spans]] AS [[source_spans]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": mapString(content, "dataSourceId")}).One(&name)
	content["generatedPageTitle"] = name.asRead(closer, true).Made
}

// madeNameAsStored is the name a linked database's page is made with, given
// in marks where its writer read a mention in its source's name so, with the
// words that name spells; marks no mention of it stands for go.
func madeNameAsStored(app core.App, names *restoredNames, sourceID, made string) string {
	source := struct {
		Title string `db:"title"`
		Spans string `db:"title_spans"`
	}{}
	_, err := queryRow(app.DB().NewQuery(`SELECT [[title]], [[title_spans]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id} LIMIT 1`).
		Bind(dbx.Params{"id": sourceID}), &source.Title, &source.Spans)
	names.fail(err)
	if spans := decodeStoredTextSpans(source.Spans); len(spans) > 0 && spelledName(spans) == source.Title {
		if read := spelledName(names.mentionsMarkedIn(made, spans)); mentionMarksIn(made) > mentionMarksIn(read) {
			made = strings.Replace(oneMarkPerMention(made), oneMarkPerMention(read), source.Title, 1) // Read by an app opened before (readAs).
		} else {
			made = strings.Replace(made, read, source.Title, 1)
		}
	}
	return strings.TrimSpace(withoutMentionMarks(made))
}
