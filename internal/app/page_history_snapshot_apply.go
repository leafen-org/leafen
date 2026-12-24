package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Applying a write's history deltas to the page's history projection: the
// blocks' spans, their text and the typing spans a checkpoint settles
// (page_history_snapshot_projection.go captures the deltas).

func applyPageHistoryGraphDeltas(
	app core.App, workspaceID, pageID string, version int, deltas []pageHistoryGraphDelta,
) error {
	// The blocks deleted one after another end their spans together: two
	// statements for each, a 20,100-block deletion ran 40,000 of them while
	// it held the one write connection (2026-11-08). So do those put in or
	// changed, and their new spans begin together.
	changed, changedIDs := []pageHistoryGraphDelta{}, map[string]struct{}{}
	writeChanged := func() error {
		if len(changed) == 0 {
			return nil
		}
		spans := changed
		changed, changedIDs = nil, map[string]struct{}{}
		return writePageHistoryBlockSpans(app, workspaceID, pageID, version, spans)
	}
	deleted := []string{}
	endDeleted := func() error {
		if len(deleted) == 0 {
			return nil
		}
		encoded, err := json.Marshal(deleted)
		if err != nil {
			return err
		}
		deleted = deleted[:0]
		for _, table := range []string{pageHistoryBlockSpansTable, pageHistoryTextSpansTable} {
			if _, err := app.DB().NewQuery(`
				UPDATE {{` + table + `}} SET [[valid_through]]={:through}
				WHERE [[page_id]]={:pageId} AND [[valid_through]] IS NULL
					AND [[block_id]] IN (SELECT [[value]] FROM json_each({:blockIds}))
			`).Bind(dbx.Params{"through": version - 1, "pageId": pageID, "blockIds": string(encoded)}).Execute(); err != nil {
				return err
			}
		}
		return nil
	}
	for _, delta := range deltas {
		if delta.Deleted {
			if err := writeChanged(); err != nil {
				return err
			}
			deleted = append(deleted, delta.BlockID)
			continue
		}
		if err := endDeleted(); err != nil {
			return err
		}
		// One named again takes its span after the one before it.
		if _, again := changedIDs[delta.BlockID]; again || len(changed) >= pageHistorySpansTogether {
			if err := writeChanged(); err != nil {
				return err
			}
		}
		changed, changedIDs[delta.BlockID] = append(changed, delta), struct{}{}
	}
	if err := writeChanged(); err != nil {
		return err
	}
	return endDeleted()
}

// pageHistorySpansTogether is how many blocks' spans begin in one statement.
const pageHistorySpansTogether = 500

// writePageHistoryBlockSpans ends the open spans of these blocks, each named
// once, and begins the ones they have from a version on.
func writePageHistoryBlockSpans(
	app core.App, workspaceID, pageID string, version int, deltas []pageHistoryGraphDelta,
) error {
	ids, spans := make([]string, len(deltas)), make([][7]any, len(deltas))
	for index, delta := range deltas {
		ids[index] = delta.BlockID
		spans[index] = [7]any{delta.BlockID, delta.AfterID, delta.ParentID, delta.Type, string(delta.Content), delta.Created, delta.Updated}
	}
	named, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	begun, err := json.Marshal(spans)
	if err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_page_history_block_spans}} SET [[valid_through]]={:through}
		WHERE [[page_id]]={:pageId} AND [[valid_through]] IS NULL
			AND [[block_id]] IN (SELECT [[value]] FROM json_each({:blockIds}))
	`).Bind(dbx.Params{"through": version - 1, "pageId": pageID, "blockIds": string(named)}).Execute(); err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		INSERT INTO {{leafen_page_history_block_spans}}
			([[workspace_id]], [[page_id]], [[block_id]], [[valid_from]], [[valid_through]],
			 [[after_id]], [[parent_id]], [[type]], [[content]], [[created_at]], [[updated_at]])
		SELECT {:workspaceId}, {:pageId}, json_extract([[each]].[[value]], '$[0]'), {:version}, NULL,
			json_extract([[each]].[[value]], '$[1]'), json_extract([[each]].[[value]], '$[2]'),
			json_extract([[each]].[[value]], '$[3]'), json_extract([[each]].[[value]], '$[4]'),
			json_extract([[each]].[[value]], '$[5]'), json_extract([[each]].[[value]], '$[6]')
		FROM json_each({:spans}) AS [[each]]
	`).Bind(dbx.Params{
		"workspaceId": workspaceID, "pageId": pageID, "version": version, "spans": string(begun),
	}).Execute()
	return err
}

