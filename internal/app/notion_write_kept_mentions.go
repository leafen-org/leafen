package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// What a connection sends back of what it read: a mention of a page or a
// database it can't open reached it as "Untitled" with its ID, and the write
// names it so again (notion_block_mentions.go). A block, a value, a title or a
// name keeps for its mentions the words it has for them, as a change through
// the app keeps them (content_graph_writer_mentions.go) and one of a page's
// Markdown does (notion_page_markdown_kept_mentions.go): until 2026-12-30 a
// block written again through the Public API, or a row's text beside such a
// mention changed there or by an agent, was kept as "Untitled", and read so
// by the app of whoever may open the page, its name lost with the page. One
// new to what is written stays "Untitled": its name is nothing its writer
// could read. What is kept isn't told: every answer reads it as its
// reader reads it (mcp_reader_mentions.go).

// notionBlockKeptMentions gives the mentions of a block written through the
// Public API that its writer can't open the words the block keeps for them,
// or those the same change takes out of another; doc is the page's blocks as
// the change finds them.
func notionBlockKeptMentions(app core.App, pageID string, doc *crdt.Doc, input graphMutationInput) error {
	if doc == nil {
		return nil
	}
	if err := keepTextMentionWords(app, pageID, input.TextUpdates); err != nil {
		return err
	}
	if _, err := keepBlocksMentionWords(doc, input.Operations, unnamedMention); err != nil {
		return err
	}
	return keepMovedMentionWords(app, pageID, doc, input)
}

// keepingMentionWords is prepare, a write's naming of a value's, a title's or
// a name's mentions, and then the words it keeps for those its writer can't
// open: stored is a query of the spans it has now.
func keepingMentionWords(app core.App, prepare func([]graphTextSpan) error, stored string, params dbx.Params) func([]graphTextSpan) error {
	return func(spans []graphTextSpan) error {
		if err := prepare(spans); err != nil {
			return err
		}
		return keepStoredMentionWords(app, spans, stored, params)
	}
}

// keepStoredMentionWords gives the mentions of spans their writer can't open
// the words that stored, a query of the spans they are written over, has.
func keepStoredMentionWords(app core.App, spans []graphTextSpan, stored string, params dbx.Params) error {
	if !hasMention(spans, unnamedMention) {
		return nil
	}
	texts := []string{}
	if err := app.DB().NewQuery(stored).Bind(params).Column(&texts); err != nil {
		return err
	}
	keptMentionWordsOf(texts...).put([][]graphTextSpan{spans}, unnamedMention)
	return nil
}

// keptMentionWordsOf are the words stored JSON, spans or a block's content,
// keeps for the mentions of pages and databases in it.
func keptMentionWordsOf(stored ...string) keptMentionWords {
	kept, names := keptMentionWords{}, newRestoredNames(nil)
	for _, text := range stored {
		names.takeWritten(text)
		for key, words := range names.written {
			kept[key] = append(kept[key], words...)
		}
	}
	return kept
}

// The spans a value, a title or a name has now (keepingMentionWords).
const (
	storedRowValueSpansSQL = `SELECT COALESCE([[spans]], '') FROM {{leafen_database_row_values}}
		WHERE [[row_id]] = {:row} AND [[property_id]] = {:property}`
	storedPageTitleSpansSQL         = `SELECT COALESCE([[title_spans]], '') FROM {{leafen_pages}} WHERE [[id]] = {:id}`
	storedSourceNameSpansSQL        = `SELECT COALESCE([[title_spans]], '') FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`
	storedSourceDescriptionSpansSQL = `SELECT COALESCE([[description_spans]], '') FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`
	// A page's or a database's name as its tag in a page's Markdown gives it.
	storedTagNameSpansSQL = storedPageTitleSpansSQL + ` UNION ALL SELECT COALESCE([[title_spans]], '') FROM {{leafen_data_sources}} WHERE [[id]] = {:source}
		UNION ALL SELECT [[content]] FROM {{leafen_blocks}} WHERE [[id]] = {:block}`
	// A database's name is its sources', or its own on its block.
	storedDatabaseNameSpansSQL = `SELECT COALESCE([[source]].[[title_spans]], '') FROM {{leafen_data_sources}} AS [[source]]
			JOIN {{leafen_database_container_sources}} AS [[held]] ON [[held]].[[data_source_id]] = [[source]].[[id]]
			WHERE [[held]].[[container_id]] = {:id}
		UNION ALL SELECT [[content]] FROM {{leafen_blocks}} WHERE [[id]] = {:block}`
	storedDatabaseDescriptionSpansSQL = `SELECT COALESCE([[source]].[[description_spans]], '') FROM {{leafen_data_sources}} AS [[source]]
			JOIN {{leafen_database_container_sources}} AS [[held]] ON [[held]].[[data_source_id]] = [[source]].[[id]]
			WHERE [[held]].[[container_id]] = {:id}`
)

// commentKeptMentions is a comment's body as a connection writes it again,
// its mentions of pages it can't open by the words the comment keeps for them
// (stored, its body until now).
func commentKeptMentions(stored string, body json.RawMessage) (json.RawMessage, error) {
	parts, spans := map[string]json.RawMessage{}, []graphTextSpan{}
	if json.Unmarshal(body, &parts) != nil || json.Unmarshal(parts["rich"], &spans) != nil || !hasMention(spans, unnamedMention) {
		return body, nil
	}
	keptMentionWordsOf(stored).put([][]graphTextSpan{spans}, unnamedMention)
	rich, err := json.Marshal(spans)
	if err != nil {
		return nil, err
	}
	parts["rich"] = rich
	return json.Marshal(parts)
}
