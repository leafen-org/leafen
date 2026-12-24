package app

// What a database's page layout names — its data source's properties, and the
// data sources and relations its tabs show — taken elsewhere: into a Leafen
// archive, and out of one into another workspace.

// renameProperties gives every property the layout names the name it has
// where the layout goes, in the order the parts are read: the heading, the
// page's and the panel's modules, the property group. One the name is ""
// for has no place there, nor has a second place of one placed already; a
// relations group left with no relation goes with its last. The tabs' names
// are keepTabs' to give.
func (layout *databasePageLayout) renameProperties(name func(string) string) {
	placed := map[string]bool{}
	place := func(id string) (string, bool) {
		next := name(id)
		if next == "" || placed[next] {
			return "", false
		}
		placed[next] = true
		return next, true
	}
	pinned := []string{}
	for _, id := range layout.Heading.Pinned {
		if next, stands := place(id); stands {
			pinned = append(pinned, next)
		}
	}
	layout.Heading.Pinned = pinned
	modules := func(list []databasePageLayoutModule) []databasePageLayoutModule {
		kept := []databasePageLayoutModule{}
		for _, module := range list {
			switch module.Kind {
			case "property":
				next, stands := place(module.PropertyID)
				if !stands {
					continue
				}
				module.PropertyID = next
			case "relations":
				relations := []databasePageLayoutRelation{}
				for _, relation := range module.Relations {
					if next, stands := place(relation.PropertyID); stands {
						relations = append(relations, databasePageLayoutRelation{PropertyID: next, Display: relation.Display})
					}
				}
				if len(relations) == 0 {
					continue
				}
				module.Relations = relations
			}
			kept = append(kept, module)
		}
		return kept
	}
	layout.Page, layout.Panel = modules(layout.Page), modules(layout.Panel)
	group := []databasePageLayoutGroupItem{}
	for _, item := range layout.PropertyGroup {
		if item.Kind == "property" {
			next, stands := place(item.PropertyID)
			if !stands {
				continue
			}
			item.PropertyID = next
		}
		group = append(group, item)
	}
	layout.PropertyGroup = group
}

// keepTabs takes out the tabs keep refuses, the content tab staying where it
// stood among those left; keep gives a tab it keeps the names it has where
// the layout goes. A tab whose relation has no place there goes: without it,
// it would show every page of its data source.
func (layout *databasePageLayout) keepTabs(keep func(*databasePageLayoutTab) (bool, error)) error {
	tabs, before := []databasePageLayoutTab{}, 0
	for index, tab := range layout.Tabs {
		kept, err := keep(&tab)
		if err != nil {
			return err
		}
		if !kept {
			if layout.ContentTab != nil && index < layout.ContentTab.Position {
				before++
			}
			continue
		}
		tabs = append(tabs, tab)
	}
	if before > 0 {
		moved := *layout.ContentTab
		moved.Position -= before
		layout.ContentTab = &moved
	}
	layout.Tabs = tabs
	return nil
}
