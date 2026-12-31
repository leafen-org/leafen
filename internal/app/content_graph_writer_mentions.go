package app

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a writer sends back of what they read: a page's graph reaches its
// reader with the words of a mention they can't open in marks and a closed
// page link without its title (content_graph_reader_mentions.go). A change
// they write keeps what the page holds for everyone else: a mention written
// with marks for words takes the words its block, cell or name keeps for it,
// and where that holds none — one brought from another page — "Untitled" for
// what its writer couldn't read, whose name is nothing of theirs to write:
// whoever may open it reads its name now. The marks aren't stored, and a page
// link takes back the title and icon its block keeps. What the writer says they
// read before the change is put back the same way, as the change is merged with what is stored by it
// (resolveGraphBlockContentUpdates, mergeGraphPropertyBases). A database's name and description, a
// linked one's own name, and the name a page-named database's block keeps
// are put back as a block's text is, and so are the words of a button's steps.
// A mark says nothing of the name it stands for, so a field sent back as it was
// read is the field as kept, and in one that was changed a mention takes the
// words the block keeps for its target, in their order.

// restoredNames are what the block, cell, name or property being put back
// keeps: its mentions' words, by target in their order (written; given counts
// those of a target given back so far), and its page links' titles and icons,
// by page (links); and the first read of it that failed: a change isn't saved
// with "Untitled" or a page link without its title for what couldn't be read.
// closer is how mentions stand to the writer, nil where that isn't known.
type restoredNames struct {
	closer  func() searchMentionCloser
	written map[string][]string
	given   map[string]int
	links   map[string]map[string]any
	// ofLine is that the block is a page made of its line, whose title is put
	// back with the line's words (lineTitleAsStored).
	ofLine bool
	failed error
}

// takeWritten takes what content or settings as stored keep of the mentions
// and page links in them, in place of what was taken before.
func (names *restoredNames) takeWritten(stored string) {
	names.written, names.given, names.links = map[string][]string{}, map[string]int{}, map[string]map[string]any{}
	var content any
	if json.Unmarshal([]byte(stored), &content) == nil {
		names.keepWritten(content)
	}
}

func (names *restoredNames) keepWritten(value any) {
	switch typed := value.(type) {
	case []any:
		for _, item := range typed {
			names.keepWritten(item)
		}
	case map[string]any:
		if mention := stringField(typed, "mention"); searchMentionHasNoWords(mention) {
			target := restoredNameKey(mention, stringField(typed, "pageId"), stringField(typed, "blockId"), stringField(typed, "databaseId"))
			names.written[target] = append(names.written[target], stringField(typed, "text"))
			return
		}
		if target := pageLinkContentTarget(typed); target != "" {
			link := map[string]any{}
			for _, key := range graphReaderPageLinkKeys {
				if kept, ok := typed[key]; ok {
					link[key] = kept
				}
			}
			// A step that opens a page names it too, and keeps no title of it.
			if len(link) > 0 || stringField(typed, "childPageId") != "" {
				names.links[target] = link
			}
		}
		for _, key := range slices.Sorted(maps.Keys(typed)) {
			names.keepWritten(typed[key])
		}
	}
}

// pageLinkContentTarget is the page a page link's or sub-page block's content names.
func pageLinkContentTarget(content map[string]any) string {
	if target := stringField(content, "childPageId"); target != "" {
		return target
	}
	return stringField(content, "pageId")
}

func newRestoredNames(closer func() searchMentionCloser) *restoredNames {
	return &restoredNames{closer: closer}
}

// readSpans is takeWritten of the spans a query reads.
func (names *restoredNames) readSpans(app core.App, query string, params dbx.Params) {
	stored := ""
	_, err := queryRow(app.DB().NewQuery(query).Bind(params), &stored)
	names.fail(err)
	names.takeWritten(stored)
}

