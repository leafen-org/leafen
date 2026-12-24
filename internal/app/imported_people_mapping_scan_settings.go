package app

import (
	"regexp"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The scan lists the people a page's settings name as those its text does: a
// person only a button notifies, an automation waits for or a view filters
// on is someone to pair too. Each place that names them counts once, among
// their mentions.

// importedPeopleSettingsBlock stands in a scan's cursor for a page's
// settings, read after its blocks: it sorts after every block's ID.
const importedPeopleSettingsBlock = "~settings"

// importedPersonID is an imported person's ID wherever stored text names it.
var importedPersonID = regexp.MustCompile(`(?:` + regexp.QuoteMeta(importedPeopleSourcePrefix) + `|` + regexp.QuoteMeta(workspaceImportPersonPrefix) + `)[0-9A-Za-z_-]+`)

// collectImportedPeopleNamed adds the people stored text names that found
// doesn't hold from it already.
func collectImportedPeopleNamed(text string, found map[string]importedPeopleSource) {
	here := map[string]bool{}
	for _, id := range importedPersonID.FindAllString(text, -1) {
		here[id] = true
	}
	for id := range here {
		mergeImportedPeopleSource(found, importedPeopleSource{SourceID: id, Count: 1})
	}
}

// collectImportedPeopleBlockSources adds the people a block's content names:
// those its rich text mentions, by the words that name them, and those its
// settings do — a button's steps, a to-do's assignees.
func collectImportedPeopleBlockSources(content string, found map[string]importedPeopleSource) error {
	mentioned := map[string]importedPeopleSource{}
	if err := collectImportedPeopleContentSources(content, false, mentioned); err != nil {
		return err
	}
	named := map[string]importedPeopleSource{}
	collectImportedPeopleNamed(content, named)
	for id, source := range named {
		if _, already := mentioned[id]; !already {
			mentioned[id] = source
		}
	}
	for _, source := range mentioned {
		mergeImportedPeopleSource(found, source)
	}
	return nil
}

// importedPeopleSettingsSQL reads, for the page the expression names, each
// setting of it that names an imported person: its title, its databases'
// names, properties and views, their templates and automations, and the
// comments on it. {:owner} is its workspace's.
func importedPeopleSettingsSQL(page string) string {
	selects := ""
	for _, kept := range []struct{ table, page, owner, text string }{
		{"leafen_pages", "id", "", "[[kept]].[[title_spans]]"},
		{"leafen_data_sources", "page_id", "owner", "[[kept]].[[title_spans]] || [[kept]].[[description_spans]]"},
		{"leafen_database_properties", "page_id", "owner", "[[kept]].[[config]]"},
		{"leafen_database_views", "page_id", "owner", "[[kept]].[[config]]"},
		{"leafen_database_templates", "page_id", "", "[[kept]].[[properties_json]] || [[kept]].[[property_spans_json]] || [[kept]].[[blocks_json]]"},
		{"leafen_database_automation_definitions", "page_id", "owner", "[[kept]].[[trigger_json]] || [[kept]].[[action_json]]"},
		{"leafen_comments", "page_id", "", "[[kept]].[[body_json]]"},
	} {
		if selects != "" {
			selects += "\nUNION ALL "
		}
		selects += `SELECT ` + kept.text + ` AS [[text]] FROM {{` + kept.table + `}} AS [[kept]] WHERE [[kept]].[[` + kept.page + `]] = ` + page
		if kept.owner != "" {
			selects += ` AND [[kept]].[[owner]] = {:owner}`
		}
		selects += ` AND ` + importedPeopleMarkedSQL(kept.text)
	}
	return selects
}

// importedPeopleInSettings are the people a page's settings name.
func importedPeopleInSettings(app core.App, ownerID, pageID string) (map[string]importedPeopleSource, error) {
	texts := []string{}
	if err := app.DB().NewQuery(importedPeopleSettingsSQL("{:pageId}")).Bind(dbx.Params{"pageId": pageID, "owner": ownerID}).Column(&texts); err != nil {
		return nil, err
	}
	found := map[string]importedPeopleSource{}
	for _, text := range texts {
		collectImportedPeopleNamed(text, found)
	}
	return found, nil
}