// setPageHistoryBlockText makes a block's text in the history from a version
// on the given runs.
func setPageHistoryBlockText(
	app core.App, workspaceID, pageID, blockID string, version int, runs []pageHistoryTextRun,
) error {
	text := pageHistoryTextRunsText(runs)
	rich, err := encodePageHistoryTextRuns(runs)
	if err != nil {
		return err
	}
	result, err := app.DB().NewQuery(`UPDATE {{leafen_page_history_text_spans}}
		SET [[plain_text]]={:text},[[rich_text]]={:rich} WHERE [[page_id]]={:pageId} AND [[block_id]]={:blockId}
		AND [[valid_through]] IS NULL AND [[valid_from]]={:version}`).Bind(dbx.Params{
		"text": text, "rich": rich, "pageId": pageID, "blockId": blockID, "version": version,
	}).Execute()
	if err != nil {
		return err
	}
	if updated, err := result.RowsAffected(); err != nil || updated > 0 {
		return err
	}
	if _, err := app.DB().NewQuery(`UPDATE {{leafen_page_history_text_spans}}
		SET [[valid_through]]={:through} WHERE [[page_id]]={:pageId}
		AND [[block_id]]={:blockId} AND [[valid_through]] IS NULL`).Bind(dbx.Params{
		"through": version - 1, "pageId": pageID, "blockId": blockID,
	}).Execute(); err != nil {
		return err
	}
	_, err = app.DB().Insert(pageHistoryTextSpansTable, dbx.Params{
		"workspace_id": workspaceID, "page_id": pageID, "block_id": blockID,
		"valid_from": version, "valid_through": nil, "plain_text": text, "rich_text": rich,
	}).Execute()
	return err
}

// settlePageHistoryTextSpans gives each block, at a version with a
// checkpoint, the text the checkpoint keeps where the history shows other
// text: typing writes none (ygo_persistence.go), and history that fell
// behind a page's text catches up. A block typed in since the checkpoint
// before takes it from its last typing's version, which is its last edit
// (page_block_last_edit.go) — the text it kept from there to the checkpoint.
// The checkpoint is the one documents has just taken, else the stored one.
func settlePageHistoryTextSpans(
	app core.App, workspaceID, pageID string, version int, documents *pageHistoryDocuments,
) error {
	blocksJSON, document, found, err := documents.checkpointAt(app, pageID, version, true)
	if err != nil || !found {
		return err
	}
	blocks := []pageHistoryBlockState{}
	if err := json.Unmarshal([]byte(blocksJSON), &blocks); err != nil {
		return err
	}
	shown := []struct {
		BlockID   string `db:"block_id"`
		From      int    `db:"valid_from"`
		PlainText string `db:"plain_text"`
		RichText  string `db:"rich_text"`
	}{}
	// The open spans from their own index: the planner took the history's
	// and read every span the page ever had (2026-11-18).
	if err := app.DB().NewQuery(`SELECT [[block_id]],[[valid_from]],[[plain_text]],[[rich_text]] FROM {{leafen_page_history_text_spans}}
		INDEXED BY [[idx_leafen_page_history_text_spans_open]]
		WHERE [[page_id]]={:pageId} AND [[valid_through]] IS NULL`).Bind(
		dbx.Params{"pageId": pageID},
	).All(&shown); err != nil {
		return err
	}
	texts := make(map[string][2]string, len(shown))
	from := make(map[string]int, len(shown))
	for _, span := range shown {
		texts[span.BlockID] = [2]string{span.PlainText, span.RichText}
		from[span.BlockID] = span.From
	}
	// The typing since the checkpoint before is read only once a block's
	// text differs: read at every checkpoint and restore, its events grew
	// with the page's history where no block needed them (2026-11-18).
	var typed map[string]int
	first := []pageHistoryFirstSpan{}
	for _, block := range blocks {
		runs := pageHistoryBlockTextRuns(document, block.ID)
		rich, err := encodePageHistoryTextRuns(runs)
		if err != nil {
			return err
		}
		text := pageHistoryTextRunsText(runs)
		if texts[block.ID] == [2]string{text, rich} {
			continue
		}
		if typed == nil {
			if typed, err = pageHistoryTypingSinceCheckpoint(app, pageID, version); err != nil {
				return err
			}
		}
		since := version
		if last, found := typed[block.ID]; found && last > from[block.ID] {
			since = last
		}
		if _, open := from[block.ID]; !open {
			first = append(first, pageHistoryFirstSpan{BlockID: block.ID, From: since, PlainText: text, RichText: rich})
			continue
		}
		if err := setPageHistoryBlockText(app, workspaceID, pageID, block.ID, since, runs); err != nil {
			return err
		}
	}
	return insertPageHistoryFirstSpans(app, workspaceID, pageID, first)
}