// readPageName is takeWritten of a page's name: its own spans, or those it is
// spelled from where it goes by a database's name or its title cell
// (pageNameSpans).
func (names *restoredNames) readPageName(app core.App, pageID string) {
	names.readSpans(app, `SELECT [[title_spans]] FROM {{leafen_pages}} WHERE [[id]] = {:id}`, dbx.Params{"id": pageID})
	spans, mentions := pageNameSpans(app, pageID)
	if !mentions {
		return
	}
	encoded, err := json.Marshal(spans)
	names.fail(err)
	names.takeWritten(string(encoded))
}

// readBlockText is takeWritten of a block's text as its page keeps it.
func (names *restoredNames) readBlockText(app core.App, blockID string) {
	names.takeWritten("")
	block, found, err := loadStoredNotionBlock(app, blockID)
	names.fail(err)
	if err != nil || !found {
		return
	}
	document, found, err := readPageText(app, block.PageID)
	names.fail(err)
	if err != nil || !found {
		return
	}
	spans, _ := rowPageBlockTextAsItStands(document, block.ID, true)
	encoded, err := json.Marshal(spans)
	names.fail(err)
	names.takeWritten(string(encoded))
}

// fail keeps the first read that failed.
func (names *restoredNames) fail(err error) {
	if err != nil && names.failed == nil {
		names.failed = err
	}
}

// restoreGraphWriteAsStored puts back, in a change written through the app,
// what its writer's reading left out. A page title written as a database's
// name read with marks — the name its block or its source spells — takes
// that name's words again. err is a target's name or a block not read: the
// change is not saved then.
func restoreGraphWriteAsStored(app core.App, writerID string, input *graphMutationInput) error {
	names := newRestoredNames(readerCloser(app, writerID))
	respelled := map[string]string{}
	for _, update := range input.TextUpdates {
		if spansHoldMarks(update.Spans) {
			names.readBlockText(app, update.BlockID)
			restoreClosedMentionSpans(names, update.Spans)
		}
	}
	for _, operation := range input.Operations {
		if operation.Row != nil {
			for propertyID, value := range operation.Row.Values {
				if spansHoldMarks(value.Spans) {
					names.readSpans(app, `SELECT COALESCE([[spans]], '') FROM {{leafen_database_row_values}}
						WHERE [[row_id]] = {:row} AND [[property_id]] = {:property} LIMIT 1`, dbx.Params{"row": operation.Row.ID, "property": propertyID})
				}
				if !restoreClosedMentionSpans(names, value.Spans) {
					// Words alone (content_graph_writer_cells.go).
					operation.Row.Values[propertyID] = restoreCellWordsAsStored(app, names, operation.Row.ID, propertyID, value)
					continue
				}
				var words strings.Builder
				for _, span := range value.Spans {
					words.WriteString(span.Text)
				}
				if encoded, err := json.Marshal(words.String()); err == nil && len(value.Value) > 0 && value.Value[0] == '"' {
					value.Value = encoded
				}
				operation.Row.Values[propertyID] = value
			}
		}
		if operation.Kind == graphOperationKindUpsertBlock && operation.Block != nil {
			block := operation.Block
			if holdsReadersMarks(string(block.Content)) || holdsReadersMarks(string(block.BaseContent)) {
				stored := names.readWritten(app, `SELECT [[content]] FROM {{leafen_blocks}} WHERE [[id]] = {:id} LIMIT 1`, block.ID)
				names.ofLine = block.Type == graphBlockTypeChildPage
				block.Content = restoreBlockContentAsStored(app, names, respelled, stored, block.Content)
				block.BaseContent = restoreBlockContentAsStored(app, names, map[string]string{}, stored, block.BaseContent)
				if block.Type == graphBlockTypeInlineDatabase {
					block.Content = databaseKeptNamesAsStored(stored, block.Content)
					block.BaseContent = databaseKeptNamesAsStored(stored, block.BaseContent)
				}
				names.ofLine = false
			}
		}
		if property := operation.Property; property != nil && property.Type == graphValueTypeButton {
			restorePropertyAsStored(app, names, property)
		}
		if source := operation.DataSource; source != nil {
			if !source.TitleOmitted {
				if spansHoldMarks(source.TitleSpans) {
					names.readSpans(app, `SELECT [[title_spans]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`, dbx.Params{"id": source.ID})
				}
				source.Title, source.TitleSpans = restoreNameAsStored(names, respelled, source.Title, source.TitleSpans)
			}
			if source.Description != nil {
				if spansHoldMarks(source.DescriptionSpans) {
					names.readSpans(app, `SELECT [[description_spans]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`, dbx.Params{"id": source.ID})
				}
				description := ""
				description, source.DescriptionSpans = restoreNameAsStored(names, nil, *source.Description, source.DescriptionSpans)
				source.Description = &description
			}
		}
	}
	if input.PageTitle != nil {
		if title, marked := respelled[*input.PageTitle]; marked {
			input.PageTitle = &title
		} else if holdsMentionMarks(*input.PageTitle) {
			title := withoutMentionMarks(*input.PageTitle)
			input.PageTitle = &title
		}
	}
	return names.failed
}

