package app

import (
	"fmt"
	"slices"
	"strings"
)

// A revert may be asked of some of what the versions changed and not the
// rest: an agent that filled in a table and got one cell wrong is undone in
// that cell alone, its right ones left. Its items are named as the revert's
// answer names what it kept: a block by its ID, a page's field by its name
// ("title", "values.〈property〉"), a row by its ID and one value of it as
// "〈row〉/values.〈property〉".

const pageHistoryRevertMaxItems = 200

func pageHistoryRevertItemsProblem(items []string) string {
	if len(items) > pageHistoryRevertMaxItems {
		return fmt.Sprintf("items names at most %d blocks, fields, rows and values", pageHistoryRevertMaxItems)
	}
	if slices.ContainsFunc(items, func(item string) bool { return strings.TrimSpace(item) == "" || len(item) > 512 }) {
		return "each of items names a block, a row, a value of one or a field, in 1–512 bytes"
	}
	return ""
}

// takeItems leaves in a plan only the items named, all with none. A block
// that goes takes along those under it that go too, and one that comes back
// brings those it was under.
func (plan *pageHistoryRevertPlan) takeItems(items []string) {
	if len(items) == 0 {
		return
	}
	plan.items = make(map[string]bool, len(items))
	for _, item := range items {
		plan.items[item] = true
	}
	taken := map[string]bool{}
	for id, target := range plan.Blocks {
		if !plan.items[id] {
			continue
		}
		taken[id] = true
		for parent := target.ParentID; target.Present && parent != "" && !plan.Current[parent].Present; parent = plan.Blocks[parent].ParentID {
			if _, returns := plan.Blocks[parent]; !returns || taken[parent] {
				break
			}
			taken[parent] = true
		}
	}
	for id, target := range plan.Blocks {
		if target.Present || taken[id] {
			continue
		}
		for parent, steps := plan.Current[id].ParentID, 0; parent != "" && steps < len(plan.Current); parent, steps = plan.Current[parent].ParentID, steps+1 {
			if above, goes := plan.Blocks[parent]; goes && !above.Present && plan.items[parent] {
				taken[id] = true
				break
			}
		}
	}
	for id := range plan.Blocks {
		if !taken[id] {
			delete(plan.Blocks, id)
			delete(plan.Moved, id)
		}
	}
	for name := range plan.Fields {
		if !plan.items[name] && !plan.items[pageHistoryRevertFieldOf(name)] {
			delete(plan.Fields, name)
		}
	}
	for id, row := range plan.Rows {
		if plan.items[id] {
			continue
		}
		for propertyID := range row.Cells {
			if !plan.items[id+"/values."+propertyID] {
				delete(row.Cells, propertyID)
			}
		}
		if len(row.Cells) == 0 {
			delete(plan.Rows, id)
		}
	}
	plan.Kept = slices.DeleteFunc(plan.Kept, func(kept pageHistoryRevertKept) bool {
		return !plan.items[kept.BlockID] && !plan.items[kept.Field]
	})
}

// cellsAlone is whether a revert names some of a row's values and not the
// row: what else the reverted versions did to it stays.
func (plan *pageHistoryRevertPlan) cellsAlone(rowID string) bool {
	return plan.items != nil && !plan.items[rowID]
}

// pageHistoryRevertFieldOf is the field a person knows a page's stored one
// by: an icon and what kind it is are one, as a cover and its place are.
func pageHistoryRevertFieldOf(name string) string {
	switch name {
	case "titleSpans":
		return "title"
	case "iconType":
		return "icon"
	case "coverPosition":
		return "cover"
	}
	return name
}
