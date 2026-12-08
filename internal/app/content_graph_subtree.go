package app

import (
	"iter"
	"maps"
	"slices"
	"sort"
)

// subtree is root and the blocks under it: the block, then each level below
// it, every parent's children in ID order. The blocks under each parent are
// built from the whole page the first time and kept as the change places and
// takes blocks (set, remove), so a change deleting a thousand lines of a long
// page looks under each line, not over the whole page for each (2026-12-08:
// 1,000 lines an Undo took out of a 30,000-line page took a busy server
// 22–33 s, each line's deletion listing and sorting the page's 30,000 top
// blocks four times).
func (view *structuralMetadataView) subtree(root string) ([]string, error) {
	if view.under == nil {
		whole, err := view.all()
		if err != nil {
			return nil, err
		}
		view.under = map[string]map[string]struct{}{}
		for id, entry := range whole {
			view.place(id, entry.ParentID)
		}
	}
	result, queue := []string{}, []string{root}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		result = append(result, id)
		queue = append(queue, slices.Sorted(maps.Keys(view.under[id]))...)
	}
	return result, nil
}

// place puts a block under its parent in the view's subtrees, once built.
func (view *structuralMetadataView) place(id, parentID string) {
	if view.under == nil {
		return
	}
	children := view.under[parentID]
	if children == nil {
		children = map[string]struct{}{}
		view.under[parentID] = children
	}
	children[id] = struct{}{}
}

// unplace takes a block from under the parent the view holds for it.
func (view *structuralMetadataView) unplace(id string) {
	if entry, known := view.entries[id]; known && view.under != nil {
		delete(view.under[entry.ParentID], id)
	}
}

// structuralSubtreeOf is root and the blocks under it among blocks, each
// given with its parent, in the order subtree gives them: for blocks placed
// otherwise than the view holds them (childPageChangeParents.deleted).
func structuralSubtreeOf(blocks iter.Seq2[string, string], root string) []string {
	children := map[string][]string{}
	for id, parentID := range blocks {
		children[parentID] = append(children[parentID], id)
	}
	result, queue := []string{}, []string{root}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		result = append(result, id)
		next := children[id]
		sort.Strings(next)
		queue = append(queue, next...)
	}
	return result
}
