package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/google/uuid"
	"github.com/reearth/ygo/crdt"
)

// A window open since before its page's rows went in tables
// (content_graph_loose_table_rows_mend.go) holds them bare, and one an
// earlier version left open makes them so still: blocks chosen there by
// Escape over a table, cut and pasted, come as rows of no table. Refused,
// what they hold was gone, cut from the page and never put back; taken as
// they came, they stood outside a table again. So what a window sends is read
// over the tables first:
//
//   - a row that is in a table stays there, where it is, with the words, the
//     color and the cells the change gives it;
//   - a block put after such a row goes after its table;
//   - a row that isn't on the page goes in the table of the row it follows, a
//     deleted one that comes back first in the one standing where it stood,
//     and any other in a table of its own, named by the row so that the same
//     change sent again makes no other;
//   - a table whose last row the window deletes goes with it, where the
//     window knew of no table and left nothing.
//
// A row it adds to a table has a cell for each column too, one added elsewhere
// meanwhile included (readNewRowOfTable). What the public API or an agent
// sends is refused as it came, and so is a window's move of a row out of a
// table it knew.

type looseTableRowsSent struct {
	app      core.App
	pageID   string
	doc      *crdt.Doc
	metadata *structuralMetadataView
	// asked is the change as it came, at the operation being read, and sent
	// as it is to be made; changed that the two differ.
	asked   []graphOperation
	at      int
	sent    []graphOperation
	changed bool
	// placed are the change's blocks so far, by where they go; made the tables
	// put round rows, by where they stand, and widths how wide the change
	// leaves a table; gone the blocks it deletes, deleted those in their order.
	placed  map[string]structuralBlockMetadata
	made    map[[2]string]string
	widths  map[string]int
	gone    map[string]bool
	deleted []string
	// orders are the blocks under those asked for, as the page has them.
	orders map[string][]string
}

// readLooseTableRowsSent gives a window's change with the rows it puts
// outside a table in one, and whether any was.
func readLooseTableRowsSent(app core.App, doc *crdt.Doc, pageID string, asked []graphOperation) ([]graphOperation, bool, error) {
	r := &looseTableRowsSent{
		app: app, pageID: pageID, doc: doc, metadata: newStructuralMetadataView(doc), asked: asked, sent: make([]graphOperation, 0, len(asked)+1),
		placed: map[string]structuralBlockMetadata{}, made: map[[2]string]string{}, widths: map[string]int{}, gone: map[string]bool{},
		orders: map[string][]string{},
	}
	for index, operation := range asked {
		r.at = index
		if err := r.read(operation); err != nil {
			return nil, false, err
		}
	}
	if err := r.takeEmptiedTables(); err != nil {
		return nil, false, err
	}
	if !r.changed {
		return asked, false, nil
	}
	return r.sent, true, nil
}

func (r *looseTableRowsSent) read(operation graphOperation) error {
	blockID, kind, parentID, afterID := "", "", "", (*string)(nil)
	switch operation.Kind {
	case graphOperationKindUpsertBlock:
		blockID, kind, parentID, afterID = operation.Block.ID, operation.Block.Type, graphOptionalID(operation.Block.ParentID), operation.Block.AfterID
	case graphOperationKindMoveBlock:
		blockID, parentID, afterID = operation.Move.BlockID, graphOptionalID(operation.Move.ParentID), operation.Move.AfterID
		moved, _, err := r.block(blockID)
		if err != nil {
			return err
		}
		kind = moved.Type
	case graphOperationKindDeleteBlock:
		r.gone[operation.Deletion.BlockID] = true
		r.deleted = append(r.deleted, operation.Deletion.BlockID)
		r.sent = append(r.sent, operation)
		return nil
	default:
		r.sent = append(r.sent, operation)
		return nil
	}
	if kind == graphBlockTypeTableRow {
		if done, err := r.readRow(operation, blockID, parentID, afterID); err != nil || done {
			return err
		}
	} else if tableID, err := r.tableNow(afterID, parentID); err != nil {
		return err
	} else if tableID != "" {
		r.changed = true
		operation = placedAfter(operation, parentID, &tableID)
	}
	r.place(blockID, parentID, kind)
	r.sent = append(r.sent, operation)
	return nil
}

