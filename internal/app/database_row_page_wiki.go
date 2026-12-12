package app

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// databaseRowPageWiki names a wiki's page's own properties: the wiki's
// Owner, Verification and Tags (BarPropertyIDs), whose Verification the
// head's "인증 추가" opens. Which of the page's properties stand in its bar
// under the title and which behind "⋯" each property's own showing on the
// pages says, by the values as they stand (the web's wikiBar.ts,
// wiki_property_visibility.go). A page of
// any other database has none. A wiki's page that is a full-page database
// shows them over its database, its name the page's title.
func databaseRowPageWiki(
	app core.App, rowID, dataSourceID string, properties []databaseRowPagePropertyWire,
) (*databaseRowPageWikiWire, error) {
	source, found, err := loadWikiSourceProperties(app, dataSourceID)
	if err != nil || !found {
		return nil, err
	}
	listed, tags := map[string]bool{}, ""
	for _, property := range properties {
		listed[property.ID] = true
		if tags == "" && isWikiTagsPropertyID(property.ID) {
			tags = property.ID
		}
	}
	kind, err := storedPageKind(app, rowID)
	if err != nil {
		return nil, err
	}
	wiki := &databaseRowPageWikiWire{
		BarPropertyIDs: []string{}, HiddenPropertyIDs: []string{}, FullPageDatabase: kind == pageKindDatabase,
	}
	for _, id := range []string{source.Owner, source.Verification, tags} {
		if id != "" && listed[id] {
			wiki.BarPropertyIDs = append(wiki.BarPropertyIDs, id)
		}
	}
	return wiki, nil
}
