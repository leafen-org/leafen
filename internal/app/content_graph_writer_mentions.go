package app

import (
	"encoding/json"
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
// with marks for words takes the words its block keeps for it, or its target's
// name now ("Untitled" for one nothing answers to) where its block holds none,
// the marks aren't stored, and a page link takes back the title and icon its
// block keeps. What the writer says they read before the change is put back the
// same way, as the change is merged with what is stored by it
// (resolveGraphBlockContentUpdates, mergeGraphPropertyBases). A database's name and description, a
// linked one's own name, and the name a page-named database's block keeps
// are put back as a block's text is, and so are the words of a button's steps.

// restoredNames are the names of mentions' targets one write read, by
// target, and the first read of one that failed: a change isn't saved with
// "Untitled" or a page link without its title for what couldn't be read.
// written and links are what the block or property being put back keeps: its
// mentions' words, by target and length, and its page links' titles and icons,
// by page.
type restoredNames struct {
	byTarget map[string]string
	written  map[writtenMention]string
	links    map[string]map[string]any
	failed   error
}

// writtenMention is a mention as its marks tell of it: its target, and how
// many characters its words have.
type writtenMention struct {
	target string
	length int
}

// takeWritten takes what content or settings as stored keep of the mentions
// and page links in them, in place of what was taken before.
func (names *restoredNames) takeWritten(stored string) {
	names.written, names.links = map[writtenMention]string{}, map[string]map[string]any{}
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
			words := stringField(typed, "text")
			names.written[writtenMention{
				target: restoredNameKey(mention, stringField(typed, "pageId"), stringField(typed, "blockId"), stringField(typed, "databaseId")),
				length: len(utf16.Encode([]rune(words))),
			}] = words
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
		for _, item := range typed {
			names.keepWritten(item)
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

func newRestoredNames() *restoredNames {
	return &restoredNames{byTarget: map[string]string{}}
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
func restoreGraphWriteAsStored(app core.App, input *graphMutationInput) error {
	names := newRestoredNames()
	respelled := map[string]string{}
	for index := range input.TextUpdates {
		restoreClosedMentionSpans(app, names, input.TextUpdates[index].Spans)
	}
	for _, operation := range input.Operations {
		if operation.Row != nil {
			for propertyID, value := range operation.Row.Values {
				if !restoreClosedMentionSpans(app, names, value.Spans) {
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
				names.readWritten(app, `SELECT [[content]] FROM {{leafen_blocks}} WHERE [[id]] = {:id} LIMIT 1`, block.ID)
				block.Content = restoreBlockContentAsStored(app, names, respelled, block.Content)
				block.BaseContent = restoreBlockContentAsStored(app, names, map[string]string{}, block.BaseContent)
			}
		}
		if property := operation.Property; property != nil && property.Type == graphValueTypeButton {
			restorePropertyAsStored(app, names, property)
		}
		if source := operation.DataSource; source != nil {
			if !source.TitleOmitted {
				source.Title, source.TitleSpans = restoreNameAsStored(app, names, respelled, source.Title, source.TitleSpans)
			}
			if source.Description != nil {
				description := ""
				description, source.DescriptionSpans = restoreNameAsStored(app, names, nil, *source.Description, source.DescriptionSpans)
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
// with an ID, nothing for one that isn't stored yet.
func (names *restoredNames) readWritten(app core.App, query, id string) {
	stored := ""
	_, err := queryRow(app.DB().NewQuery(query).Bind(dbx.Params{"id": id}), &stored)
	names.fail(err)
	names.takeWritten(stored)
}

// restoreNameAsStored puts back the mentions of a database's name or
// description written with marks for words, and gives the words, while the
// spans spelled them, again from the spans; a name's are kept in respelled,
// by the words it was written with. Other words with marks — a rename's,
// whose formatting goes — keep each mention whose marks they still hold, in
// its order, and none of the others' marks (renamedWithMentions).
func restoreNameAsStored(app core.App, names *restoredNames, respelled map[string]string, words string, spans []graphTextSpan) (string, []graphTextSpan) {
	spelled := spelledName(spans)
	marked := append([]graphTextSpan(nil), spans...)
	restored := restoreClosedMentionSpans(app, names, spans)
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
		for next < len(marked) && segment != "" {
			index := next
			next++
			if searchMentionHasNoWords(marked[index].Mention) && strings.HasPrefix(segment, marked[index].Text) && marked[index].Text != "" {
				spans = append(spans, restored[index])
				segment = strings.TrimPrefix(segment, marked[index].Text)
			}
		}
	}
	return spelledName(spans), spans
}

// restoreClosedMentionSpans gives each mention written with marks for words
// its target's name, and reports whether it gave any.
func restoreClosedMentionSpans(app core.App, names *restoredNames, spans []graphTextSpan) bool {
	restored := false
	for index, span := range spans {
		if !searchMentionHasNoWords(span.Mention) || !closedMentionText(span.Text) {
			continue
		}
		spans[index].Text = closedMentionTargetName(app, names, span.Mention, span.PageID, span.BlockID, span.DatabaseID)
		restored = true
	}
	return restored
}

// restoreBlockContentAsStored is a block's content as written, less the
// marks its writer's reading carried and with a page link's title and icon
// as its block keeps them.
func restoreBlockContentAsStored(app core.App, names *restoredNames, respelled map[string]string, raw json.RawMessage) json.RawMessage {
	if !holdsReadersMarks(string(raw)) {
		return raw
	}
	content := map[string]any{}
	if json.Unmarshal(raw, &content) != nil {
		return raw
	}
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
func restoreContentSpans(app core.App, names *restoredNames, spans []any) {
	for _, entry := range spans {
		span, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		delete(span, publicMentionUnavailableKey)
		mention := stringField(span, "mention")
		if searchMentionHasNoWords(mention) && closedMentionText(stringField(span, "text")) {
			span["text"] = names.markedWords(app, span)
		}
	}
}

// markedWords is the words of a mention written in marks: those its block or
// property keeps for it, or else its target's name now.
func (names *restoredNames) markedWords(app core.App, span map[string]any) string {
	return names.wordsOfMarks(app, stringField(span, "text"),
		stringField(span, "mention"), stringField(span, "pageId"), stringField(span, "blockId"), stringField(span, "databaseId"))
}

// wordsOfMarks is markedWords of the marks of a mention of a target.
func (names *restoredNames) wordsOfMarks(app core.App, marks, mention, pageID, blockID, databaseID string) string {
	if words, kept := names.written[writtenMention{
		target: restoredNameKey(mention, pageID, blockID, databaseID), length: utf8.RuneCountInString(marks),
	}]; kept {
		return words
	}
	return closedMentionTargetName(app, names, mention, pageID, blockID, databaseID)
}

// restoreContentAsStored is restoreBlockContentAsStored in place. A page link
// in a block a button's step puts in (inStep) takes its page's title now where
// the button keeps none for it.
func restoreContentAsStored(app core.App, names *restoredNames, respelled map[string]string, content map[string]any, inStep bool) {
	if _, closed := content[publicPageLinkUnavailableKey]; closed {
		delete(content, publicPageLinkUnavailableKey)
		target := pageLinkContentTarget(content)
		link, kept := names.links[target]
		for key, value := range link {
			content[key] = value
		}
		if !kept && inStep && target != "" {
			content["childPageTitle"] = closedMentionTargetName(app, names, "page", target, "", "")
		}
	}
	restore := func(spans []any) { restoreContentSpans(app, names, spans) }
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

// closedMentionTargetName is a mention's target's name now: a page's title,
// or a database's, read from the page holding it; a block's words for a
// mention of a block on a page (page_mention_block_anchor.go).
func closedMentionTargetName(app core.App, names *restoredNames, mention, pageID, blockID, databaseID string) string {
	key := restoredNameKey(mention, pageID, blockID, databaseID)
	if name, known := names.byTarget[key]; known {
		return name
	}
	if mention == "page" && blockID != "" {
		name := ""
		block, there, err := pageMentionAnchorBlock(app, pageID, blockID)
		names.fail(err)
		if there {
			name = pageMentionBlockWords(app, block, pageMentionBlockSayer(app, "", block.WorkspaceID))
		}
		if name == "" {
			name = notionUnresolvedMentionTitle
		}
		names.byTarget[key] = name
		return name
	}
	target := pageID
	if mention == "database" {
		// A data source's mention is named by the source's name (data_source_mentions.go).
		dataSourceID, _, _, found, err := mentionedDataSource(app, databaseID)
		names.fail(err)
		if err == nil && found {
			name, err := mentionedDataSourceName(app, dataSourceID)
			names.fail(err)
			names.byTarget[key] = name
			return name
		}
		target, err = mcpDatabaseHolderPageIDRead(app, databaseID)
		names.fail(err)
	}
	name := ""
	_, err := queryRow(app.DB().NewQuery(`SELECT [[title]] FROM {{leafen_pages}} WHERE [[id]] = {:id} LIMIT 1`).
		Bind(dbx.Params{"id": target}), &name)
	names.fail(err)
	if name == "" {
		name = notionUnresolvedMentionTitle
	}
	names.byTarget[key] = name
	return name
}