// readWritten is takeWritten of what a query reads of the block or property
// with an ID, which it answers with; nothing for one that isn't stored yet.
func (names *restoredNames) readWritten(app core.App, query, id string) string {
	stored := ""
	_, err := queryRow(app.DB().NewQuery(query).Bind(dbx.Params{"id": id}), &stored)
	names.fail(err)
	names.takeWritten(stored)
	return stored
}

// restoreNameAsStored puts back the mentions of a database's name or
// description written with marks for words, and gives the words, while the
// spans spelled them, again from the spans; a name's are kept in respelled,
// by the words it was written with. Other words with marks — a rename's,
// whose formatting goes — keep each mention whose marks they still hold, in
// its order, and none of the others' marks (renamedWithMentions).
func restoreNameAsStored(names *restoredNames, respelled map[string]string, words string, spans []graphTextSpan) (string, []graphTextSpan) {
	spelled := spelledName(spans)
	marked := append([]graphTextSpan(nil), spans...)
	restored := restoreClosedMentionSpans(names, spans)
	if words != spelled {
		if restored || holdsMentionMarks(words) {
			return renamedWithMentions(words, marked, spans)
		}
		return words, spans
	}
	if restored && respelled != nil {
		respelled[spelled] = spelledName(spans)
	}
	return spelledName(spans), spans
}

// renamedWithMentions is a renamed name's words and spans: each run of marks
// in them that a mention of the name read before (marked, the same mention
// as named again in restored) stands for, in order, is that mention again;
// a run none stands for goes; the other words are plain.
func renamedWithMentions(words string, marked, restored []graphTextSpan) (string, []graphTextSpan) {
	if mentionMarksIn(words) > mentionMarksIn(spelledName(marked)) {
		words = oneMarkPerMention(words) // Read by an app opened before (readAs).
	}
	// One read by its name with marks in it (mention_names_inside.go) is that
	// mention where the words hold that name whole.
	for index, span := range marked {
		if !searchMentionHasNoWords(span.Mention) || !holdsMentionMarks(span.Text) || closedMentionText(span.Text) {
			continue
		}
		if before, after, found := strings.Cut(words, span.Text); found {
			_, spans := renamedWithMentions(before, marked[:index], restored[:index])
			_, rest := renamedWithMentions(after, marked[index+1:], restored[index+1:])
			spans = append(append(spans, restored[index]), rest...)
			return spelledName(spans), spans
		}
	}
	spans := []graphTextSpan{}
	next := 0
	plain := func(text string) {
		if text != "" {
			spans = append(spans, graphTextSpan{Text: text})
		}
	}
	runes := []rune(words)
	for start := 0; start < len(runes); {
		end := start
		isMark := runes[start] == closedMentionMark || runes[start] == missingMentionMark
		for end < len(runes) && (runes[end] == closedMentionMark || runes[end] == missingMentionMark) == isMark {
			end++
		}
		segment := string(runes[start:end])
		start = end
		if !isMark {
			plain(segment)
			continue
		}
		for left := utf8.RuneCountInString(segment); next < len(marked) && left > 0; next++ {
			marks := marked[next].Text
			if searchMentionHasNoWords(marked[next].Mention) && closedMentionText(marks) && utf8.RuneCountInString(marks) <= left {
				spans = append(spans, restored[next])
				left -= utf8.RuneCountInString(marks)
			}
		}
	}
	return spelledName(spans), spans
}

