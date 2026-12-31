package app

import (
	"encoding/hex"
	"encoding/json"

	"github.com/reearth/ygo/crdt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A Leafen archive — a workspace's or a page's, the copy made to bring it
// back — holds what the person exporting may read, as every other export
// does: a page or database mention they can't open is written as their app
// reads it, a no-access or not-found mark for its title
// (unnamedMentionWords; in a page's text document one for each character,
// collaboration_reader_mentions.go) — in that document, a block's own text,
// captions and table cells, a trashed block's, a database value, a
// database's title and description, a comment, the words it was left on and
// those a suggested edit holds, a template and a button's or an automation's
// steps; and a page link or sub-page block naming a page closed to them keeps
// neither its title nor its icon (graphBlockAsRead). The page's structure
// document holds its blocks again, and goes so too
// (content_graph_structure_reader_mentions.go). Brought back, such a mention reads
// "사용 권한 없음" or "찾을 수 없음". The marks reach the archive alone: the
// reading's own keys ("unavailable", "pageLinkUnavailable") stay out of it,
// as the app's writes leave them out. An owner's archive of their whole
// workspace keeps every title: each page there opens to them, in the trash
// too, and a mention of a page nothing answers to reads "찾을 수 없음"
// there already.

// mentionsAsRead puts an archive item's mentions as its exporter reads them.
func (access *workspaceExportArchiveAccess) mentionsAsRead(item workspaceExportInventoryItem) error {
	closer := access.closes
	value := item.Value
	switch item.Kind {
	case workspaceExportItemBlock, workspaceExportItemRowPageBlock:
		archiveBlockAsRead(access.app)(value, closer)
	case workspaceExportItemBlockTrash, workspaceExportItemRowBlockTrash:
		snapshot, _ := value["snapshot"].(map[string]any)
		blocks, _ := snapshot["blocks"].([]any)
		for _, raw := range blocks {
			block, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			archiveBlockAsRead(access.app)(map[string]any{"type": block["type"], "pageId": value["pageId"], "content": block["content"]}, closer)
			deltas, _ := block["text"].([]any)
			for _, raw := range deltas {
				if delta, ok := raw.(map[string]any); ok {
					archiveDeltaAsRead(delta, closer)
				}
			}
		}
	case workspaceExportItemRow:
		values, _ := value["values"].(map[string]any)
		for _, raw := range values {
			if cell, ok := raw.(map[string]any); ok {
				graphCellAsRead(cell, closer)
				archiveSpansWithoutReading(cell["spans"])
			}
		}
	case workspaceExportItemPage:
		// An ordinary page's title, with its spans (page_title_spans.go); a
		// full-page database's and a database page's, as its name and its
		// title cell read (page_name_mentions.go).
		if archiveSpansAsRead(value["titleSpans"], closer) {
			value["title"] = graphSpansWords(value["titleSpans"].([]any))
		} else {
			value["title"] = pageTitleAsReadBy(access.app, closer, mapString(value, "id"), mapString(value, "title"))
		}
	case workspaceExportItemComment:
		if body, ok := value["body"].(map[string]any); ok {
			archiveSpansAsRead(body["rich"], closer)
			newSuggestionReader(access.app, closer, true).archived(value)
			return access.quoteAsRead(value, body)
		}
	case workspaceExportItemDataSource:
		for words, field := range map[string]string{"title": "titleSpans", "description": "descriptionSpans"} {
			if archiveSpansAsRead(value[field], closer) {
				value[words] = graphSpansWords(value[field].([]any))
			}
		}
	case workspaceExportItemTemplate:
		archiveTemplateAsRead(access.app, value, closer)
	case workspaceExportItemProperty:
		propertyStepsAsRead(value, closer)
		if config, ok := value["config"].(map[string]any); ok {
			archiveStepsWithoutReading(config[buttonPropertyStepsKey])
		}
	case workspaceExportItemDatabaseAutomation:
		stepsAsRead(value["actionDocument"], closer)
		archiveStepsWithoutReading(value["actionDocument"])
	case workspaceExportItemYgo:
		stateHex, err := archiveDocumentAsRead(mapString(value, "stateHex"), closer())
		if err != nil {
			return err
		}
		if stateHex != "" {
			value["stateHex"] = stateHex
		}
		return archiveStructureAsRead(access.app, value, closer())
	}
	return nil
}

// workspaceExportArchiveQuotes reads the quotes of an archive's comments:
// whole is whether it is of the whole workspace, and originals the text of
// the page or database page (room) whose comment came last, so an archive
// holds one page's text at a time.
type workspaceExportArchiveQuotes struct {
	whole     bool
	room      string
	originals *notionCommentOriginals
}

// quoteAsRead puts the words a comment (value) was left on, its body's quote,
// as its exporter reads them in the app (quotesAsReadBy), with where its
// mentions lie in them. A quote that says nothing of its mentions and lost its
// words reads to its writer alone; the archive of a whole workspace, its
// owner's copy to bring back, keeps it.
func (access *workspaceExportArchiveAccess) quoteAsRead(value, body map[string]any) error {
	if mapString(body, "quote") == "" || mapString(value, "parentId") != "" || body["suggestion"] != nil {
		return nil
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return err
	}
	quotes, room := &access.quotes, firstNonempty(mapString(value, "targetId"), mapString(value, "pageId"))
	if quotes.originals == nil || quotes.room != room {
		quotes.room, quotes.originals = room, &notionCommentOriginals{}
	}
	row := storedComment{
		ID: mapString(value, "id"), PageID: mapString(value, "pageId"), TargetKind: mapString(value, "targetKind"), TargetID: room,
		BlockID: mapString(value, "blockId"), AuthorID: mapString(value, "authorId"), BodyJSON: string(encoded),
	}
	records := []commentRecord{{ID: row.ID, PageID: room, BlockID: row.BlockID, AuthorID: row.AuthorID, Body: encoded}}
	if err := quotes.originals.list(access.app, []storedComment{row}, records); err != nil {
		return err
	}
	reader := access.principal
	if quotes.whole {
		reader = row.AuthorID
	}
	closes := func([]mentionTarget) searchMentionCloser { return access.closes() }
	if err := quotes.originals.quotesAsReadBy(access.app, records, closes, reader); err != nil {
		return err
	}
	read := map[string]any{}
	if err := json.Unmarshal(records[0].Body, &read); err != nil {
		return err
	}
	for _, part := range []string{"quote", commentQuoteMentionsPart, "quoteStart", "quoteEnd", "quoteBlocks"} {
		if said, found := read[part]; found {
			body[part] = said
		}
	}
	return nil
}

// archiveStructureAsRead reads a page's structure document, a V1 update in
// hex, as its exporter reads the page's blocks, which it holds again.
func archiveStructureAsRead(app core.App, value map[string]any, closes searchMentionCloser) error {
	state, err := hex.DecodeString(mapString(value, "structuralStateHex"))
	if err != nil || len(state) == 0 {
		return nil
	}
	read, err := structureAsRead(state, mapString(value, "pageId"), closes, archiveBlockAsRead(app))
	if err != nil {
		return err
	}
	value["structuralStateHex"] = hex.EncodeToString(read)
	return nil
}

// archiveBlockAsRead is graphBlockAsReadWithName for an archive, without the
// reading's own keys.
func archiveBlockAsRead(app core.App) func(block map[string]any, closer func() searchMentionCloser) {
	return func(block map[string]any, closer func() searchMentionCloser) {
		graphBlockAsReadWithName(app)(block, closer)
		archiveContentWithoutReading(block)
	}
}

func archiveContentWithoutReading(block map[string]any) {
	content, ok := block["content"].(map[string]any)
	if !ok {
		return
	}
	delete(content, publicPageLinkUnavailableKey)
	for _, field := range graphReaderSpanFields {
		archiveSpansWithoutReading(content[field])
	}
	if cells, ok := content["cells"].([]any); ok {
		for _, cell := range cells {
			archiveSpansWithoutReading(cell)
		}
	}
	archiveStepsWithoutReading(content[buttonBlockStepsKey])
}

// archiveStepsWithoutReading takes the reading's own keys out of a button's
// or an automation's steps.
func archiveStepsWithoutReading(steps any) {
	walkSteps(steps, func(_ map[string]any, _ string, spans []any) { archiveSpansWithoutReading(spans) }, archiveContentWithoutReading)
}

// archiveSpansAsRead marks spans' closed mentions, reporting whether any was.
func archiveSpansAsRead(value any, closer func() searchMentionCloser) bool {
	spans, ok := value.([]any)
	if !ok || !graphSpansAsRead(spans, closer) {
		return false
	}
	archiveSpansWithoutReading(spans)
	return true
}

func archiveSpansWithoutReading(value any) {
	spans, _ := value.([]any)
	for _, raw := range spans {
		if span, ok := raw.(map[string]any); ok {
			delete(span, publicMentionUnavailableKey)
		}
	}
}

// archiveDeltaAsRead is a trashed block's text insert, a crdt.Delta as JSON
// writes it, as its exporter reads it.
func archiveDeltaAsRead(delta map[string]any, closer func() searchMentionCloser) {
	_, ok := delta["Insert"].(string)
	attributes, _ := delta["Attributes"].(map[string]any)
	if !ok || attributes == nil {
		return
	}
	if reach := attributesMentionReach(closer(), attributes); reach != mentionOpens {
		delta["Insert"] = unnamedMentionWords(reach, true)
	}
}

// archiveTemplateAsRead reads a database template's values and body: a
// title or text value's words again from its spans when one was closed.
func archiveTemplateAsRead(app core.App, template map[string]any, closer func() searchMentionCloser) {
	properties, _ := template["properties"].(map[string]any)
	spans, _ := template["propertySpans"].(map[string]any)
	for propertyID, raw := range spans {
		if !archiveSpansAsRead(raw, closer) {
			continue
		}
		words := graphSpansWords(raw.([]any))
		if _, plain := properties[propertyID].(string); plain {
			if properties[propertyID] == template["title"] {
				template["title"] = words
			}
			properties[propertyID] = words
		}
	}
	blocks, _ := template["blocks"].([]any)
	for _, raw := range blocks {
		if block, ok := raw.(map[string]any); ok {
			archiveBlockAsRead(app)(map[string]any{"type": block["type"], "pageId": template["pageId"], "content": block["content"]}, closer)
		}
	}
}

// archiveDocumentAsRead is a page's text document, as a V1 update in hex,
// with its closed mentions in marks: "" for one that holds none, which goes
// as it is. A mention keeps its place and length, so the document's
// positions are the page's.
func archiveDocumentAsRead(stateHex string, closes searchMentionCloser) (string, error) {
	state, err := hex.DecodeString(stateHex)
	if err != nil || len(state) == 0 {
		return "", nil
	}
	// Text stored ahead of what it builds on is read with the document.
	closed := !crdt.UpdateStandsAloneV1(state)
	for target := range collaborationMentionTargets(state) {
		if closes(target.mention, target.id) != mentionOpens {
			closed = true
			break
		}
	}
	if !closed {
		return "", nil
	}
	doc := crdt.New()
	if err := crdt.ApplyUpdateV1(doc, state, nil); err != nil {
		return "", err
	}
	rewritten, err := crdt.RewriteTextRunsV1(doc, state, readerTextRun(closes))
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(rewritten), nil
}
