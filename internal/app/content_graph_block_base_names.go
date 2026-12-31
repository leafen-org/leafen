package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a writer says they read of a block (baseContent) is told apart from
// what the block holds, and refused where it differs. A block that names a
// page closed to them reads without the name (content_graph_reader_mentions.go),
// so a base or a content that spells one isn't a reading of it, and is refused
// before it is told apart from the block. A field that names such a page is
// changed from its reading alone.

// graphNamingFields are the fields of a block's content that name a page or a
// database besides its text (graphBlockAsRead).
var graphNamingFields = append([]string{
	"caption", "cells", "linkedTitle", "linkedTitleSpans", "pageTitleSpans", buttonBlockStepsKey,
}, graphReaderPageLinkKeys...)

// graphSentBlock is a block's change as its writer sent it, before what their
// reading left out is put back in it (restoreGraphWriteAsStored).
type graphSentBlock struct {
	at, id        string
	content, base json.RawMessage
}

// graphSentBlocks are the blocks a change sends with what their writer read.
func graphSentBlocks(operations []graphOperation) []graphSentBlock {
	sent := []graphSentBlock{}
	for index, operation := range operations {
		if operation.Kind == graphOperationKindUpsertBlock && operation.Block != nil && len(operation.Block.BaseContent) != 0 {
			sent = append(sent, graphSentBlock{
				at: fmt.Sprintf("operations[%d].block.baseContent.", index), id: operation.Block.ID,
				content: operation.Block.Content, base: operation.Block.BaseContent,
			})
		}
	}
	return sent
}

// refuseGraphBasesNamingClosed refuses a change of a block's field that names
// a page or database closed to the writer, sent other than as they read it.
func refuseGraphBasesNamingClosed(app core.App, writerID, pageID string, sent []graphSentBlock) error {
	closer := readerCloser(app, writerID)
	for _, block := range sent {
		content, base := map[string]any{}, map[string]any{}
		if json.Unmarshal(block.content, &content) != nil || json.Unmarshal(block.base, &base) != nil {
			continue // Refused where the two are told apart (resolveGraphBlockContentUpdates).
		}
		changed := slices.DeleteFunc(slices.Clone(graphNamingFields), func(key string) bool {
			return graphViewValuesEqual(graphViewMergeValue(base, key), graphViewMergeValue(content, key))
		})
		if len(changed) == 0 {
			continue
		}
		kind, stored := "", ""
		if _, err := queryRow(app.DB().NewQuery(`SELECT [[type]], [[content]] FROM {{leafen_blocks}} WHERE [[id]] = {:id} LIMIT 1`).
			Bind(dbx.Params{"id": block.id}), &kind, &stored); err != nil {
			return err
		}
		held := map[string]any{}
		if json.Unmarshal([]byte(stored), &held) != nil {
			continue
		}
		read := graphContentAsRead(kind, pageID, held, closer)
		baseRead, contentRead := graphContentAsRead(kind, pageID, base, closer), graphContentAsRead(kind, pageID, content, closer)
		for _, key := range changed {
			if graphReadSame(held, read, key) {
				continue // It names nothing closed to them.
			}
			asRead := graphReadSame(base, baseRead, key) && graphReadSame(content, contentRead, key)
			switch {
			case slices.Contains(graphReaderPageLinkKeys, key):
				asRead = false // Their reading doesn't have it at all.
			case key == "linkedTitle":
				asRead = asRead && graphReadSame(base, read, key)
			}
			if !asRead {
				_, given := base[key]
				return graphRefusalAt(graphFieldChangedElsewhere(key, !given), block.at)
			}
		}
	}
	return nil
}

// graphContentAsRead is a block's content as a reader reads it, in a copy.
func graphContentAsRead(kind, pageID string, content map[string]any, closer func() searchMentionCloser) map[string]any {
	read := map[string]any{}
	if encoded, err := json.Marshal(content); err != nil || json.Unmarshal(encoded, &read) != nil {
		return content
	}
	graphBlockAsRead(map[string]any{"type": kind, "pageId": pageID, "content": read}, closer)
	return read
}

// graphReadSame reports whether two contents read the same in a field, a
// mention's marks taken as such whichever they are: one closed as it was read
// may name nothing by now.
func graphReadSame(left, right map[string]any, key string) bool {
	return graphViewValuesEqual(graphReadPlain(graphViewMergeValue(left, key)), graphReadPlain(graphViewMergeValue(right, key)))
}

// graphReadPlain is a value without what tells a mention closed from one
// missing, nor how many marks it was read in (readAs), in a copy.
func graphReadPlain(value any) any {
	switch typed := value.(type) {
	case string:
		return oneMarkPerMention(strings.ReplaceAll(typed, string(missingMentionMark), string(closedMentionMark)))
	case []any:
		plain := make([]any, len(typed))
		for index := range typed {
			plain[index] = graphReadPlain(typed[index])
		}
		return plain
	case map[string]any:
		plain := make(map[string]any, len(typed))
		for key, item := range typed {
			if key != publicMentionUnavailableKey && key != publicPageLinkUnavailableKey {
				plain[key] = graphReadPlain(item)
			}
		}
		return plain
	}
	return value
}
