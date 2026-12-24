package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// Blocks moved into a full-page database become its rows:
// a line becomes a page where it stands, its words the title; another block
// goes into a new untitled page made around it there; a page's block takes
// its page; and each page then goes into the database as its row
// (convertPageToDatabaseRow). A move to the database's page naming its data
// source (`dataSourceId`) does all of it as one job: the change that makes
// the pages where the blocks stand rides with it (`departureChange`, as the
// editor draws it at the press), and the job makes each page and puts it in
// as the move lands (arriveBlockMove), every block's in turn, before it is
// answered done — leaving the page, reloading or closing the tab cannot cut
// it. Before, the editor sent the lines made pages as a change of its own and
// then each page's move into the database: the tab closed 0.1 s after the
// database was chosen left the line a sub-page where it stood, three of three
// (2026-11-30, NAS-class server).

// blockMoveRows is a move into a database's rows: the data source, the
// checkbox a to-do's check goes in when the database has none, and each
// block in its order with what it goes in as.
type blockMoveRows struct {
	DataSourceID      string         `json:"dataSourceId"`
	CheckedPropertyID string         `json:"checkedPropertyId,omitempty"`
	Blocks            []blockMoveRow `json:"blocks"`
	// Back takes the rows back out of the database (block_move_rows_back.go).
	Back bool `json:"back,omitzero"`
}

// blockMoveRow is one block going in: the page it goes as — its own, or
// the one made around it — the change that makes that page where it stands
// (none for a page's block), the block as it stood, which a refusal turns
// that page back into, and a to-do's check.
type blockMoveRow struct {
	BlockID string           `json:"blockId"`
	PageID  string           `json:"pageId"`
	Made    []graphOperation `json:"made,omitempty"`
	Was     *graphBlock      `json:"was,omitempty"`
	Checked *bool            `json:"checked,omitempty"`
}

// blockMoveRowsLanding reads a move into a database's rows: its blocks, and
// for each what its departure change makes of it — a line its own page
// (an upsert of it as a page), or a block a page made around it (that page's
// upsert and the block's move into it) — once at most.
func blockMoveRowsLanding(input blockMoveInput, sourcePageID, blockID string) (blockMoveLanding, error) {
	landing := blockMoveLanding{blockID: blockID, rows: &blockMoveRows{DataSourceID: input.DataSourceID, CheckedPropertyID: input.CheckedPropertyID}}
	ids := append([]string{blockID}, input.FollowingBlockIDs...)
	if operation, ok := normalizeBlockMoveOperation(input.Operation); !ok || operation != blockMoveOperationMove || input.ArrivalChange != "" {
		return landing, blockMoveRefused("%s", firstNonempty(blockMoveOperationProblem(input), "arrivalChange doesn't go with dataSourceId: the blocks go in as the database's rows"))
	}
	operations := []graphOperation{}
	if input.DepartureChange != "" && (json.Unmarshal([]byte(input.DepartureChange), &operations) != nil || len(operations) > 2*len(ids)) {
		return landing, blockMoveRefused("%s", blockMoveRowsShape)
	}
	rows := map[string]*blockMoveRow{}
	for _, id := range ids {
		landing.rows.Blocks = append(landing.rows.Blocks, blockMoveRow{BlockID: id, PageID: id})
	}
	for index := range landing.rows.Blocks {
		rows[landing.rows.Blocks[index].BlockID] = &landing.rows.Blocks[index]
	}
	pages := map[string]graphOperation{}
	for _, operation := range operations {
		switch {
		case operation.Kind == graphOperationKindUpsertBlock && operation.Block != nil && operation.Block.Type == graphBlockTypeChildPage:
			operation.Block.ID = nativeIDWithDashes(operation.Block.ID)
			// A page of its own, not a link to another (prepareChildPageBlocks).
			content := map[string]any{}
			_ = json.Unmarshal(operation.Block.Content, &content)
			if target, _ := content["childPageId"].(string); target != "" && nativeIDWithDashes(target) != operation.Block.ID {
				return landing, blockMoveRefused("%s", blockMoveRowsShape)
			}
			if row := rows[operation.Block.ID]; row != nil && len(row.Made) == 0 {
				row.Made = []graphOperation{operation}
			} else if _, named := pages[operation.Block.ID]; row != nil || named || operation.Block.ID == "" {
				return landing, blockMoveRefused("%s", blockMoveRowsShape)
			} else {
				pages[operation.Block.ID] = operation
			}
		case operation.Kind == graphOperationKindMoveBlock && operation.Move != nil && operation.Move.ParentID != nil:
			row, page := rows[nativeIDWithDashes(operation.Move.BlockID)], nativeIDWithDashes(*operation.Move.ParentID)
			made, named := pages[page]
			if row == nil || !named || len(row.Made) > 0 {
				return landing, blockMoveRefused("%s", blockMoveRowsShape)
			}
			delete(pages, page)
			row.PageID, row.Made = page, []graphOperation{made, operation}
		default:
			return landing, blockMoveRefused("%s", blockMoveRowsShape)
		}
	}
	if len(pages) > 0 {
		return landing, blockMoveRefused("%s", blockMoveRowsShape)
	}
	return landing, nil
}

