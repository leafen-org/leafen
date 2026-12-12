package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A board's or a gallery's card "페이지 콘텐츠" reads only what it draws, by
// the row page read's "body" (readDatabaseRowPage): "first" its page's first
// block (loadDatabaseRowPageFirstBlock), the screen's "페이지 콘텐츠"; and
// "preview" its first blocks (loadDatabaseRowPagePreview), what the official
// view API's page_content draws from (notion_view_cover.go).
var databaseRowPageCardReads = map[string]func(core.App, string) ([]storedDatabaseRowPageBodyBlock, error){
	"first": loadDatabaseRowPageFirstBlock, "preview": loadDatabaseRowPagePreview,
}

// databaseRowPageBodyRead is the body a read of a window, or of a card's first
// block, names.
func databaseRowPageBodyRead(firstBlock bool) string {
	if firstBlock {
		return "first"
	}
	return ""
}

// What a card's page_content draws from: the first picture in its page's
// first eight
// blocks — inside a column or a callout too, never inside a shut toggle, a
// picture after eight blocks of any kind never — else its first lines
// (cardPreviewOfPage in the web app).
const (
	databaseRowPagePreviewBlocks = 8
	databaseRowPagePreviewDepth  = 3
	databaseRowPagePreviewMost   = 120
)

// loadDatabaseRowPagePreview reads a body's first blocks and what stands
// inside them, but not what a toggle keeps shut: parents before what they
// hold, each in its order.
func loadDatabaseRowPagePreview(app core.App, rowID string) ([]storedDatabaseRowPageBodyBlock, error) {
	blocks := []storedDatabaseRowPageBodyBlock{}
	err := app.DB().NewQuery(`
		WITH RECURSIVE [[tree]]([[id]], [[parent_id]], [[position]], [[type]], [[content]], [[depth]]) AS (
			SELECT * FROM (
				SELECT [[id]], [[parent_id]], [[position]], [[type]], [[content]], 0
				FROM {{leafen_blocks}}
				WHERE [[page_id]]={:rowId} AND [[parent_id]]=''
				ORDER BY [[position]], [[id]]
				LIMIT {:top}
			)
			UNION ALL
			SELECT [[inner]].[[id]], [[inner]].[[parent_id]], [[inner]].[[position]], [[inner]].[[type]],
				[[inner]].[[content]], [[tree]].[[depth]] + 1
			FROM [[tree]]
			JOIN {{leafen_blocks}} [[inner]] ON [[inner]].[[page_id]]={:rowId} AND [[inner]].[[parent_id]]=[[tree]].[[id]]
			WHERE [[tree]].[[depth]] < {:depth}
				AND [[tree]].[[type]] NOT IN ('toggle', 'toggle_heading_1', 'toggle_heading_2', 'toggle_heading_3', 'toggle_heading_4')
		)
		SELECT [[id]], [[parent_id]], [[position]], [[type]], [[content]], '' AS [[sort_key]]
		FROM [[tree]]
		ORDER BY [[depth]], [[parent_id]], [[position]], [[id]]
		LIMIT {:most}
	`).Bind(dbx.Params{
		"rowId": rowID, "top": databaseRowPagePreviewBlocks, "depth": databaseRowPagePreviewDepth,
		"most": databaseRowPagePreviewMost,
	}).All(&blocks)
	return blocks, err
}