// pageHistoryFirstSpan is the text of a block the history held no text of
// yet, from a version on.
type pageHistoryFirstSpan struct {
	BlockID   string `json:"b"`
	From      int    `json:"f"`
	PlainText string `json:"p"`
	RichText  string `json:"r"`
}

// pageHistoryFirstSpansAtOnce is how many first spans one statement writes.
const pageHistoryFirstSpansAtOnce = 2000

// insertPageHistoryFirstSpans writes the first spans of blocks whose text the
// history holds none of, many in a statement: each block's span was written
// by three statements, two of them finding nothing to change, and a page of
// 30,000 lines written whole before its first checkpoint ran 90,000 at it,
// some 1.9 s holding the one write connection (2026-12-17).
func insertPageHistoryFirstSpans(app core.App, workspaceID, pageID string, spans []pageHistoryFirstSpan) error {
	for start := 0; start < len(spans); start += pageHistoryFirstSpansAtOnce {
		encoded, err := json.Marshal(spans[start:min(start+pageHistoryFirstSpansAtOnce, len(spans))])
		if err != nil {
			return err
		}
		if _, err := app.DB().NewQuery(`INSERT INTO {{` + pageHistoryTextSpansTable + `}}
			([[workspace_id]],[[page_id]],[[block_id]],[[valid_from]],[[valid_through]],[[plain_text]],[[rich_text]])
			SELECT {:workspaceId},{:pageId},json_extract([[value]],'$.b'),json_extract([[value]],'$.f'),NULL,json_extract([[value]],'$.p'),json_extract([[value]],'$.r')
			FROM json_each({:spans})`).Bind(dbx.Params{
			"workspaceId": workspaceID, "pageId": pageID, "spans": string(encoded),
		}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// pageHistoryTypingSinceCheckpoint is pageHistoryLastTyping after the
// checkpoint before a version through the version.
func pageHistoryTypingSinceCheckpoint(app core.App, pageID string, version int) (map[string]int, error) {
	var previous int
	if err := app.DB().NewQuery(`SELECT COALESCE(MAX([[version_cursor]]),-1) FROM {{leafen_page_history_checkpoints}}
		WHERE [[page_id]]={:pageId} AND [[version_cursor]]<{:version}`).Bind(
		dbx.Params{"pageId": pageID, "version": version},
	).Row(&previous); err != nil {
		return nil, err
	}
	return pageHistoryLastTyping(app, pageID, previous, version)
}

// pageHistoryLastTyping is, for each block typed in after one version
// through another, the version of its last typing.
func pageHistoryLastTyping(app core.App, pageID string, after, through int) (map[string]int, error) {
	events := []struct {
		Cursor  int    `db:"version_cursor"`
		Payload []byte `db:"payload"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[version_cursor]],[[payload]] FROM {{leafen_page_history_events}}
		WHERE [[page_id]]={:pageId} AND [[version_cursor]]>{:after} AND [[version_cursor]]<={:through}
			AND [[kind]]={:kind}
	`).Bind(dbx.Params{
		"pageId": pageID, "after": after, "through": through, "kind": pageHistoryEventCollaboration,
	}).All(&events); err != nil {
		return nil, err
	}
	typed := map[string]int{}
	for _, event := range events {
		envelope, err := pageHistoryEventPayload(event.Payload)
		if err != nil {
			return nil, err
		}
		for _, delta := range envelope.TextDeltas {
			typed[delta.BlockID] = max(typed[delta.BlockID], event.Cursor)
		}
	}
	return typed, nil
}
