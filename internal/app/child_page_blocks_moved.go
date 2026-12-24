package app

import (
	"cmp"
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Pages moved together, all or none in one transaction, take their blocks
// out of the bodies they leave and into the one they go to as one change of
// each. Each page's block moved by itself (keepChildPageBlockWithPage) had
// both bodies read whole, changed, and kept with a version of their own as
// many times as pages moved, and two thirds of the time a move of a hundred
// pages held the one write connection went to that. Where each block goes is
// found as it is for a page moved alone, one after another, in the body as
// the ones before it leave it.

// movedChildPage is a page moved, or placed among its siblings, whose block
// follows it.
type movedChildPage struct {
	ID, OldParentID, ParentID     string
	OwnerID, WorkspaceID, ActorID string
	// Requested is its sidebar place, when one was asked.
	Requested *float64
}

// movedChildPages are the pages a transaction moves together.
type movedChildPages struct {
	// pages are those whose parent changed, left the bodies their blocks
	// leave, and body the one they go to.
	pages []movedChildPage
	left  []*leftChildPagesBody
	body  *movedChildPagesBody
	// checks and interactions are what they ask and record together
	// (pages_moved_together_checks.go).
	checks       movedPagesChecks
	interactions []pageInteraction
}

// leftChildPagesBody is a body the blocks of pages moved together leave.
type leftChildPagesBody struct {
	holder  string
	first   movedChildPage
	batch   *structuralMutationBatch
	view    *structuralMetadataView
	removal []graphOperation
}

// movedChildPagesBody is the body pages moved together go to, as it stands
// with those moved so far, and the operations that make it so.
type movedChildPagesBody struct {
	parent     movedChildPage
	batch      *structuralMutationBatch
	metadata   map[string]structuralBlockMetadata
	stood      map[string][]string // each container's order as it stood
	orders     map[string][]string
	siblings   []childPageSibling
	operations []graphOperation
	starts     map[string]struct{}
}

var pagesMovedTogether transactionKept[*movedChildPages]

// moveChildPagesTogether has the blocks of the pages app's transaction moves
// from now on follow them together, once they are settled.
func moveChildPagesTogether(app core.App) *movedChildPages {
	moved := &movedChildPages{}
	pagesMovedTogether.set(app.TxInfo(), moved)
	return moved
}

// childPagesMovedTogether are the pages app's transaction moves together,
// nil in any other.
func childPagesMovedTogether(app core.App) *movedChildPages {
	transaction := app.TxInfo()
	if transaction == nil {
		return nil
	}
	moved, _ := pagesMovedTogether.find(transaction)
	return moved
}

// holds says a page's block, and what was said on its line, are still to
// follow it.
func (moved *movedChildPages) holds(pageID string) bool {
	return moved != nil && slices.ContainsFunc(moved.pages, func(page movedChildPage) bool { return page.ID == pageID })
}

// follow has a page's block follow it once they are settled.
func (moved *movedChildPages) follow(app core.App, page movedChildPage) error {
	if page.ParentID != "" && (moved.body == nil || moved.body.parent.ParentID != page.ParentID) {
		if err := moved.settle(app); err != nil {
			return err
		}
		body, err := loadMovedChildPagesBody(app, page)
		if err != nil {
			return err
		}
		moved.body = body
	}
	free := true
	if page.ParentID != page.OldParentID {
		moved.pages = append(moved.pages, page)
		var err error
		if free, err = moved.leave(app, page); err != nil {
			return err
		}
	}
	if page.ParentID == "" || !free {
		return nil
	}
	return moved.body.place(page)
}

// leave takes a page's block out of the body holding it, unless that is the
// one it goes to, and says whether the block is free to go there: one stored
// in a body that doesn't hold it as the page's stays where it is.
func (moved *movedChildPages) leave(app core.App, page movedChildPage) (bool, error) {
	holder, found, err := childPageBlockHolder(app, page.OwnerID, page.ID)
	if err != nil || !found || holder == page.ParentID {
		return err == nil, err
	}
	at := slices.IndexFunc(moved.left, func(left *leftChildPagesBody) bool { return left.holder == holder })
	if at < 0 {
		batch, err := loadStructuralMutationBatch(app, holder, map[string]*structuralMutationBatch{})
		if err != nil {
			return false, err
		}
		at = len(moved.left)
		moved.left = append(moved.left, &leftChildPagesBody{
			holder: holder, first: page, batch: batch, view: newStructuralMetadataView(batch.doc),
		})
	}
	left := moved.left[at]
	entry, held, err := left.view.get(page.ID)
	if err != nil || !held || !isChildPageBlock(page.ID, entry) {
		return false, err
	}
	left.removal = append(left.removal, graphOperation{Kind: graphOperationKindDeleteBlock, Deletion: &graphBlockDelete{BlockID: page.ID}})
	return true, nil
}

func loadMovedChildPagesBody(app core.App, page movedChildPage) (*movedChildPagesBody, error) {
	batch, err := loadStructuralMutationBatch(app, page.ParentID, map[string]*structuralMutationBatch{})
	if err != nil {
		return nil, err
	}
	metadata, err := structuralMetadata(batch.doc)
	if err != nil {
		return nil, err
	}
	siblings, err := loadChildPageSiblings(app, page.OwnerID, page.WorkspaceID, page.ParentID, page.ID)
	return &movedChildPagesBody{
		parent: page, batch: batch, metadata: metadata, siblings: siblings,
		stood: map[string][]string{}, orders: map[string][]string{}, starts: map[string]struct{}{},
	}, err
}

// order is a container's order with the blocks placed so far.
func (body *movedChildPagesBody) order(container string) ([]string, error) {
	order, read := body.orders[container]
	if !read {
		var err error
		if order, err = structuralOrder(body.batch.doc, container); err != nil {
			return nil, err
		}
		body.stood[container], body.orders[container] = order, order
	}
	return order, nil
}

// changed says whether the body ends otherwise than it stood: pages put in
// the order they had leave it as it is.
func (body *movedChildPagesBody) changed() bool {
	return len(body.operations) > 0 && !maps.EqualFunc(body.stood, body.orders, slices.Equal)
}

// place finds where a page's block goes (keepChildPageBlockWithPage), and
// puts it there in the body as it stands: one that arrives by its sidebar
// place, or at the body's end when none was asked, and one the parent had
// already where it doesn't follow that place.
func (body *movedChildPagesBody) place(page movedChildPage) error {
	siblings := slices.DeleteFunc(slices.Clone(body.siblings), func(sibling childPageSibling) bool { return sibling.ID == page.ID })
	body.siblings = siblings
	stands, position := childPageBody{metadata: body.metadata, order: body.order}, 0.0
	if page.Requested == nil {
		siblings = nil // at the body's end
	} else {
		position = *page.Requested
		body.siblings = append(slices.Clone(siblings), childPageSibling{ID: page.ID, Position: position})
		slices.SortStableFunc(body.siblings, func(a, b childPageSibling) int {
			return cmp.Or(cmp.Compare(a.Position, b.Position), cmp.Compare(a.ID, b.ID))
		})
	}
	entry, held := body.metadata[page.ID]
	if page.ParentID == page.OldParentID {
		if !isChildPageBlock(page.ID, entry) {
			return nil
		}
		if follows, err := childPageFollowsAmong(siblings, stands, page.ID, position); err != nil || follows {
			return err
		}
	}
	// One in the body leaves its place first: where it goes is found without it.
	was := childPageBlockSpot{Container: entry.ParentID}
	if held {
		order, err := body.order(entry.ParentID)
		if err != nil {
			return err
		}
		if index := structuralIndex(order, page.ID); index > 0 {
			was.After = &order[index-1]
		}
		body.orders[entry.ParentID] = slices.DeleteFunc(slices.Clone(order), func(id string) bool { return id == page.ID })
		delete(body.metadata, page.ID)
	}
	spot, err := childPageSpotAmong(siblings, stands, page.ID, position)
	if err != nil {
		return err
	}
	order, err := body.order(spot.Container)
	if err != nil {
		return err
	}
	at := 0
	if spot.After != nil {
		at = structuralIndex(order, *spot.After) + 1
	}
	body.orders[spot.Container] = slices.Insert(slices.Clone(order), at, page.ID)
	body.metadata[page.ID] = structuralBlockMetadata{
		ParentID: spot.Container, Type: graphBlockTypeChildPage, Content: map[string]any{"childPageId": page.ID},
	}
	sameAfter := was.After == nil && spot.After == nil || was.After != nil && spot.After != nil && *was.After == *spot.After
	if held && was.Container == spot.Container && sameAfter {
		return nil
	}
	var container *string
	if spot.Container != "" {
		container = &spot.Container
	}
	if spot.After == nil {
		body.starts[page.ID] = struct{}{}
	}
	if held {
		body.operations = append(body.operations, graphOperation{Kind: graphOperationKindMoveBlock, Move: &graphBlockMove{
			BlockID: page.ID, ParentID: container, AfterID: spot.After,
		}})
		return nil
	}
	body.operations = append(body.operations, graphOperation{Kind: graphOperationKindUpsertBlock, Block: &graphBlock{
		ID: page.ID, ParentID: container, AfterID: spot.After, Type: graphBlockTypeChildPage, Content: childPageBlockContent(page.ID),
	}})
	return nil
}

// settle moves the blocks of the pages moved so far, and with them what was
// said on their lines (keepLineCommentsWithPage).
func (moved *movedChildPages) settle(app core.App) error {
	pages, leaving, body, interactions := moved.pages, moved.left, moved.body, moved.interactions
	moved.pages, moved.left, moved.body, moved.interactions = nil, nil, nil, nil
	for together := range slices.Chunk(interactions, pageInteractionWriteBatchLimit) {
		if err := recordNotionAdminLegalHoldPageInteraction(app, together...); err != nil {
			return err
		}
	}
	for _, left := range leaving {
		if err := changeBodyOfMovedPages(app, left.first, left.holder, left.batch, left.removal, nil); err != nil {
			return err
		}
	}
	if body != nil && body.changed() {
		if err := changeBodyOfMovedPages(app, body.parent, body.parent.ParentID, body.batch, body.operations, body.starts); err != nil {
			return err
		}
	}
	parents, arrived := []string{}, map[string][]string{}
	for _, page := range pages {
		if err := leaveLineComments(app, page.OldParentID, page.ID); err != nil {
			return err
		}
		if _, known := arrived[page.ParentID]; !known {
			parents = append(parents, page.ParentID)
		}
		arrived[page.ParentID] = append(arrived[page.ParentID], page.ID)
	}
	for _, parentID := range parents {
		if err := bringLineComments(app, parentID, arrived[parentID]...); err != nil {
			return err
		}
	}
	return nil
}

// changeBodyOfMovedPages makes one body's share of the pages' move, page
// being the first of them.
func changeBodyOfMovedPages(
	app core.App, page movedChildPage, bodyPageID string, batch *structuralMutationBatch,
	operations []graphOperation, starts map[string]struct{},
) error {
	if len(operations) == 0 {
		return nil
	}
	history, err := changeServerBlocks(app, batch, page.OwnerID, page.WorkspaceID, bodyPageID, page.ActorID, operations, starts)
	if err != nil {
		return err
	}
	return saveServerStructuralBatch(app, page.OwnerID, bodyPageID, page.ActorID, "child-page-block:"+page.ID, batch, history)
}