// admit checks a move into a database's rows as it is admitted, and keeps
// it with the move: a data source of the database's own that takes rows, and
// each block as it stands now — a line made a page none already, a page's
// block one that may go in as a page moved into it may
// (checkPageToDatabaseRow), its check read off a to-do.
func (rows *blockMoveRows) admit(app core.App, actorID, sourcePageID, destinationPageID string, payload map[string]any) error {
	if err := pageIntoDatabaseSourceRefused(app, rows.DataSourceID, destinationPageID); err != nil {
		return err
	}
	// A line, or a block a page is made around, leaves its page as blocks moved
	// to another page do (refuseBlocksLeavingPage): with the full access to the
	// page it leaves, in its place or another, but into a database on that page
	// or inside it, or back by the mover's own move. Its page then goes in by
	// that (MadeFromBlock); a page's block goes in as its page's own move does.
	made := []string{}
	for _, row := range rows.Blocks {
		if len(row.Made) > 0 {
			made = append(made, row.BlockID)
		}
	}
	if err := refuseBlocksLeavingPage(app, actorID, made, sourcePageID, destinationPageID, blockMoveOperationMove); err != nil {
		return err
	}
	turned := []graphOperation{}
	for _, row := range rows.Blocks {
		turned = append(turned, row.Made...)
	}
	if err := refuseMoveTurnsThatLose(app, sourcePageID, turned); err != nil {
		return err
	}
	for index := range rows.Blocks {
		row := &rows.Blocks[index]
		stored := struct {
			Type    string `db:"type"`
			Content string `db:"content"`
		}{}
		if err := app.DB().NewQuery(`SELECT [[type]],[[content]] FROM {{leafen_blocks}} WHERE [[id]]={:id} AND [[page_id]]={:pageId}`).
			Bind(dbx.Params{"id": row.BlockID, "pageId": sourcePageID}).One(&stored); err != nil {
			return refusedUnlessStorage(errBlockMoveNotFound, err)
		}
		content := map[string]any{}
		_ = json.Unmarshal([]byte(stored.Content), &content)
		page := isChildPageBlock(row.BlockID, structuralBlockMetadata{Type: stored.Type, Content: content})
		if checked, ok := content["checked"].(bool); ok && stored.Type == "to_do" {
			row.Checked = &checked
		}
		switch {
		case page && len(row.Made) > 0, !page && len(row.Made) == 0:
			return blockMoveRefused("%s; a page's own block goes in without one", blockMoveRowsShape)
		case len(row.Made) == 1:
			row.Was = &graphBlock{ID: row.BlockID, Type: stored.Type, Content: json.RawMessage(stored.Content)}
		case page:
			if err := blockMoveRowPageMayGoIn(app, actorID, row.BlockID, destinationPageID, rows.DataSourceID); err != nil {
				return err
			}
		}
	}
	payload["rows"] = rows
	return nil
}

