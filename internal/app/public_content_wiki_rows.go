package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// publicWikiRowsAsViewed puts a wiki's rows as its views list them to its
// people (wikiSourceShape.ts): flat, or under the Parent page each names
// once its Sub-pages are on. A row's own sub-item parent is where its page
// sits in the wiki, which its page's path says and no view does. A row whose
// Parent page isn't shown to the visitor stands at the top.
func publicWikiRowsAsViewed(app core.App, items []graphReadItem) error {
	sources := map[string]struct{}{}
	for _, item := range items {
		if item.Kind == graphReadKindRow {
			sources[mapString(item.Value, "dataSourceId")] = struct{}{}
		}
	}
	wikis, err := wikiSourcePairs(app, workspaceExportSortedKeys(sources))
	if err != nil || len(wikis) == 0 {
		return err
	}
	for _, item := range items {
		if item.Kind != graphReadKindRow {
			continue
		}
		pair, wiki := wikis[mapString(item.Value, "dataSourceId")]
		if !wiki {
			continue
		}
		item.Value["subitemParentId"] = nil
		if pair == nil {
			continue
		}
		values, _ := item.Value["values"].(map[string]any)
		held, _ := values[pair.Parent].(map[string]any)
		if named, _ := held["value"].([]any); len(named) > 0 {
			if above, _ := named[0].(string); above != "" {
				item.Value["subitemParentId"] = above
			}
		}
	}
	return nil
}
