package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// loadLineAnchoredPageBlocks gives, for each of the pages that hangs on a
// line of its parent's body (a sub-page made from the line's "@" or "+",
// mention_anchored_pages.go), the line's block. A mention of the page in that
// line is the page living there, drawn with no link arrow, though any other
// mention of it — in another line, another page — keeps the arrow. Pages
// hanging on a table row's cells, a
// caption (loadFieldAnchoredPageSet) or a page's title have no line.
func loadLineAnchoredPageBlocks(app core.App, pageIDs []string) (map[string]string, error) {
	result := map[string]string{}
	if len(pageIDs) == 0 {
		return result, nil
	}
	if known, err := pageAnchorsKnown(app); err != nil || !known {
		return result, err
	}
	encoded, _ := json.Marshal(pageIDs)
	anchored := []struct {
		ID     string `db:"id"`
		Anchor string `db:"anchor_block_id"`
		Type   string `db:"type"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[page]].[[id]], [[page]].[[anchor_block_id]], [[block]].[[type]] FROM {{leafen_pages}} [[page]]
		JOIN {{leafen_blocks}} [[block]] ON [[block]].[[id]] = [[page]].[[anchor_block_id]]
			AND [[block]].[[page_id]] = [[page]].[[parent_id]]
		WHERE [[page]].[[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[page]].[[anchor_block_id]] != ''
	`).Bind(dbx.Params{"ids": string(encoded)}).All(&anchored); err != nil {
		return nil, err
	}
	for _, page := range anchored {
		if _, words := graphTextBlockTypes[page.Type]; words && page.Type != graphBlockTypeCode {
			result[page.ID] = page.Anchor
		}
	}
	return result, nil
}
