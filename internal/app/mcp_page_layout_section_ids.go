package app

import "fmt"

// mcpPageLayoutSectionIDs are the ids a page_layout's sections take, in
// their order. A section the layout already has by that name keeps its id
// (sections of one name take that name's ids in their order), and a new one
// takes a "section-N" id no section of the layout has, kept or not, and no
// other new one takes — so a section put before or between kept ones never
// takes a kept one's id, as the layout editor's new sections never do.
func mcpPageLayoutSectionIDs(current []databasePageLayoutGroupItem, sections []notionMCPPageLayoutSection) []string {
	byName := map[string][]string{}
	taken := map[string]bool{}
	for _, item := range current {
		if item.Kind == "section" {
			byName[item.Name] = append(byName[item.Name], item.ID)
			taken[item.ID] = true
		}
	}
	ids := make([]string, len(sections))
	for index, section := range sections {
		if kept := byName[section.Name]; len(kept) > 0 {
			ids[index], byName[section.Name] = kept[0], kept[1:]
		}
	}
	next := 1
	for index := range ids {
		if ids[index] != "" {
			continue
		}
		for taken[fmt.Sprintf("section-%d", next)] {
			next++
		}
		ids[index] = fmt.Sprintf("section-%d", next)
		taken[ids[index]] = true
	}
	return ids
}
