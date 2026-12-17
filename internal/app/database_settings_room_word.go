package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// A database's settings — its templates, their names, titles, icons, values
// and repeats, its task settings — live outside its page's graph. Once they
// change — in another tab, by another person, by an agent — the page's open
// room is told their revision when the change is committed, and the screens
// showing its databases read the settings again (web
// lib/databaseSettingsRevisionEvents.ts): a template's open editor shows a
// value someone else set, leaving the part being written here as it is, and
// the database's "새로 만들기 ⌄" lists a template renamed or added
// elsewhere. Before, both kept what they read as they opened until their own
// person saved or the page was reloaded. A template's own page, open alone at
// its address, is told too, naming the database's page.
//
// The revision taken as each change is committed grows in the order they are
// committed, as the automations' (database_automation_room_word.go). It
// names the data source, so only its database's readers read again.
func announceDatabaseSettingsAfterCommit(app core.App, pageID, dataSourceID string, templateIDs []string) {
	if pageID == "" {
		return
	}
	revision := nextGraphReaderRevision()
	announceRoomStateAfterCommit(app, pageID, "leafenDatabaseSettings", map[string]any{"revision": revision, "dataSourceId": dataSourceID})
	for _, templateID := range templateIDs {
		if templateID != "" && templateID != pageID {
			announceRoomStateAfterCommit(app, templateID, "leafenDatabaseSettings",
				map[string]any{"revision": revision, "dataSourceId": dataSourceID, "pageId": pageID})
		}
	}
}

// databaseToolbarMutationTemplates are the templates a settings change names.
func databaseToolbarMutationTemplates(input databaseToolbarConfigMutationInput) []string {
	var templates []string
	for _, operation := range input.Operations {
		for _, id := range []*string{operation.TemplateID, operation.TargetTemplateID} {
			if id != nil && *id != "" {
				templates = append(templates, *id)
			}
		}
	}
	return templates
}
