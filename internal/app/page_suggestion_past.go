package app

import (
	"encoding/json"
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// Whoever accepted or rejected a suggestion takes that back with ⌘Z
// (page_suggestion_take_back.go). The request's receipt keeps what the press
// changed as it stood before it — the words the suggestion had a part in, the
// blocks that went or moved, the marks others had, and the suggestions
// withdrawn with it — and goes as receipts go, with its page and its person.
// The page's history couldn't say it: typing of the same minute goes on in
// one version (extendPageHistoryCollaborationVersion), so none holds the page
// just as the press found it.

type suggestionPast struct {
	Accepted bool `json:"accepted,omitzero"`
	// Texts are the words of the blocks and cells it settled words in.
	Texts []suggestionPastText `json:"texts,omitempty"`
	// Joined are the two blocks rejecting a break made one.
	Joined *suggestionPastJoin `json:"joined,omitempty"`
	// Gone are the blocks it took away, each before those inside it, and
	// Views the views the linked databases among them owned.
	Gone  []suggestionPastBlock `json:"gone,omitempty"`
	Views []graphDatabaseView   `json:"views,omitempty"`
	// Pages are the sub-pages whose blocks went, which went to the trash with them.
	Pages []string `json:"pages,omitempty"`
	// Moved are the blocks it put under another.
	Moved []suggestionPastMove `json:"moved,omitempty"`
	// Marks are the suggestions marked on blocks that stayed, before and after it.
	Marks []suggestionPastMarks `json:"marks,omitempty"`
	// Withdrawn are the other suggestions left with no words by it.
	Withdrawn []suggestionPastThread `json:"withdrawn,omitempty"`
}

type suggestionPastText struct {
	BlockID string       `json:"blockId"`
	Cell    int          `json:"cell,omitempty"`
	Text    []crdt.Delta `json:"text"`
}

// suggestionPastJoin names the two blocks in the page's order, and which of
// them the join kept.
type suggestionPastJoin struct {
	FirstID  string `json:"firstId"`
	SecondID string `json:"secondId"`
	KeptID   string `json:"keptId"`
}

// gone is the block of the two the join took away.
func (join *suggestionPastJoin) gone() string {
	if join.KeptID == join.FirstID {
		return join.SecondID
	}
	return join.FirstID
}

// suggestionPastBlock is a block as the trash keeps one, with the block that
// came after it, its place when the one before it is gone too.
type suggestionPastBlock struct {
	recoverableBlockTrashBlock
	NextID string `json:"nextId,omitempty"`
}

type suggestionPastMove struct {
	BlockID    string `json:"blockId"`
	ParentID   string `json:"parentId"`
	AfterID    string `json:"afterId"`
	NextID     string `json:"nextId"`
	ToParentID string `json:"toParentId"`
}

type suggestionPastMarks struct {
	BlockID string               `json:"blockId"`
	Before  suggestionBlockMarks `json:"before"`
	After   suggestionBlockMarks `json:"after"`
}

type suggestionPastThread struct {
	ID       string `json:"id"`
	Revision int    `json:"revision"`
}

// suggestionBlockMarks are what a block's content says of the suggestions it
// is in: the one that suggested it, of its own (graphBlockSuggestionAloneKey)
// or not, and the break suggested at its end with the block after it.
type suggestionBlockMarks struct {
	Suggested    string `json:"suggested,omitempty"`
	Alone        bool   `json:"alone,omitzero"`
	Split        string `json:"split,omitempty"`
	SplitBlockID string `json:"splitBlockId,omitempty"`
}

func suggestionBlockMarksOf(content map[string]any) suggestionBlockMarks {
	marks := suggestionBlockMarks{}
	marks.Suggested, _ = content[graphBlockSuggestionKey].(string)
	marks.Alone, _ = content[graphBlockSuggestionAloneKey].(bool)
	marks.Split, _ = content[graphBlockSplitSuggestionKey].(string)
	marks.SplitBlockID, _ = content[graphBlockSplitBlockKey].(string)
	return marks
}

// setSuggestionBlockMarks gives a block's content just these marks, in the
// page's structure and its block row.
func setSuggestionBlockMarks(app core.App, doc *crdt.Doc, owner, pageID, blockID string, marks suggestionBlockMarks) error {
	entry, found, err := newStructuralMetadataView(doc).get(blockID)
	if err != nil {
		return err
	}
	if !found {
		return graphNotFoundError()
	}
	content := maps.Clone(entry.Content)
	for _, key := range []string{graphBlockSuggestionKey, graphBlockSuggestionAloneKey, graphBlockSplitSuggestionKey, graphBlockSplitBlockKey} {
		delete(content, key)
	}
	if marks.Suggested != "" {
		content[graphBlockSuggestionKey] = marks.Suggested
		if marks.Alone {
			content[graphBlockSuggestionAloneKey] = true
		}
	}
	if marks.Split != "" {
		content[graphBlockSplitSuggestionKey], content[graphBlockSplitBlockKey] = marks.Split, marks.SplitBlockID
	}
	doc.Transact(func(transaction *crdt.Transaction) {
		transaction.GetMap(ygoBlockMetadataRoot).Set(transaction, blockID, map[string]any{
			"parentId": entry.ParentID, "type": entry.Type, "content": content,
		})
	})
	encoded, err := json.Marshal(content)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_blocks}} SET [[content]]={:content}
		WHERE [[owner]]={:owner} AND [[page_id]]={:pageId} AND [[id]]={:id}
	`).Bind(dbx.Params{"content": string(encoded), "owner": owner, "pageId": pageID, "id": blockID}).Execute()
	return err
}

// keepText keeps the words of blocks as they stand.
func (past *suggestionPast) keepText(document *crdt.Doc, blockIDs ...string) {
	for _, id := range blockIDs {
		past.Texts = append(past.Texts, suggestionPastText{BlockID: id, Text: document.GetText(ygoBlockTextRootPrefix + id).ToDelta()})
	}
}

// structuralSiblings are the blocks each block of a page stands between,
// each parent's order read once.
type structuralSiblings struct {
	doc    *crdt.Doc
	orders map[string][]string
}

func (siblings *structuralSiblings) of(parentID string) ([]string, error) {
	if order, read := siblings.orders[parentID]; read {
		return order, nil
	}
	order, err := structuralOrder(siblings.doc, parentID)
	if err != nil {
		return nil, err
	}
	if siblings.orders == nil {
		siblings.orders = map[string][]string{}
	}
	siblings.orders[parentID] = order
	return order, nil
}

func (siblings *structuralSiblings) around(parentID, id string) (after, next string, err error) {
	order, err := siblings.of(parentID)
	if err != nil {
		return "", "", err
	}
	index := slices.Index(order, id)
	if index > 0 {
		after = order[index-1]
	}
	if index >= 0 && index+1 < len(order) {
		next = order[index+1]
	}
	return after, next, nil
}

// keep keeps a page before the operations that settle a suggestion's blocks
// (doc and metadata as they find it): the words of the blocks named, the
// blocks they take away or move, and the marks of those that stay.
func (past *suggestionPast) keep(
	app core.App, pageID string, doc *crdt.Doc, metadata map[string]structuralBlockMetadata, operations []graphOperation, words ...string,
) error {
	document, err := readPageTextDocument(app, pageID)
	if err != nil {
		return err
	}
	past.keepText(document, words...)
	siblings := &structuralSiblings{doc: doc}
	var gone func(id string) error
	gone = func(id string) error {
		entry, there := metadata[id]
		if !there || slices.ContainsFunc(past.Gone, func(block suggestionPastBlock) bool { return block.ID == id }) {
			return nil
		}
		// What the operations before it move out of a block stays.
		if slices.ContainsFunc(past.Moved, func(move suggestionPastMove) bool { return move.BlockID == id }) {
			return nil
		}
		after, next, err := siblings.around(entry.ParentID, id)
		if err != nil {
			return err
		}
		content, err := json.Marshal(entry.Content)
		if err != nil {
			return err
		}
		past.Gone = append(past.Gone, suggestionPastBlock{NextID: next, recoverableBlockTrashBlock: recoverableBlockTrashBlock{
			ID: id, ParentID: entry.ParentID, AfterID: after, Type: entry.Type, Content: content,
			Text: document.GetText(ygoBlockTextRootPrefix + id).ToDelta(),
		}})
		inside, err := siblings.of(id)
		if err != nil {
			return err
		}
		for _, child := range inside {
			if err := gone(child); err != nil {
				return err
			}
		}
		return nil
	}
	for _, operation := range operations {
		switch {
		case operation.Kind == graphOperationKindDeleteBlock && operation.Deletion != nil:
			if err := gone(operation.Deletion.BlockID); err != nil {
				return err
			}
		case operation.Kind == graphOperationKindUpsertBlock && operation.Block != nil:
			id, parentID := operation.Block.ID, ""
			entry, there := metadata[id]
			if !there {
				continue
			}
			if operation.Block.ParentID != nil {
				parentID = *operation.Block.ParentID
			}
			past.Marks = append(past.Marks, suggestionPastMarks{BlockID: id, Before: suggestionBlockMarksOf(entry.Content)})
			if parentID == entry.ParentID {
				continue
			}
			after, next, err := siblings.around(entry.ParentID, id)
			if err != nil {
				return err
			}
			past.Moved = append(past.Moved, suggestionPastMove{
				BlockID: id, ParentID: entry.ParentID, AfterID: after, NextID: next, ToParentID: parentID,
			})
		}
	}
	if len(past.Gone) == 0 {
		return nil
	}
	blocks := make([]recoverableBlockTrashBlock, len(past.Gone))
	for index, block := range past.Gone {
		blocks[index] = block.recoverableBlockTrashBlock
	}
	past.Views, err = recoverableLinkedDatabaseViews(app, pageID, blocks)
	return err
}

// keepPages keeps the sub-pages of the blocks that go which are not in the
// trash yet, where the change sends them there (prepareChildPageBlocks).
func (past *suggestionPast) keepPages(app core.App, page pageAuthorization, metadata map[string]structuralBlockMetadata) error {
	var failure error
	for _, block := range past.Gone {
		if !isChildPageBlock(block.ID, metadata[block.ID]) {
			continue
		}
		inside := workspacePageOrNone(app, page.Workspace.OwnerID, page.Workspace.WorkspaceID, block.ID, &failure)
		if inside != nil && inside.GetString("parent_id") == page.Page.Id && !inside.GetBool("in_trash") {
			past.Pages = append(past.Pages, block.ID)
		}
	}
	return failure
}

// settled keeps the marks its blocks have now it is settled, leaving out
// those that have the same.
func (past *suggestionPast) settled(doc *crdt.Doc) error {
	view := newStructuralMetadataView(doc)
	kept := past.Marks[:0]
	for _, marks := range past.Marks {
		entry, found, err := view.get(marks.BlockID)
		if err != nil {
			return err
		}
		if marks.After = suggestionBlockMarksOf(entry.Content); found && marks.After != marks.Before {
			kept = append(kept, marks)
		}
	}
	past.Marks = kept
	return nil
}

// changesBlocks is whether it changed the page's blocks besides their words.
func (past *suggestionPast) changesBlocks() bool {
	return len(past.Gone) > 0 || len(past.Moved) > 0 || len(past.Marks) > 0
}

// suggestionSettleReceipt is the receipt of a suggestion accepted or
// rejected: the request's answer, and beside it what it changed.
type suggestionSettleReceipt struct {
	commentMutationResponse
	Past *suggestionPast `json:"past,omitempty"`
}

// receipt is what the request's receipt keeps: its answer alone, where what
// it changed is more than a receipt holds, which can't then be taken back.
func (past *suggestionPast) receipt(response commentMutationResponse) any {
	if past == nil {
		return response
	}
	receipt := suggestionSettleReceipt{commentMutationResponse: response, Past: past}
	if encoded, err := json.Marshal(receipt); err != nil || len(encoded) > commentReceiptBytes {
		return response
	}
	return receipt
}
