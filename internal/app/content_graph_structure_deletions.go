package app

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// structuralDeletions takes the blocks a change deletes out of the page's
// document and its stored records, those deleted one after another together:
// neighbours leave their parent's order in one step, and their records go a
// few hundred a statement. Each by itself, a long page's text taken out held
// the one write connection for as long as putting the new one in did. The
// change's views (metadata, orders) lose each block at once, for the
// operations after it to go by; the rest is settled before an operation that
// writes blocks, and at the change's end.
//
// A database's block is taken out by itself, after those before it: what is
// kept of one the page can't show goes by which databases are deleted by then.
type structuralDeletions struct {
	app                                 core.App
	doc                                 *crdt.Doc
	metadata                            *structuralMetadataView
	orders                              *structuralOrderView
	owner, workspaceID, pageID, actorID string
	deletedViews                        map[string]struct{} // the views the change deletes on their own
	ids                                 []string
	runs                                []*structuralDeletedRun
	open                                map[string]*structuralDeletedRun
}

// structuralDeletedRun is neighbours taken out of a parent's order: count of
// them, from index on.
type structuralDeletedRun struct {
	parentID     string
	index, count int
}

// structuralDeletionsTogether is how many blocks' records go together.
const structuralDeletionsTogether = 500

func newStructuralDeletions(
	app core.App, doc *crdt.Doc, metadata *structuralMetadataView, orders *structuralOrderView,
	owner, workspaceID, pageID, actorID string, deletedViews map[string]struct{},
) *structuralDeletions {
	return &structuralDeletions{
		app: app, doc: doc, metadata: metadata, orders: orders,
		owner: owner, workspaceID: workspaceID, pageID: pageID, actorID: actorID, deletedViews: deletedViews,
		open: map[string]*structuralDeletedRun{},
	}
}

// take takes a block out, with all inside it, noting each in deleted, and
// says how many they were.
func (deletions *structuralDeletions) take(blockID string, deleted map[string]struct{}) (int, error) {
	whole, err := deletions.metadata.all()
	if err != nil {
		return 0, err
	}
	ids, err := deletions.metadata.subtree(blockID)
	if err != nil {
		return 0, err
	}
	databases := false
	for _, id := range ids {
		databases = databases || whole[id].Type == graphBlockTypeInlineDatabase
	}
	if databases {
		if err := deletions.settle(); err != nil {
			return 0, err
		}
		// Read before the view lets the blocks go (structuralMetadataView.remove).
		if err := rememberUnavailableDatabaseBlocks(deletions.app, deletions.workspaceID, deletions.pageID, whole, ids); err != nil {
			return 0, err
		}
	}
	for _, id := range ids {
		parentID := whole[id].ParentID
		index, err := deletions.orders.indexOf(parentID, id)
		if err != nil {
			return 0, err
		}
		if index < 0 {
			return 0, graphStructureAuthorityError()
		}
		deletions.leaves(parentID, index)
		deletions.orders.removed(parentID, index)
		deleted[id] = struct{}{}
	}
	for _, id := range ids {
		deletions.metadata.remove(id)
	}
	deletions.ids = append(deletions.ids, ids...)
	if databases || len(deletions.ids) >= structuralDeletionsTogether {
		return len(ids), deletions.settle()
	}
	return len(ids), nil
}

// leaves notes the block at an index of its parent's order leaving it: with
// its neighbours that did just before, when it stood beside them.
func (deletions *structuralDeletions) leaves(parentID string, index int) {
	if run := deletions.open[parentID]; run != nil && (index == run.index || index == run.index-1) {
		run.index = index
		run.count++
		return
	}
	run := &structuralDeletedRun{parentID: parentID, index: index, count: 1}
	deletions.open[parentID] = run
	deletions.runs = append(deletions.runs, run)
}

// settle takes the blocks noted since the last time out of the document and
// their records.
func (deletions *structuralDeletions) settle() error {
	if len(deletions.ids) == 0 {
		return nil
	}
	ids, runs := deletions.ids, deletions.runs
	deletions.ids, deletions.runs, deletions.open = nil, nil, map[string]*structuralDeletedRun{}
	deletions.doc.Transact(func(txn *crdt.Transaction) {
		for _, run := range runs {
			txn.GetArray(blockOrderRoot(run.parentID)).Delete(txn, run.index, run.count)
		}
		metadata := txn.GetMap(ygoBlockMetadataRoot)
		for _, id := range ids {
			metadata.Delete(txn, id)
			if text := txn.GetText(ygoBlockTextRootPrefix + id); text.Len() > 0 {
				text.Delete(txn, 0, text.Len())
			}
		}
	})
	if err := deleteProductFileBlockReferences(deletions.app, deletions.workspaceID, deletions.pageID, ids); err != nil {
		return err
	}
	if err := deleteDatabaseContainerBlocks(deletions.app, ids, deletions.actorID, deletions.deletedViews); err != nil {
		return err
	}
	return deleteStructuralBlockProjections(deletions.app, deletions.owner, deletions.pageID, ids)
}
