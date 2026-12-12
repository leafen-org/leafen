package app

// Lines Markdown puts under a block that takes no blocks (graphLeafBlockTypes:
// a divider, a picture, a file, code…) — a tab or more further in after it
// in "v1", two spaces after a blank line in "v2" — read as blocks of their
// own right after it: such a block holds nothing a reader would find there,
// so lines set under it are the page's next blocks, not blocks hidden in it.
// A block that holds blocks already, from before blocks were kept out of
// them or turned into such a type holding them, keeps the lines written
// under it, as a content change goes on putting blocks under it
// (content_graph_leaf_places.go).

// notionMarkdownLeafLinesBeside puts the items read under an item whose
// block takes no blocks and holds none after that item instead, in order
// (ids: each item's block).
func notionMarkdownLeafLinesBeside(items []workspaceImportStagedItem, ids map[string]string, current *notionPageMarkdownProjection) {
	children, follows, holding := map[string][]int{}, map[string]int{}, map[string]bool{}
	for index, item := range items {
		children[item.ParentID] = append(children[item.ParentID], index)
		if item.AfterID != "" {
			follows[item.AfterID] = index
		}
	}
	if current != nil {
		for _, parent := range current.BlockParents {
			holding[parent] = true
		}
	}
	leaf := func(item workspaceImportStagedItem) bool {
		kind := item.Type
		if current != nil && kind == notionMarkdownReferenceBlock {
			kind = current.BlockTypes[ids[item.ID]]
		}
		_, takesNone := graphLeafBlockTypes[kind]
		return takesNone && !holding[ids[item.ID]]
	}
	for index := range items {
		holder := items[index]
		beside := children[holder.ID]
		if len(beside) == 0 || !leaf(holder) {
			continue
		}
		next, followed := follows[holder.ID]
		after := holder.ID
		for _, child := range beside {
			items[child].ParentID, items[child].AfterID, follows[after], after = holder.ParentID, after, child, items[child].ID
		}
		// The block after the holder now follows the last line set beside it.
		if followed {
			items[next].AfterID, follows[after] = after, next
		}
	}
}
