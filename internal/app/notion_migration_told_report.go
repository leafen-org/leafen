package app

import (
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The report's sections as those who read the page may hear them
// (notion_migration_told.go): the check, what didn't come whole and the files
// not copied, each with the page it was on, the looks left at Leafen's
// defaults, what a tool said it couldn't carry, what the source no longer
// gives, and the plan's words on the databases, properties and options it
// made of the source's. What is closed to some of them is pointed at by its
// page or counted, never named.

func (details *notionMigrationReportDetails) toldTo(hearing *notionMigrationHearing, made notionMigrationPlanMade, columns map[string][]string) error {
	var err error
	details.Told = &notionMigrationPlanTold{hearing: hearing, made: made}
	details.Touched = details.Touched.toldTo(hearing)
	if details.Verify != nil {
		verify := details.Verify.toldTo(hearing)
		details.Verify = &verify
	}
	if details.Issues, err = notionImportIssuePlacesTold(hearing, details.Told, details.Issues); err != nil {
		return err
	}
	details.Files = notionMigrationFilesTold(hearing, columns, details.Files)
	if details.FormatsLeft, err = notionMigrationFormatsLeftTold(hearing, details.FormatsLeft); err != nil {
		return err
	}
	details.Renamed = details.Renamed.toldTo(hearing)
	return hearing.err
}

// notionMigrationPlanTold says, of the databases and properties a plan names
// by their Notion IDs, whether they may be named and their options told. One
// the run made nothing of here has nobody it is closed to.
type notionMigrationPlanTold struct {
	hearing *notionMigrationHearing
	made    notionMigrationPlanMade
}

// notionMigrationPlanMade is what a run made of the source's databases and
// properties, and what the plan merges into what.
type notionMigrationPlanMade struct {
	Databases, Properties, Into map[string]string
}

func loadNotionMigrationPlanMade(app core.App, jobID string, plan notionMigrationPlan) (notionMigrationPlanMade, error) {
	made := notionMigrationPlanMade{Databases: map[string]string{}, Properties: map[string]string{}, Into: map[string]string{}}
	for _, database := range plan.Databases {
		if database.Action == "merge" {
			made.Into[notionMigrationSourceKey(database.SourceID)] = notionMigrationSourceKey(database.Into)
		}
	}
	mapped := []struct {
		SourceID string `db:"source_id"`
		Kind     string `db:"kind"`
		NativeID string `db:"native_id"`
	}{}
	err := app.DB().NewQuery(`
		SELECT [[source_id]], [[kind]], [[native_id]] FROM {{leafen_notion_import_mappings}}
		WHERE [[job_id]]={:jobId} AND [[kind]] IN ('data_source','property')
	`).Bind(dbx.Params{"jobId": jobID}).All(&mapped)
	for _, one := range mapped {
		database, property, isProperty := strings.Cut(one.SourceID, ":property:")
		switch key := notionMigrationSourceKey(database); {
		case one.Kind == "data_source":
			made.Databases[key] = one.NativeID
		case isProperty && !strings.Contains(property, ":"):
			made.Properties[key+"/"+notionMigrationPropertyKey(property)] = one.NativeID
		}
	}
	return made, err
}

// database is whether a database may be named: itself, or where the plan
// merges it.
func (told *notionMigrationPlanTold) database(databaseID string) bool {
	if told == nil {
		return true
	}
	key := notionMigrationSourceKey(databaseID)
	here := cmpOr(told.made.Databases[key], told.made.Databases[told.made.Into[key]])
	return here == "" || told.hearing.source(here)
}

// property is whether a property may be named with its database, and its
// values and options told.
func (told *notionMigrationPlanTold) property(databaseID, propertyID string) (name, values bool) {
	if told == nil {
		return true, true
	}
	here := told.made.Properties[notionMigrationSourceKey(databaseID)+"/"+notionMigrationPropertyKey(propertyID)]
	if open := told.database(databaseID); here == "" || !open {
		return open, open
	}
	return told.hearing.property(here)
}

// notionImportIssuePlacesTold marks shut each place on a page closed to those
// who hear it, or whose problem is of a property or a view that is.
func notionImportIssuePlacesTold(
	hearing *notionMigrationHearing, told *notionMigrationPlanTold, places []storedNotionImportBlockIssue,
) ([]storedNotionImportBlockIssue, error) {
	marked := slices.Clone(places)
	pageIDs := make([]string, 0, len(marked))
	for _, place := range marked {
		pageIDs = append(pageIDs, place.PageID)
	}
	hearing.expect(pageIDs)
	for index := range marked {
		place := &marked[index]
		database, property, ofProperty := strings.Cut(place.IssueID, ":property:")
		if !ofProperty {
			database, _, _ = strings.Cut(place.IssueID, ":view:")
		}
		property, _, _ = strings.Cut(property, "#")
		switch {
		case place.PageID != "" && !hearing.page(place.PageID):
			place.Shut = true
		case ofProperty:
			name, _ := told.property(database, property)
			place.Shut = !name
		case database != place.IssueID:
			place.Shut = !told.database(database)
		}
	}
	return marked, hearing.err
}

// notionMigrationFilesTold marks shut each file on a page, or in a property
// (loadNotionMigrationFileColumns), closed to those who hear it; an answer has
// no page to point at.
func notionMigrationFilesTold(hearing *notionMigrationHearing, columns map[string][]string, files []storedNotionFileOutcome) []storedNotionFileOutcome {
	marked := slices.Clone(files)
	pageIDs := make([]string, 0, len(marked))
	for _, file := range marked {
		pageIDs = append(pageIDs, file.PageID)
	}
	hearing.expect(pageIDs)
	for index := range marked {
		file := &marked[index]
		if file.PageID == "" {
			continue
		}
		file.Shut = !hearing.page(file.PageID) ||
			slices.ContainsFunc(columns[file.SourceID], func(id string) bool { return !hearing.cell(file.PageID, id) })
		if file.Shut && !hearing.onReport {
			file.PageID = ""
		}
	}
	return marked
}

// loadNotionMigrationFileColumns are the properties whose cells hold the files,
// by the files' IDs: a split property's are several.
func loadNotionMigrationFileColumns(app core.App, jobID string, files []storedNotionFileOutcome) (map[string][]string, error) {
	held := map[string][]string{}
	for _, file := range files {
		_, propertyID, _, inCell := notionImportPropertyFileTarget(file.SourceID)
		if !inCell || file.PageID == "" {
			continue
		}
		columns := []struct {
			SourceID string `db:"source_id"`
			NativeID string `db:"native_id"`
		}{}
		if err := app.DB().NewQuery(`
			SELECT [[mapping]].[[source_id]], [[mapping]].[[native_id]] FROM {{leafen_pages}} AS [[row]]
			JOIN {{leafen_database_properties}} AS [[property]] ON [[property]].[[data_source_id]]=[[row]].[[data_source_id]] AND [[property]].[[type]]={:files}
			JOIN {{leafen_notion_import_mappings}} AS [[mapping]] ON [[mapping]].[[native_id]]=[[property]].[[id]]
				AND [[mapping]].[[kind]]='property' AND [[mapping]].[[job_id]]={:jobId}
			WHERE [[row]].[[id]]={:row}
		`).Bind(dbx.Params{"row": file.PageID, "jobId": jobID, "files": graphValueTypeFiles}).All(&columns); err != nil {
			return nil, err
		}
		for _, column := range columns {
			_, notionID, _ := strings.Cut(column.SourceID, ":property:")
			notionID, _, _ = strings.Cut(notionID, ":") // a split's column
			if notionMigrationPropertyKey(notionID) == notionMigrationPropertyKey(propertyID) {
				held[file.SourceID] = append(held[file.SourceID], column.NativeID)
			}
		}
	}
	return held, nil
}

// notionMigrationFormatsLeftTold leaves each thing closed to those who hear it
// without its names, its page to point at.
func notionMigrationFormatsLeftTold(hearing *notionMigrationHearing, left []leafenMCPNotionFormatLeft) ([]leafenMCPNotionFormatLeft, error) {
	views, asked := map[string][2]string{}, []string{}
	for _, item := range left {
		if !slices.Contains(notionMigrationFormatsOfPages, item.Kind) && item.Kind != notionMigrationNumberDisplayLeft {
			asked = append(asked, item.ID)
		}
	}
	if len(asked) > 0 {
		encoded, err := json.Marshal(asked)
		if err != nil {
			return nil, err
		}
		held := []struct {
			ID     string `db:"id"`
			PageID string `db:"page_id"`
			Source string `db:"data_source_id"`
		}{}
		if err := hearing.app.DB().NewQuery(`
			SELECT [[id]], [[page_id]], [[data_source_id]] FROM {{leafen_database_views}} WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))
		`).Bind(dbx.Params{"ids": string(encoded)}).All(&held); err != nil {
			return nil, err
		}
		for _, view := range held {
			views[view.ID] = [2]string{view.PageID, view.Source}
		}
	}
	marked, pages := slices.Clone(left), make([]string, len(left))
	for index, item := range marked {
		switch item.Kind {
		case "page", notionMigrationDatabasePageLeft, "template":
			pages[index] = item.ID
		case "database", "rows":
			pages[index] = hearing.sourcePage(item.ID)
		case notionMigrationNumberDisplayLeft:
			pages[index] = hearing.sourcePage(hearing.propertySource(item.ID))
		default:
			pages[index] = views[item.ID][0]
		}
	}
	hearing.expect(pages)
	for index := range marked {
		item, page := &marked[index], pages[index]
		if item.Title == "" && item.Place == "" {
			continue // deleted since: no name is left to say
		}
		open := hearing.page(page)
		switch item.Kind {
		case "page", notionMigrationDatabasePageLeft, "template", "database", "rows":
		case notionMigrationNumberDisplayLeft:
			open, _ = hearing.property(item.ID)
		default:
			open = open && hearing.source(views[item.ID][1])
		}
		if open {
			continue
		}
		item.Title, item.Place, item.Closed = "", "", true
		if hearing.onReport {
			item.point = page
		}
	}
	return marked, hearing.err
}

// notionMigrationFormatsOfPages are the kinds whose ID is a page's, a
// template's or a data source's; the others' is a view's.
var notionMigrationFormatsOfPages = []string{"page", notionMigrationDatabasePageLeft, "template", "database", "rows"}

// notionMigrationLossesTold marks shut each place of a tool's losses on a page
// closed to those who hear it.
func notionMigrationLossesTold(hearing *notionMigrationHearing, losses []notionMigrationToolLoss) []notionMigrationToolLoss {
	marked := slices.Clone(losses)
	for index := range marked {
		marked[index].Here = slices.Clone(marked[index].Here)
		for at := range marked[index].Here {
			place := &marked[index].Here[at]
			place.Shut = place.PageID != "" && !hearing.page(place.PageID)
		}
	}
	return marked
}

// notionMigrationNotGivenTold marks shut each database and template the source
// no longer gives that is closed to those who hear it.
func notionMigrationNotGivenTold(hearing *notionMigrationHearing, items []notionMigrationNotGiven) []notionMigrationNotGiven {
	marked := slices.Clone(items)
	for index := range marked {
		item := &marked[index]
		item.Shut = item.Whole && !hearing.page(item.PageID) || item.Template && !hearing.page(cmpOr(item.Database, item.PageID))
	}
	return marked
}

// toldTo leaves out each pair with a page the person whose move it is can't
// open, and the names of the folders closed to those who hear them; the pages
// themselves are mentions, named to who opens them.
func (renamed notionMigrationRenamedPages) toldTo(hearing *notionMigrationHearing) notionMigrationRenamedPages {
	pageIDs := []string{}
	for _, page := range renamed.Pages {
		pageIDs = append(pageIDs, page.PageID, page.NewPageID)
	}
	hearing.expect(pageIDs)
	pages := []notionMigrationRenamedPage{}
	for _, page := range renamed.Pages {
		if !hearing.away && (!hearing.opened(page.PageID) || !hearing.opened(page.NewPageID)) {
			renamed.All--
			if renamed.Elsewhere[page.PageID] {
				renamed.Moved--
			}
			continue
		}
		if folder := renamed.Folders[page.PageID]; folder != "" && !hearing.page(folder) {
			page.Folder = ""
		}
		if folder := renamed.Folders[page.NewPageID]; folder != "" && !hearing.page(folder) {
			page.NewFolder = ""
		}
		pages = append(pages, page)
	}
	renamed.Pages = pages
	return renamed
}

// notionMigrationReportedAsTold are the properties the plan moved aside with
// which of them the report was told are closed to some: what one deleted for
// good, its rules with it, then goes by.
func notionMigrationReportedAsTold(reported, told []notionMigrationReportedProperty) []notionMigrationReportedProperty {
	marked := slices.Clone(reported)
	for index := range marked {
		for _, one := range told {
			if marked[index].DatabaseID == one.DatabaseID && marked[index].PropertyID == one.PropertyID {
				marked[index].Closed = one.Closed
			}
		}
	}
	return marked
}