// blockMoveRowPageMayGoIn checks a page's block's page into a database at a
// move's press, as the page's own move into it is checked, by the pages as
// they stand.
func blockMoveRowPageMayGoIn(app core.App, actorID, pageID, containerPageID, dataSourceID string) error {
	scope, err := blockMovePagesAsTheyStand(app, actorID, pageID, containerPageID)
	if err != nil {
		return err
	}
	container, err := authorizePageBody(scope, actorID, containerPageID, permissionWorkspaceWrite)
	if err != nil {
		return err
	}
	page, err := authorizePage(scope, actorID, pageID, permissionWorkspaceWrite)
	if err != nil {
		return err
	}
	return checkPageToDatabaseRow(scope, pageToDatabaseRowRequest{
		PrincipalID: actorID, PageID: pageID, DataSourceID: dataSourceID, ContainerPageID: containerPageID, Lock: pageLockEnforced,
	}, page, container)
}

// refusedWithReason says whether a failure is a refusal that says its own
// reason (refusedFor), as a page's move into a database is refused.
func refusedWithReason(err error) bool {
	var refusal *refusedForReason
	return errors.As(err, &refusal)
}

// landBlockMoveRowsNext ends the turn of a move into a database's rows that
// begins: its blocks go in as it lands, every one in its turn, while it lets
// its pages go (arriveBlockMove), as each page's move into a database leaves
// them; moves asked after it on those pages wait for it till it is done.
func landBlockMoveRowsNext(app core.App, job storedBlockMoveJob) error {
	now := time.Now().UTC().UnixMilli()
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_block_move_jobs}}
		SET [[phase]]='completed',[[revision]]=[[revision]]+1,[[updated_at]]={:updatedAt},[[completed_at]]={:updatedAt}
		WHERE [[job_id]]={:jobId} AND [[phase]]='discovering'
	`).Bind(dbx.Params{"updatedAt": now, "jobId": job.ID}).Execute(); err != nil {
		return err
	}
	return beginBlockMoveLanding(app, job)
}

// landBlockMoveRows puts a move's blocks into the database, each in its
// turn from the one it got to (rowsDone), a few together
// (block_move_rows_together.go); whether it waits, with a page made from a
// line still taking in the blocks inside that line, and goes on with the
// move's next turn.
func (p *pocketBaseYgoPersistence) landBlockMoveRows(ctx context.Context, job storedBlockMoveJob, placement blockMovePlacement) (bool, error) {
	blocks := placement.Rows.Blocks
	for start := placement.RowsDone; start < len(blocks); {
		end := min(start+blockMoveRowsTogether, len(blocks))
		together, err := p.makeBlockMoveRowLines(ctx, job, blocks[start:end])
		if err != nil {
			return false, err
		}
		for index := start; index < end; index++ {
			_, made := together[blocks[index].BlockID]
			waits, refused, err := p.landBlockMoveRow(ctx, job, *placement.Rows, blocks[index], made)
			switch {
			case err != nil:
				return false, err
			case waits && index > start: // it goes on from this one
				return true, noteBlockMoveRowsDone(p.app, job.ID, index)
			case waits:
				return true, nil
			case refused: // its page turned back, it isn't tried again
				if err := noteBlockMoveRowsDone(p.app, job.ID, index+1); err != nil {
					return false, err
				}
			}
		}
		if err := noteBlockMoveRowsDone(p.app, job.ID, end); err != nil {
			return false, err
		}
		start = end
	}
	return false, nil
}

// landBlockMoveRow makes a block's page where it stands, as the person who
// moved it, if it is to be made — unless `made` with the lines going in with
// it (makeBlockMoveRowLines) — and the block still stands so, then puts the
// page into the database as its row: a page made from a line or around a
// block before the database's first row, a page's own after its last. A line
// with blocks inside it takes them into its page first, by a move of their
// own (moveChildPageBlockChildren), which this one waits for; moves after
// this one on its pages don't wait for it meanwhile (blockMoveWaitsItsTurn).
// The database refusing it — it changed meanwhile — the page made for it
// turns back into the block as it stood, and the block stays (`refused`); a
// storage failure is tried again with the move's next turn.
func (p *pocketBaseYgoPersistence) landBlockMoveRow(
	ctx context.Context, job storedBlockMoveJob, rows blockMoveRows, row blockMoveRow, made bool,
) (waits, refused bool, err error) {
	if len(row.Made) > 0 && !made {
		if err := p.applyBlockMoveLandingChange(ctx, job, job.SourcePageID, "row:"+row.BlockID,
			func(_ core.App, doc *crdt.Doc) ([]graphOperation, error) { return blockMoveRowMadeStanding(doc, row) }); err != nil {
			return false, true, p.blockMoveRowRefused(ctx, job, row, err)
		}
	}
	if _, err := p.app.FindRecordById(pagesCollection, row.PageID); err != nil {
		return false, false, refusedUnlessStorage(nil, err)
	}
	if filling, err := blockMovePageFenceActive(p.app, row.PageID); err != nil || filling {
		return filling, false, err
	}
	digest := sha256.Sum256([]byte("block-move-row\x00" + job.ID + "\x00" + row.BlockID + "\x00" + rows.DataSourceID))
	_, err = p.movePageIntoDatabase(ctx, pageToDatabaseRowRequest{
		PrincipalID: job.ActorID, PageID: row.PageID, DataSourceID: rows.DataSourceID, ContainerPageID: job.DestinationPageID,
		MutationID:  databaseRowPageActionIdentity("from-page", job.ActorID, row.PageID, "block-move:"+job.ID),
		RequestHash: hex.EncodeToString(digest[:]), First: len(row.Made) > 0, MadeFromBlock: len(row.Made) > 0, Checked: row.Checked,
		CheckedPropertyID: rows.CheckedPropertyID, Lock: pageLockEnforced,
	})
	if err != nil {
		return false, true, p.blockMoveRowRefused(ctx, job, row, err)
	}
	return false, false, nil
}

// blockMoveRowRefused answers a block's way in refused: a storage failure is
// tried again; otherwise a page made for it here turns back into the block
// as it stood, and the move goes on without it.
func (p *pocketBaseYgoPersistence) blockMoveRowRefused(ctx context.Context, job storedBlockMoveJob, row blockMoveRow, err error) error {
	if storageFailure(err) || ctx.Err() != nil {
		return err
	}
	p.app.Logger().Warn("leafen block move row not made", "job", job.ID, "block", row.BlockID, "error", err)
	if len(row.Made) == 0 {
		return nil
	}
	back := p.turnBlockMoveRowBack(ctx, job, row)
	if back != nil && (storageFailure(back) || ctx.Err() != nil) {
		return back
	}
	return nil
}

// turnBlockMoveRowBack turns the page made of a block going in back into the
// block as it stood, while it is still that page.
func (p *pocketBaseYgoPersistence) turnBlockMoveRowBack(ctx context.Context, job storedBlockMoveJob, row blockMoveRow) error {
	if len(row.Made) == 0 {
		return nil
	}
	return p.applyBlockMoveLandingChange(ctx, job, job.SourcePageID, "row-back:"+row.BlockID,
		func(_ core.App, doc *crdt.Doc) ([]graphOperation, error) { return blockMoveRowBackStanding(doc, row) })
}

// blockMoveRowMadeStanding is what of the change making a block's page where
// it stands the page still takes: a line made a page while it is a line
// there, where it stands now; a page made around a block while the block is
// there and the page isn't, just before it among the blocks beside it now.
func blockMoveRowMadeStanding(doc *crdt.Doc, row blockMoveRow) ([]graphOperation, error) {
	view := newStructuralMetadataView(doc)
	block, there, err := view.get(row.BlockID)
	if err != nil || !there || isChildPageBlock(row.BlockID, block) {
		return nil, err
	}
	var parentID *string
	if block.ParentID != "" {
		parent := block.ParentID
		parentID = &parent
	}
	page := *row.Made[0].Block
	page.ParentID, page.AfterID = parentID, nil
	if len(row.Made) == 1 {
		return []graphOperation{{Kind: graphOperationKindUpsertBlock, Block: &page}}, nil
	}
	if _, made, err := view.get(row.PageID); err != nil || made {
		return nil, err
	}
	order, err := structuralOrder(doc, block.ParentID)
	if err != nil {
		return nil, err
	}
	// Just before the block: after the one before it, or first ("a0", content_graph_position_place.go).
	page.Position = "a0"
	if index := slices.Index(order, row.BlockID); index > 0 {
		before := order[index-1]
		page.AfterID, page.Position = &before, ""
	}
	return []graphOperation{
		{Kind: graphOperationKindUpsertBlock, Block: &page},
		{Kind: graphOperationKindMoveBlock, Move: &graphBlockMove{BlockID: row.BlockID, ParentID: &page.ID}},
	}, nil
}

// blockMoveRowBackStanding is the change that turns a block's page made here
// back into what stood: a line made a page its line again where it stands,
// the page's blocks inside it and the page in the trash
// (restorePageConversion); a block a page was made around out of it, where
// that page stands, and the page gone.
func blockMoveRowBackStanding(doc *crdt.Doc, row blockMoveRow) ([]graphOperation, error) {
	view := newStructuralMetadataView(doc)
	page, there, err := view.get(row.PageID)
	if err != nil || !there || !isChildPageBlock(row.PageID, page) {
		return nil, err
	}
	var parentID *string
	if page.ParentID != "" {
		parent := page.ParentID
		parentID = &parent
	}
	if row.Was != nil {
		line := *row.Was
		line.ParentID, line.RestorePageConversion = parentID, true
		return []graphOperation{{Kind: graphOperationKindUpsertBlock, Block: &line}}, nil
	}
	if block, inside, err := view.get(row.BlockID); err != nil || !inside || block.ParentID != row.PageID {
		return nil, err
	}
	after := row.PageID
	return []graphOperation{
		{Kind: graphOperationKindMoveBlock, Move: &graphBlockMove{BlockID: row.BlockID, ParentID: parentID, AfterID: &after}},
		{Kind: graphOperationKindDeleteBlock, Deletion: &graphBlockDelete{BlockID: row.PageID}},
	}, nil
}

// rescheduleBlockMoveAfter looks at a move again after `wait`.
func rescheduleBlockMoveAfter(app core.App, job storedBlockMoveJob, wait time.Duration) error {
	next := time.Now().Add(wait).UTC().UnixMilli()
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_jobs}} SET [[not_before]]=MAX([[not_before]],{:notBefore}),[[updated]]={:updated}
		WHERE [[id]]={:jobId} AND [[status]]='queued'
	`).Bind(dbx.Params{"notBefore": next, "updated": time.Now().UTC().UnixMilli(), "jobId": job.ID}).Execute()
	return err
}

// blockMoveLeavingChecks is how many of a move's blocks leave their page as
// blocks moved to another page do (refuseBlockLeavingPage): none going into
// a database's rows, whose admission asks it of the blocks made pages there
// and a page's block as its page's move into it (blockMoveRows.admit).
func blockMoveLeavingChecks(input blockMoveInput) int {
	if input.DataSourceID != "" {
		return 0
	}
	return 1 + len(input.FollowingBlockIDs)
}