// spansHoldMarks is whether a mention in spans is written with marks.
func spansHoldMarks(spans []graphTextSpan) bool {
	return slices.ContainsFunc(spans, func(span graphTextSpan) bool {
		return searchMentionHasNoWords(span.Mention) && holdsMentionMarks(span.Text)
	})
}

// restoreClosedMentionSpans gives each mention written with marks in its
// words those kept for it, and reports whether it gave any.
func restoreClosedMentionSpans(names *restoredNames, spans []graphTextSpan) bool {
	restored := false
	for index, span := range spans {
		if !searchMentionHasNoWords(span.Mention) || !holdsMentionMarks(span.Text) {
			continue
		}
		spans[index].Text = names.wordsOfMarks(span.Text, span.Mention, span.PageID, span.BlockID, span.DatabaseID)
		restored = true
	}
	return restored
}

// restoreBlockContentAsStored is a block's content as written, less the
// marks its writer's reading carried and with a page link's title and icon
// as its block keeps them (stored).
func restoreBlockContentAsStored(
	app core.App, names *restoredNames, respelled map[string]string, stored string, raw json.RawMessage,
) json.RawMessage {
	if !holdsReadersMarks(string(raw)) {
		return raw
	}
	content := map[string]any{}
	if json.Unmarshal(raw, &content) != nil {
		return raw
	}
	names.takeFieldsAsKept(content, stored, graphFieldsKeptAsRead, func(kept map[string]any) map[string]any {
		return graphContentAsRead("", "", kept, names.closer)
	})
	restoreContentAsStored(app, names, respelled, content, false)
	encoded, err := json.Marshal(content)
	if err != nil {
		return raw
	}
	return encoded
}

// holdsReadersMarks reports whether content a writer sends back holds what a
// reading puts in it for what its reader can't open.
func holdsReadersMarks(raw string) bool {
	return holdsMentionMarks(raw) ||
		strings.Contains(raw, `"`+publicPageLinkUnavailableKey+`"`) || strings.Contains(raw, `"`+publicMentionUnavailableKey+`"`)
}

// restoreContentSpans puts back the mentions of a content's spans, and takes
// the reading's own key out of them.
func restoreContentSpans(names *restoredNames, spans []any) {
	for _, entry := range spans {
		span, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		delete(span, publicMentionUnavailableKey)
		mention := stringField(span, "mention")
		if words := stringField(span, "text"); searchMentionHasNoWords(mention) && holdsMentionMarks(words) {
			span["text"] = names.wordsOfMarks(words, mention, stringField(span, "pageId"), stringField(span, "blockId"), stringField(span, "databaseId"))
		}
	}
}

// wordsOfMarks is the words of a mention of a target written with marks in
// them: those kept for it — of several, the ones as long, which a page's
// document tells (unnamedMentionPlace), else the next in their order — or
// "Untitled" for what the marks stand for where none are.
func (names *restoredNames) wordsOfMarks(marked, mention, pageID, blockID, databaseID string) string {
	target := restoredNameKey(mention, pageID, blockID, databaseID)
	kept := names.written[target]
	if len(kept) == 0 {
		return closedMentionsSaid(marked, func(bool) string { return notionUnresolvedMentionTitle })
	}
	at := min(names.given[target], len(kept)-1)
	names.given[target]++
	if length := len(utf16.Encode([]rune(marked))); length > 1 {
		if as := slices.IndexFunc(kept, func(words string) bool { return len(utf16.Encode([]rune(words))) == length }); as >= 0 {
			at = as
		}
	}
	return kept[at]
}

// graphFieldsKeptAsRead are the fields of a block's content sent back as they
// were read that are the block's own again: not the ones its page is named by,
// whose words are followed as they are put back (restoreContentAsStored).
var graphFieldsKeptAsRead = append([]string{"cells", "linkedTitle", "linkedTitleSpans", "text", buttonBlockStepsKey}, graphReaderSpanFields...)