// readRow puts a row sent outside a table in one, and tells whether it did:
// false leaves it to be made, or refused, as it came.
func (r *looseTableRowsSent) readRow(operation graphOperation, rowID, parentID string, afterID *string) (bool, error) {
	row, stands, err := r.block(rowID)
	if err != nil {
		return false, err
	}
	if holder, held, err := r.block(parentID); err != nil || held && holder.Type == graphBlockTypeTable {
		if err != nil || stands || operation.Block == nil {
			return false, err
		}
		return r.readNewRowOfTable(operation, rowID, parentID, afterID)
	}
	if !stands {
		return operation.Kind == graphOperationKindUpsertBlock, r.readNewRow(operation, rowID, parentID, afterID)
	}
	holder, held, err := r.block(row.ParentID)
	if err != nil || !held || holder.Type != graphBlockTypeTable {
		return false, err // one still outside a table goes on there
	}
	edited := operation.Block != nil && len(operation.Block.BaseContent) > 0
	if !edited {
		if bare, err := r.sentBare(rowID, parentID, row.ParentID); err != nil || !bare {
			return false, err
		}
	}
	// Its place is the one it has, but for one among the table's rows.
	r.changed = true
	var after *string
	if afterID != nil && *afterID != rowID {
		if before, there, err := r.block(*afterID); err != nil {
			return false, err
		} else if there && before.ParentID == row.ParentID {
			after = afterID
		}
	}
	if operation.Block == nil && after == nil {
		return true, nil
	}
	if edited {
		if operation, err = r.withCellsJoined(operation, row.ParentID, row.Content); err != nil {
			return false, err
		}
	}
	return true, r.putRow(operation, rowID, row.ParentID, after, false)
}

// readNewRow puts a row that isn't on the page in the table of the row it
// follows, or first in the one standing where it stood, or in one of its own.
func (r *looseTableRowsSent) readNewRow(operation graphOperation, rowID, parentID string, afterID *string) error {
	if operation.Kind != graphOperationKindUpsertBlock {
		return nil
	}
	r.changed = true
	cells, first := len(tableRowCells(operation.Block.Content)), false
	tableID, err := r.tableNow(afterID, parentID)
	if err != nil {
		return err
	}
	if tableID == "" {
		if tableID, err = r.tableAfter(rowID, parentID, afterID); err != nil {
			return err
		}
		first = tableID != ""
	}
	if tableID != "" {
		width, err := r.width(tableID)
		if err != nil {
			return err
		}
		switch {
		case cells <= width && first:
			return r.putRow(operation, rowID, tableID, nil, true)
		case cells <= width:
			return r.putRow(operation, rowID, tableID, afterID, false)
		case !first:
			afterID = &tableID
		}
	}
	tableID = tableOfRowsSent(rowID)
	if _, taken, err := r.block(tableID); err != nil {
		return err
	} else if taken {
		tableID = uuid.NewString()
	}
	width := r.widthOfRun()
	content, err := json.Marshal(graphTableBlockContent{TableWidth: width})
	if err != nil {
		return err
	}
	table := graphOperation{Kind: graphOperationKindUpsertBlock, Block: &graphBlock{
		ID: tableID, Position: operation.Block.Position, Type: graphBlockTypeTable, Content: content,
	}}
	if afterID == nil {
		table.Block.Position = graphFirstPosition
	}
	r.place(tableID, parentID, graphBlockTypeTable)
	r.widths[tableID], r.made[[2]string{parentID, graphOptionalID(afterID)}] = width, tableID
	r.sent = append(r.sent, placedAfter(table, parentID, afterID))
	return r.putRow(operation, rowID, tableID, nil, true)
}

// tableOfRowsSent is the ID of the table put round rows sent bare, by the
// first of them; its end says that it is one (madeForRowsSent).
func tableOfRowsSent(rowID string) string {
	id := uuid.NewSHA1(uuid.NameSpaceOID, []byte("leafen:table-of-rows:v1\x00"+rowID))
	copy(id[10:], tableOfRowsSentEnd(id))
	return id.String()
}

func madeForRowsSent(tableID string) bool {
	id, err := uuid.Parse(tableID)
	return err == nil && bytes.Equal(id[10:], tableOfRowsSentEnd(id))
}

func tableOfRowsSentEnd(id uuid.UUID) []byte {
	sum := sha256.Sum256(append([]byte("leafen:table-of-rows:v1\x00"), id[:10]...))
	return sum[:6]
}

// sentBare tells whether a window may hold the row of a table where the
// change puts it, outside one: the table was put round rows sent so, or the
// page's history has the row there.
func (r *looseTableRowsSent) sentBare(rowID, parentID, tableID string) (bool, error) {
	if madeForRowsSent(tableID) {
		table, _, err := r.block(tableID)
		return table.ParentID == parentID, err
	}
	return tableRowStoodLoose(r.app, r.pageID, graphTableValidationBlock{ID: rowID, ParentID: parentID, Type: graphBlockTypeTableRow})
}

// graphFirstPosition is the position that puts a new block first.
const graphFirstPosition = "a0"

// putRow writes the row's operation in its table, with a cell for each column.
func (r *looseTableRowsSent) putRow(operation graphOperation, rowID, tableID string, afterID *string, first bool) error {
	operation = placedAfter(operation, tableID, afterID)
	if block := operation.Block; block != nil {
		if first {
			block.Position = graphFirstPosition
		}
		if len(block.BaseContent) == 0 {
			width, err := r.width(tableID)
			if err != nil {
				return err
			}
			if block.Content, err = tableRowContentAsWide(block.Content, width); err != nil {
				return err
			}
		}
	}
	r.place(rowID, tableID, graphBlockTypeTableRow)
	r.sent = append(r.sent, operation)
	return nil
}

