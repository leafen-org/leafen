package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A block of a kind the editor turns into no other (graphUnturnedBlockTypes:
// a synced block, a file's, a database's, a divider …) may hold what its
// words don't say, and what holds it is its kind: a synced block's copies on
// other pages show what stands in it, a file's block is the only place its
// file is shown, and a database stands on the page as its block. Turned into
// a line, the copies showed their original gone, on pages the person who
// turned it may never have seen, the file went from the page, and the
// database with its rows had no block to be opened from. Such a change sent
// to the page (POST /pages/{id}/content-graph/mutations, an editor's and an
// agent's) or with a move of the block is refused, saying what to do
// instead. One that loses nothing — a divider, an original no copy shows, a
// picture with none in it yet, a file's row turned into what shows the file
// — goes as asked, and so does one that puts a block back as it stood before
// (an undo of "/image" on a line). What the server writes itself — a page's
// copy, an import, a version brought back, a synced block let go — comes as
// new blocks or as the page stood, and isn't asked.

// graphBlockTurn is a block written as another kind than it stands as.
type graphBlockTurn struct {
	index int
	block graphBlock
	// What stands: whose it is, its kind and its content.
	owner, kind, held string
}

// refuseBlockTurnsThatLose refuses the first of the operations that turns a
// block of the page into a kind that loses what the block holds.
func refuseBlockTurnsThatLose(app core.App, pageID string, operations []graphOperation) error {
	turns, err := graphBlockTurns(app, pageID, operations)
	if err != nil {
		return err
	}
	for _, turn := range turns {
		loses, instead, err := turn.loses(app, pageID)
		if err != nil {
			return err
		}
		if loses != "" {
			return graphRefused(errorCodeGraphBlockKindKept, "This block can't turn into another kind.",
				"operations[%d].block %q is a block of type %s and %s, which type %s wouldn't keep: %s",
				turn.index, turn.block.ID, turn.kind, loses, turn.block.Type, instead)
		}
	}
	return nil
}

// graphBlockTurns is the page's blocks the operations write as another kind,
// of those kinds that turn into none and pages, whose block may be a
// database's.
func graphBlockTurns(app core.App, pageID string, operations []graphOperation) ([]graphBlockTurn, error) {
	written, ids := map[string]graphBlockTurn{}, []string{}
	for index, operation := range operations {
		if operation.Kind != graphOperationKindUpsertBlock || operation.Block == nil {
			continue
		}
		block := *operation.Block
		block.ID, block.Type = strings.TrimSpace(block.ID), strings.TrimSpace(block.Type)
		written[block.ID] = graphBlockTurn{index: index, block: block}
		ids = append(ids, block.ID)
	}
	if len(ids) == 0 {
		return nil, nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	standing := []struct {
		ID      string `db:"id"`
		Owner   string `db:"owner"`
		Type    string `db:"type"`
		Content string `db:"content"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[owner]], [[type]], [[content]] FROM {{leafen_blocks}}
		WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND +[[page_id]] = {:page}
			AND +[[type]] NOT IN (` + graphTextBlockTypesSQL + `)
	`).Bind(dbx.Params{"ids": string(encoded), "page": pageID}).All(&standing); err != nil {
		return nil, err
	}
	turns := []graphBlockTurn{}
	for _, stood := range standing {
		turn := written[stood.ID]
		_, kept := graphUnturnedBlockTypes[stood.Type]
		if turn.block.Type == stood.Type || !kept && stood.Type != graphBlockTypeChildPage {
			continue
		}
		turn.owner, turn.kind, turn.held = stood.Owner, stood.Type, stood.Content
		turns = append(turns, turn)
	}
	slices.SortFunc(turns, func(a, b graphBlockTurn) int { return a.index - b.index })
	return turns, nil
}

// graphTextBlockTypesSQL lists the kinds of lines, whose words say all they
// hold, as a query names them.
var graphTextBlockTypesSQL = func() string {
	names := make([]string, 0, len(graphTextBlockTypes))
	for name := range graphTextBlockTypes {
		names = append(names, "'"+name+"'")
	}
	slices.Sort(names)
	return strings.Join(names, ", ")
}()

// loses says what the block holds that its new kind wouldn't, and what to do
// instead; "" when it loses nothing.
func (turn graphBlockTurn) loses(app core.App, pageID string) (what, instead string, err error) {
	held := map[string]any{}
	_ = json.Unmarshal([]byte(turn.held), &held)
	const beside = "put a new block after it with what it should read, and delete this one if it should go"
	switch {
	case turn.kind == graphBlockTypeSyncedBlock:
		// The original's own ID is what its copies name.
		if original, _ := held["syncedBlockId"].(string); strings.TrimSpace(original) != "" {
			return "", "", nil
		}
		copied, err := syncedOriginalHasCopies(app, turn.owner, turn.block.ID)
		if err != nil || !copied {
			return "", "", err
		}
		return "synced copies on this or other pages show what is in it",
			"change the kind of the blocks inside it, which every copy then shows, or " + beside, nil
	case turn.holdsFile(held):
		if turn.writesFile() {
			return "", "", nil
		}
		if back, err := turn.standsAsBefore(app, pageID); err != nil || back {
			return "", "", err
		}
		return "shows an uploaded file", beside, nil
	case turn.kind == graphBlockTypeInlineDatabase || turn.kind == graphBlockTypeChildDatabase:
		stands, err := graphBlockHoldsDatabase(app, turn.owner, pageID, turn.block.ID)
		if err != nil || !stands && turn.kind == graphBlockTypeInlineDatabase {
			return "", "", err
		}
		return "holds a database with its views and rows", beside, nil
	case turn.kind == graphBlockTypeChildPage && turn.block.RestorePageConversion:
		// A page's block turns back into its line with what the page holds;
		// a database page's has rows, which no line holds.
		page, err := graphPageIsDatabase(app, turn.block.ID)
		if err != nil || !page {
			return "", "", err
		}
		if back, err := turn.standsAsBefore(app, pageID); err != nil || back {
			return "", "", err
		}
		return "is a full-page database with its views and rows", beside, nil
	}
	return "", "", nil
}

// holdsFile tells a block that shows an uploaded file, the only place on the
// page that does.
func (turn graphBlockTurn) holdsFile(held map[string]any) bool {
	_, shows := graphManagedFileBlockTypes[turn.kind]
	file, _ := held["fileId"].(string)
	return shows && strings.TrimSpace(file) != ""
}

// writesFile tells a block whose new kind shows a file too, as a picture's
// row and a file's picture do.
func (turn graphBlockTurn) writesFile() bool {
	_, shows := graphManagedFileBlockTypes[turn.block.Type]
	return shows
}

// standsAsBefore tells a change that puts the block back as a kind the page's
// history has it as — an undo of what made a line the block it is, whose line
// held no file: one that writes the file on into a kind that shows none, or
// goes back to such a turn, isn't one.
func (turn graphBlockTurn) standsAsBefore(app core.App, pageID string) (bool, error) {
	written := map[string]any{}
	_ = json.Unmarshal(turn.block.Content, &written)
	if file, _ := written["fileId"].(string); strings.TrimSpace(file) != "" {
		return false, nil
	}
	found := 0
	err := app.DB().NewQuery(fmt.Sprintf(`
		SELECT EXISTS (SELECT 1 FROM {{%s}}
			WHERE [[page_id]] = {:page} AND [[block_id]] = {:block} AND [[type]] = {:type}
				AND COALESCE(json_extract([[content]], '$.fileId'), '') = '')
	`, pageHistoryBlockSpansTable)).Bind(dbx.Params{"page": pageID, "block": turn.block.ID, "type": turn.block.Type}).Row(&found)
	return found == 1, err
}

// syncedOriginalHasCopies tells whether any synced block, on whatever page of
// the content's owner, shows this original.
func syncedOriginalHasCopies(app core.App, owner, originalID string) (bool, error) {
	found := 0
	err := app.DB().NewQuery(`
		SELECT EXISTS (SELECT 1 FROM {{leafen_blocks}}
			WHERE [[owner]] = {:owner} AND [[type]] = 'synced_block' AND ` + syncedBlockOriginalSQL + ` = {:original})
	`).Bind(dbx.Params{"owner": owner, "original": originalID}).Row(&found)
	return found == 1, err
}

// graphBlockHoldsDatabase tells whether a database, its own or a linked
// view's, stands on the page as this block.
func graphBlockHoldsDatabase(app core.App, owner, pageID, blockID string) (bool, error) {
	found := 0
	err := app.DB().NewQuery(`
		SELECT EXISTS (SELECT 1 FROM {{leafen_database_containers}}
			WHERE [[owner]] = {:owner} AND [[page_id]] = {:page} AND [[block_id]] = {:block})
	`).Bind(dbx.Params{"owner": owner, "page": pageID, "block": blockID}).Row(&found)
	return found == 1, err
}

// graphPageIsDatabase tells whether a page is a full-page database.
func graphPageIsDatabase(app core.App, pageID string) (bool, error) {
	found := 0
	err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_pages}} WHERE [[id]] = {:id} AND [[kind]] = 'database')`).
		Bind(dbx.Params{"id": pageID}).Row(&found)
	return found == 1, err
}
