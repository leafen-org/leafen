package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// pageHistoryVersionDatabases lists the databases a version holds, inline
// and full-page, in the page's order and by their names now, as the
// restore names the databases it keeps as they are; an
// inline one with its table at the version's time. One the page doesn't hold
// now reads as changed, as restoring the databases brings it back (an
// inline and a full-page database moved to the trash since count among the
// databases to restore). A linked view is named Linked: the restore
// neither counts nor names it among the databases, and leaves it as it is
// now without them. Each is named as readerID reads its name, and a full-page
// one closed to them left out.
func pageHistoryVersionDatabases(app core.App, readerID string, version pageHistoryVersionHeld) ([]pageHistoryDatabaseWire, error) {
	pageID, state, metadata, now := version.PageID, version.State, version.Then, version.Now
	then := version.rowsThen()
	databases := []pageHistoryDatabaseWire{}
	seen := map[string]struct{}{}
	// The page's databases as they are now, read for the first inline one.
	var nowStates map[string]pageHistoryDatabaseState
	var walk func(parentID string) error
	walk = func(parentID string) error {
		order, err := structuralOrder(state.Structural, parentID)
		if err != nil {
			return err
		}
		for _, id := range order {
			if _, done := seen[id]; done {
				continue
			}
			seen[id] = struct{}{}
			entry, found := metadata[id]
			if !found {
				continue
			}
			database, ok, err := pageHistoryDatabaseOf(app, id, entry)
			if err != nil {
				return err
			}
			_, held := now[id]
			if ok && !database.FullPage {
				sourceID := database.DataSourceID
				// Its name then, which its preview shows and marks a rename of; Title, its name now, names it in a restore.
				if source := state.Databases[sourceID].Source; source != nil && source.Title != database.Title {
					database.VersionTitle = source.Title
				}
				if err := fillPageHistoryDatabaseTable(app, &database, sourceID, state.Databases[sourceID], then); err != nil {
					return err
				}
				if database.Sources, err = pageHistoryDatabaseSources(app, id, entry); err != nil {
					return err
				}
				if err := fillPageHistoryDatabaseSourceTables(app, pageID, &database, state.Databases, then); err != nil {
					return err
				}
				// Its tabs as the version kept them, else (kept before views were) as they are now.
				orders := map[string]databaseNaturalOrder{}
				if views, kept := pageHistoryVersionViews(id, entry, state.Databases, orders); kept {
					database.Views = views
				} else if database.Views, err = pageHistoryDatabaseViews(app, id, orders); err != nil {
					return err
				}
				gone := pageHistoryGoneSources(entry)
				database.Views = slices.DeleteFunc(database.Views, func(view pageHistoryDatabaseViewWire) bool { return slices.Contains(gone, view.DataSourceID) })
				if err := fillPageHistoryRowOrders(app, &database, orders); err != nil {
					return err
				}
				if nowStates == nil {
					owner, err := pageHistoryDatabaseOwner(app, pageID)
					if err != nil {
						return err
					}
					if nowStates, err = loadPageHistoryDatabaseStates(app, owner, pageID); err != nil {
						return err
					}
				}
				// Away from the page now, restoring it brings it back: it changes.
				if held {
					if database.Unchanged, err = pageHistoryDatabaseUnchanged(
						app, database, sourceID, state.Databases[sourceID], nowStates[sourceID],
					); err != nil {
						return err
					}
					database.Unchanged = database.Unchanged && pageHistoryDatabaseMembersUnchanged(entry, now[id])
					if database.Unchanged {
						if database.Unchanged, err = pageHistoryDatabaseOtherSourcesUnchanged(
							app, entry, database, state.Databases, nowStates, then,
						); err != nil {
							return err
						}
					}
				}
			}
			if ok {
				databases = append(databases, database)
			}
			if err := walk(id); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(""); err != nil {
		return nil, err
	}
	// The databases the page holds now that the version doesn't, which the
	// restore keeps or, with the databases restored too, removes.
	if version.Structure != nil {
		later, err := pageHistoryLaterDatabases(app, version.Structure, now, metadata)
		if err != nil {
			return nil, err
		}
		databases = append(databases, later...)
	}
	names, closer := newListedNames(), readerCloser(app, readerID)
	entryOf := func(blockID string) structuralBlockMetadata {
		if entry, held := metadata[blockID]; held {
			return entry
		}
		return now[blockID]
	}
	// A full-page database closed to the reader is left out, as its line in
	// the version's body is: named, it told a page's readers what a database
	// moved away from them is called now.
	databases = slices.DeleteFunc(databases, func(database pageHistoryDatabaseWire) bool {
		return database.FullPage && closer()(pageBlockMention, mapString(entryOf(database.BlockID).Content, "childPageId")) != mentionOpens
	})
	for index := range databases {
		database := &databases[index]
		entry := entryOf(database.BlockID)
		if database.FullPage {
			names.page(mapString(entry.Content, "childPageId"), &database.Title)
			continue
		}
		sourceID := database.DataSourceID
		// A linked one's source may stand on a page closed to the reader, who
		// reads neither its name nor its sources' there.
		if database.Linked && !closer()("database", notionMarkdownDataSourceAddress+sourceID).opens() {
			database.Title, database.VersionTitle, database.Sources = "", "", nil
			continue
		}
		names.source(sourceID, &database.Title)
		for position := range database.Sources {
			names.source(database.Sources[position].DataSourceID, &database.Sources[position].Title)
		}
		// Its name then, by the formatting it had then.
		if source := state.Databases[sourceID].Source; source != nil && database.VersionTitle != "" {
			database.VersionTitle = databaseNameAsRead(closer, source.Title, decodeStoredTextSpans(source.TitleSpans))
		}
	}
	names.asRead(app, readerID)
	return databases, nil
}

// pageHistoryDatabaseUnchanged is whether an inline database's source reads
// now as a version left it: its name, properties and views as the restore
// reads them (pageHistoryDatabaseStatesSame), and its rows with their
// values, so restoring it would change nothing.
// The restore asks about a page's databases only then (no option for a
// version whose table is the one now, the option for one whose rows read
// otherwise). A table with more rows than a
// preview reads is not known to be the same, and counts as changed; the
// rows now are read only as many as the version had and one more, as a
// row past those already tells it changed.
func pageHistoryDatabaseUnchanged(
	app core.App, then pageHistoryDatabaseWire, sourceID string, thenState, nowState pageHistoryDatabaseState,
) (bool, error) {
	if then.HasMoreRows {
		return false, nil
	}
	if !pageHistoryDatabaseStatesSame(thenState, nowState) {
		return false, nil
	}
	now := pageHistoryDatabaseWire{BlockID: then.BlockID, Linked: then.Linked}
	if err := fillPageHistoryDatabaseTableRows(app, &now, sourceID, nowState, pageHistoryRowsNow(), len(then.Rows)); err != nil {
		return false, err
	}
	if now.HasMoreRows {
		return false, nil
	}
	left, leftErr := json.Marshal(then.Rows)
	right, rightErr := json.Marshal(now.Rows)
	if leftErr != nil || rightErr != nil {
		return false, errors.Join(leftErr, rightErr)
	}
	return string(left) == string(right), nil
}

// pageHistoryDatabaseMembersUnchanged is whether a database holds the sources
// it held then, as its own and as linked tabs, and has the same of them in
// the trash. One that owned a source then that another database owns now
// reads as changed: restored, it shows that source's tabs of then again, as
// it does those of one sent to the trash since.
func pageHistoryDatabaseMembersUnchanged(then, now structuralBlockMetadata) bool {
	before, readBefore := pageHistoryDatabaseContent(then)
	after, readAfter := pageHistoryDatabaseContent(now)
	return readBefore && readAfter && slices.Equal(before.ownDataSourceIDs(), after.ownDataSourceIDs()) &&
		maps.Equal(before.linkedSourceContainers(), after.linkedSourceContainers()) &&
		sameListed(then, now, databaseTrashedSourcesField) && sameListed(then, now, databaseTrashedWithViewsField)
}

// sameListed is whether two contents of a database's block list the same
// sources under a field, in whatever order they went there.
func sameListed(then, now structuralBlockMetadata, field string) bool {
	before, after := storedDatabaseListedSources(then.Content, field), storedDatabaseListedSources(now.Content, field)
	slices.Sort(before)
	slices.Sort(after)
	return slices.Equal(before, after)
}

// pageHistoryDatabaseOtherSourcesUnchanged is whether each source a database
// owned then past the one whose table it draws reads now as the version left it, as the first
// is read (pageHistoryDatabaseUnchanged): its name, properties and views, and
// its rows with their values, from its table then (Sources). A restore with
// the databases takes every source's rows back, so a database whose second
// source alone had a row renamed since counts among those it restores.
func pageHistoryDatabaseOtherSourcesUnchanged(
	app core.App, entry structuralBlockMetadata, database pageHistoryDatabaseWire,
	thenStates, nowStates map[string]pageHistoryDatabaseState, at *pageHistoryThen,
) (bool, error) {
	content, read := pageHistoryDatabaseContent(entry)
	if !read {
		return false, nil
	}
	others := slices.DeleteFunc(content.ownDataSourceIDs(), func(id string) bool { return id == database.DataSourceID })
	// Their names, properties and views first, which read no rows.
	for _, sourceID := range others {
		if !pageHistoryDatabaseStatesSame(thenStates[sourceID], nowStates[sourceID]) {
			return false, nil
		}
	}
	for _, sourceID := range others {
		index := slices.IndexFunc(database.Sources, func(source pageHistoryDatabaseWire) bool { return source.DataSourceID == sourceID })
		then := pageHistoryDatabaseWire{}
		if index >= 0 {
			then = database.Sources[index]
		} else if err := fillPageHistoryDatabaseTable(app, &then, sourceID, thenStates[sourceID], at); err != nil {
			return false, err
		}
		unchanged, err := pageHistoryDatabaseUnchanged(app, then, sourceID, thenStates[sourceID], nowStates[sourceID])
		if err != nil || !unchanged {
			return false, err
		}
	}
	return true, nil
}

func pageHistoryDatabaseContent(entry structuralBlockMetadata) (databaseContainerBlockContent, bool) {
	encoded, err := json.Marshal(entry.Content)
	if err != nil {
		return databaseContainerBlockContent{}, false
	}
	content, err := parseDatabaseContainerBlockContent(encoded)
	return content, err == nil
}

func pageHistoryLaterDatabases(
	app core.App, current *crdt.Doc, now, then map[string]structuralBlockMetadata,
) ([]pageHistoryDatabaseWire, error) {
	order, err := structuralOrder(current, "")
	if err != nil {
		return nil, err
	}
	later := []pageHistoryDatabaseWire{}
	for _, id := range order {
		if _, there := then[id]; there {
			continue
		}
		database, ok, err := pageHistoryDatabaseOf(app, id, now[id])
		if err != nil {
			return nil, err
		}
		if ok && !database.FullPage {
			if database.Sources, err = pageHistoryDatabaseSources(app, id, now[id]); err != nil {
				return nil, err
			}
		}
		if ok {
			database.Later = true
			later = append(later, database)
		}
	}
	return later, nil
}

func pageHistoryDatabaseOf(
	app core.App, blockID string, entry structuralBlockMetadata,
) (pageHistoryDatabaseWire, bool, error) {
	switch entry.Type {
	case graphBlockTypeInlineDatabase:
		sourceID, _ := entry.Content["dataSourceId"].(string)
		// Its first of those it showed: the block names one in the trash still.
		if content, read := pageHistoryDatabaseContent(entry); read && len(pageHistoryGoneSources(entry)) > 0 {
			sourceID = pageHistoryShownSources(entry, content)[0]
		}
		title := ""
		err := app.DB().NewQuery(`SELECT [[title]] FROM {{leafen_data_sources}} WHERE [[id]]={:id}`).
			Bind(dbx.Params{"id": sourceID}).Row(&title)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return pageHistoryDatabaseWire{}, false, err
		}
		linked, _ := entry.Content["linkedDatabaseSource"].(bool)
		return pageHistoryDatabaseWire{BlockID: blockID, DataSourceID: sourceID, Title: title, Linked: linked}, true, nil
	case graphBlockTypeChildPage, graphBlockTypeChildDatabase:
		target, _ := entry.Content["childPageId"].(string)
		if target == "" {
			return pageHistoryDatabaseWire{}, false, nil
		}
		page, err := app.FindRecordById(pagesCollection, target)
		if errors.Is(err, sql.ErrNoRows) {
			return pageHistoryDatabaseWire{}, false, nil
		}
		if err != nil || !isFullPageDatabase(page) {
			return pageHistoryDatabaseWire{}, false, err
		}
		return pageHistoryDatabaseWire{BlockID: blockID, Title: page.GetString("title"), FullPage: true}, true, nil
	}
	return pageHistoryDatabaseWire{}, false, nil
}

// pageHistoryDatabaseViews names a database block's view tabs now in their
// order, each with the source it shows, which a full-page database's preview
// shows over its table, and an inline one of several sources or views over
// the table of the tab chosen: those of a version that kept none of the block's
// (pageHistoryVersionViews).
func pageHistoryDatabaseViews(app core.App, blockID string, orders map[string]databaseNaturalOrder) ([]pageHistoryDatabaseViewWire, error) {
	stored := []struct {
		ID       string `db:"id"`
		Name     string `db:"name"`
		Type     string `db:"type"`
		Config   string `db:"config"`
		SourceID string `db:"data_source_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[view]].[[id]], [[view]].[[name]], [[view]].[[type]], [[view]].[[config]], [[view]].[[data_source_id]]
		FROM {{leafen_database_container_views}} AS [[membership]]
		JOIN {{leafen_database_views}} AS [[view]] ON [[view]].[[id]] = [[membership]].[[view_id]]
		WHERE [[membership]].[[container_id]] = {:containerId}
		ORDER BY [[membership]].[[position]], [[membership]].[[view_id]] LIMIT 64
	`).Bind(dbx.Params{"containerId": blockID}).All(&stored); err != nil {
		return nil, err
	}
	views := make([]pageHistoryDatabaseViewWire, 0, len(stored))
	for _, view := range stored {
		// A widget reads under its dashboard, not as a tab of its own.
		if dashboardWidgetOwner([]byte(view.Config)) != "" {
			continue
		}
		orders[view.ID] = parseDatabaseNaturalOrder(view.Config)
		views = append(views, pageHistoryDatabaseViewWire{
			ID: view.ID, Name: view.Name, Type: view.Type, PropertyWidths: pageHistoryViewPropertyWidths(view.Config),
			DataSourceID: view.SourceID, Display: pageHistoryViewDisplay(view.Config),
		})
	}
	return views, nil
}

// pageHistoryViewPropertyWidths reads the column widths a view was set to,
// which a version's table is drawn with as the view draws it.
func pageHistoryViewPropertyWidths(config string) map[string]float64 {
	parsed := struct {
		PropertyWidths map[string]any `json:"propertyWidths"`
	}{}
	if json.Unmarshal([]byte(config), &parsed) != nil || len(parsed.PropertyWidths) == 0 {
		return nil
	}
	widths := map[string]float64{}
	for id, value := range parsed.PropertyWidths {
		if width, ok := value.(float64); ok && width > 0 {
			widths[id] = width
		}
	}
	if len(widths) == 0 {
		return nil
	}
	return widths
}

// pageHistoryViewDisplayKeys are the settings of a view that say how it lays
// its rows out, which a version's preview draws it by as the view draws it:
// a table's, a list's, a board's, a gallery's, a calendar's and a timeline's shown
// properties and their order; a board's grouping and its groups' order,
// those it hides or keeps shown and how a date's or a number's groups run; the dates a
// calendar or a timeline places its rows by and how it shows them; its
// cards' size and preview and its columns' colors; and the rows it keeps and
// their order, its filters and sorts. Anything else it keeps stays out.
var pageHistoryViewDisplayKeys = []string{
	"visibleProperties", "visiblePropertyIds", "hiddenProperties", "propertyOrder", "notionViewId", "notionPropertySettings",
	"groupBy", "groupByMode", "hiddenGroups", "shownGroups", "groupSort", "groupOrder", "keptGroups", "hideEmptyGroups", "noValueAt",
	"dateGroupBy", "startDayOfWeek", "textGroupBy", "numberGroupBy", "numberGroupRange",
	"boardColumnColors", "cardSize", "cardLayout", "showPageIcons", "wrap", "coverProperty",
	"calendarBy", "showWeekends", "calendarWrapTitles", "timelineBy", "timelineEndBy", "timelineZoom",
	"filters", "filterConjunction", "filterGroup", "sorts",
}

// pageHistoryViewDisplay reads a view's layout settings (pageHistoryViewDisplayKeys).
func pageHistoryViewDisplay(config string) map[string]any {
	parsed := map[string]any{}
	if json.Unmarshal([]byte(config), &parsed) != nil {
		return nil
	}
	display := map[string]any{}
	for _, key := range pageHistoryViewDisplayKeys {
		if value, ok := parsed[key]; ok && value != nil {
			display[key] = value
		}
	}
	if len(display) == 0 {
		return nil
	}
	return display
}