// takeFieldsAsKept gives content, as its writer sent it, each of fields that
// says what the writer reads there (read) of what is stored, as it is stored:
// a mention's marks don't tell which of several names of its page stood there.
func (names *restoredNames) takeFieldsAsKept(
	content map[string]any, stored string, fields []string, read func(kept map[string]any) map[string]any,
) {
	names.given = map[string]int{}
	kept := map[string]any{}
	if names.closer == nil || json.Unmarshal([]byte(stored), &kept) != nil {
		return
	}
	asRead := read(kept)
	for _, field := range fields {
		if _, sent := content[field]; sent && kept[field] != nil && graphReadSame(content, asRead, field) {
			content[field] = kept[field]
		}
	}
}

// restoreContentAsStored is restoreBlockContentAsStored in place. A page link
// in a block a button's step puts in (inStep) is "Untitled" where the button
// keeps no title for it.
func restoreContentAsStored(app core.App, names *restoredNames, respelled map[string]string, content map[string]any, inStep bool) {
	if _, closed := content[publicPageLinkUnavailableKey]; closed {
		delete(content, publicPageLinkUnavailableKey)
		target := pageLinkContentTarget(content)
		link, kept := names.links[target]
		for key, value := range link {
			content[key] = value
		}
		if !kept && inStep && target != "" {
			content["childPageTitle"] = notionUnresolvedMentionTitle
		}
	} else if title := stringField(content, "childPageTitle"); holdsMentionMarks(title) {
		// The page opens to the writer, and one its name mentions doesn't.
		if kept, linked := names.links[pageLinkContentTarget(content)]["childPageTitle"]; linked {
			content["childPageTitle"] = kept
		} else if !names.ofLine {
			content["childPageTitle"] = closedMentionsSaid(title, func(bool) string { return notionUnresolvedMentionTitle })
		}
	}
	restore := func(spans []any) { restoreContentSpans(names, spans) }
	for _, field := range graphReaderSpanFields {
		if spans, ok := content[field].([]any); ok {
			restore(spans)
			if _, plain := content["text"].(string); plain && field != "caption" {
				content["text"] = graphSpansWords(spans)
			}
		}
	}
	if cells, ok := content["cells"].([]any); ok {
		for _, cell := range cells {
			if spans, ok := cell.([]any); ok {
				restore(spans)
			}
		}
	}
	// A database's name on its block, a linked one's own words with it.
	if spans, ok := content["linkedTitleSpans"].([]any); ok {
		spelled := graphSpansWords(spans)
		restore(spans)
		if title, plain := content["linkedTitle"].(string); plain && title == spelled {
			content["linkedTitle"] = graphSpansWords(spans)
		} else if plain {
			content["linkedTitle"] = withoutMentionMarks(title)
		}
	}
	if spans, ok := content["pageTitleSpans"].([]any); ok {
		spelled := graphSpansWords(spans)
		restore(spans)
		respelled[spelled] = graphSpansWords(spans)
	}
	// The name a linked database's page is made with, its title the same.
	if made, ok := content["generatedPageTitle"].(string); ok && holdsMentionMarks(made) {
		respelled[made] = madeNameAsStored(app, names, stringField(content, "dataSourceId"), made)
		content["generatedPageTitle"] = respelled[made]
	}
	// A button's steps (content_graph_step_mentions.go).
	if steps, ok := content[buttonBlockStepsKey]; ok {
		stepsAsStored(app, names, steps)
	}
}

// closedMentionText reports words that are only a mention's marks of one
// kind: no-access or not-found.
func closedMentionText(text string) bool {
	return text != "" && (strings.Trim(text, string(closedMentionMark)) == "" ||
		strings.Trim(text, string(missingMentionMark)) == "")
}

// restoredNameKey names a mention's target among those a write puts back.
func restoredNameKey(mention, pageID, blockID, databaseID string) string {
	return mention + ":" + pageID + "#" + blockID + databaseID
}
