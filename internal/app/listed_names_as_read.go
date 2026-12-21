package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A list that names pages or databases — the trash, the updates, a share
// window's pages above, the databases a list offers — names each as its
// reader reads the page or database itself (page_name_mentions.go): a page
// or database mention in the name closed to them in marks. It gives its
// names here together, whatever shape it carries them in, before they go out.

// listedNames are the names one answer carries, by what each names.
type listedNames struct {
	pages, sources map[string][]*string
}

func newListedNames() *listedNames {
	return &listedNames{pages: map[string][]*string{}, sources: map[string][]*string{}}
}

// page adds a page's title, a database page's and a full-page database's too.
func (names *listedNames) page(pageID string, title *string) {
	if pageID != "" && strings.TrimSpace(*title) != "" {
		names.pages[pageID] = append(names.pages[pageID], title)
	}
}

// source adds a data source's name.
func (names *listedNames) source(sourceID string, title *string) {
	if sourceID != "" && strings.TrimSpace(*title) != "" {
		names.sources[sourceID] = append(names.sources[sourceID], title)
	}
}

// asRead puts the names as readerID reads them on a screen.
func (names *listedNames) asRead(app core.App, readerID string) {
	knowing := personCloserKnowing(app, readerID)
	listedNamesRead(names.pages, func(titles map[string]*string) { pageTitlesAsReadKnowing(app, knowing, titles, true) })
	listedNamesRead(names.sources, func(titles map[string]*string) { sourceNamesAsReadKnowing(app, knowing, titles) })
}

// listedNamesRead reads each name once and puts it wherever the answer
// carries it: spelled as it was, or without the spaces at its ends.
func listedNamesRead(listed map[string][]*string, read func(map[string]*string)) {
	if len(listed) == 0 {
		return
	}
	written, titles := make(map[string]string, len(listed)), make(map[string]*string, len(listed))
	for id, places := range listed {
		title := *places[0]
		written[id], titles[id] = title, &title
	}
	read(titles)
	for id, places := range listed {
		if *titles[id] == written[id] {
			continue
		}
		for _, place := range places {
			*place = *titles[id]
		}
	}
}

// titleThenAsRead is a title a page had, with the formatting kept beside it
// then, as a reader's closer reads it: by that formatting while it spells the
// title, else by the mentions the page's name holds now.
func titleThenAsRead(app core.App, closer func() searchMentionCloser, pageID, title, spansThen string) string {
	if spans := decodeStoredTextSpans(spansThen); len(spans) > 0 && spelledName(spans) == title {
		return databaseNameAsRead(closer, title, spans)
	}
	if spans, mentions := pageNameMentionSpans(app, pageID); mentions {
		closedNameWords(closer, spans, &title)
	}
	return title
}

// closedNameWords is a page's name as it was written once — in its updates,
// which keep the words alone — as a reader's closer reads it: the words of
// each mention in spans closed to them in marks, wherever they stand in it
// (historyChangesAsRead).
func closedNameWords(closer func() searchMentionCloser, spans []graphTextSpan, names ...*string) {
	for _, span := range spans {
		reach := searchMentionReach(closer(), span.Mention, span.PageID, span.DatabaseID)
		if span.Text == "" || reach == mentionOpens {
			continue
		}
		for _, name := range names {
			*name = strings.ReplaceAll(*name, span.Text, unnamedMentionWords(reach, span.Text, true))
		}
	}
}