// placedAfter is a copy of the operation with its block under the parent
// after another.
func placedAfter(operation graphOperation, parentID string, afterID *string) graphOperation {
	var parent *string
	if parentID != "" {
		parent = &parentID
	}
	if operation.Kind == graphOperationKindMoveBlock {
		move := *operation.Move
		move.ParentID, move.AfterID = parent, afterID
		operation.Move = &move
		return operation
	}
	block := *operation.Block
	block.ParentID, block.AfterID = parent, afterID
	operation.Block = &block
	return operation
}

// place notes where the change puts a block.
func (r *looseTableRowsSent) place(id, parentID, kind string) {
	r.placed[id] = structuralBlockMetadata{ParentID: parentID, Type: kind}
	delete(r.gone, id)
}

// block is where a block stands and what it is, as the change so far leaves it.
func (r *looseTableRowsSent) block(id string) (structuralBlockMetadata, bool, error) {
	if id == "" || r.gone[id] {
		return structuralBlockMetadata{}, false, nil
	}
	if placed, known := r.placed[id]; known {
		return placed, true, nil
	}
	return r.metadata.get(id)
}

// order is the blocks under one as the page has them, read once.
func (r *looseTableRowsSent) order(parentID string) ([]string, error) {
	if order, read := r.orders[parentID]; read {
		return order, nil
	}
	order, err := structuralOrder(r.doc, parentID)
	if err == nil {
		r.orders[parentID] = order
	}
	return order, err
}

// tableNow is the table that holds the row a block is put after, where the
// block goes beside the table; "" when it goes after no such row.
func (r *looseTableRowsSent) tableNow(afterID *string, parentID string) (string, error) {
	if afterID == nil {
		return "", nil
	}
	row, exists, err := r.block(*afterID)
	if err != nil || !exists || row.ParentID == parentID || row.ParentID == "" {
		return "", err
	}
	table, exists, err := r.block(row.ParentID)
	if err != nil || !exists || table.Type != graphBlockTypeTable || table.ParentID != parentID {
		return "", err
	}
	return row.ParentID, nil
}

// tableAfter is the table a deleted row comes back first in: the one right
// after the block it is put after, or first under the parent, whose rows the
// window holds bare there; "" when there is none, or the row is a new one.
func (r *looseTableRowsSent) tableAfter(rowID, parentID string, afterID *string) (string, error) {
	tableID := r.made[[2]string{parentID, graphOptionalID(afterID)}]
	if tableID == "" {
		order, err := r.order(parentID)
		if err != nil {
			return "", err
		}
		at := 0
		if afterID != nil {
			if at = slices.Index(order, *afterID) + 1; at == 0 {
				return "", nil
			}
		}
		if at >= len(order) || r.gone[order[at]] {
			return "", nil
		}
		tableID = order[at]
		table, exists, err := r.metadata.get(tableID)
		if err != nil || !exists || table.Type != graphBlockTypeTable {
			return "", err
		}
		rows, err := r.order(tableID)
		if err != nil || len(rows) == 0 {
			return "", err
		}
		if bare, err := r.sentBare(rows[0], parentID, tableID); err != nil || !bare {
			return "", err
		}
	}
	for _, holder := range []string{parentID, tableID} {
		if stood, err := graphBlockStoodUnder(r.app, r.pageID, rowID, holder); err != nil || stood {
			return tableID, err
		}
	}
	return "", nil
}

// takeEmptiedTables deletes the tables whose every row the change deletes,
// where the window held them bare.
func (r *looseTableRowsSent) takeEmptiedTables() error {
	seen := map[string]bool{}
	for _, rowID := range r.deleted {
		row, exists, err := r.metadata.get(rowID)
		if err != nil {
			return err
		}
		if !exists || !r.gone[rowID] || row.Type != graphBlockTypeTableRow || row.ParentID == "" || seen[row.ParentID] || r.gone[row.ParentID] {
			continue
		}
		seen[row.ParentID] = true
		table, exists, err := r.metadata.get(row.ParentID)
		if err != nil {
			return err
		}
		if !exists || table.Type != graphBlockTypeTable {
			continue
		}
		rows, err := r.order(row.ParentID)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(rows, func(id string) bool { return !r.gone[id] }) || r.takesRow(row.ParentID) {
			continue
		}
		if bare, err := r.sentBare(rowID, table.ParentID, row.ParentID); err != nil {
			return err
		} else if bare {
			r.changed = true
			r.sent = append(r.sent, graphOperation{Kind: graphOperationKindDeleteBlock, Deletion: &graphBlockDelete{BlockID: row.ParentID}})
		}
	}
	return nil
}

// takesRow tells whether the change puts a row in the table.
func (r *looseTableRowsSent) takesRow(tableID string) bool {
	for _, placed := range r.placed {
		if placed.ParentID == tableID {
			return true
		}
	}
	return false
}
