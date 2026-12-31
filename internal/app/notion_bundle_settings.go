package app

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a bundle's databases have that Leafen's Notion API doesn't give, which
// the engine that moves the bundle's pages reads them through
// (notion_bundle_transport.go), a move takes from the workspace the bundle
// went into, once everything else is in and the templates are templates: how
// a database's pages are laid out, by the archive import's own rules
// (workspace_import_archive_page_layout.go), which of its properties they
// hide, its sub-items, dependencies and tasks
// (notion_bundle_task_features.go), the sprints its tasks run in
// (notion_bundle_sprints.go), the order its views show their rows in
// (notion_bundle_row_orders.go), its templates' schedules
// (notion_bundle_template_schedules.go), how its pages and databases look
// (notion_bundle_page_looks.go), what in it is verified
// (notion_bundle_verification.go) and what of it came in shut
// (notion_bundle_held_fields.go). A run again takes what the bundle
// changed since, unless it was changed here meanwhile: what the last
// run wrote is remembered by its hash beside the times of the bundle's pages
// (notion_bundle_versions.go). What stayed behind is told in the move's
// report with what the bundle's tool couldn't carry.

const notionMigrationStepBundleSettings = "bundle-settings"

// notionBundleMover brings a staged workspace's settings over in one turn.
type notionBundleMover struct {
	names         *notionBundleNames
	run           *notionMigrationRunPlan
	authorization workspaceAuthorization
	now           time.Time
	// What stayed behind, by what it is: the names of what has no page here, and
	// the pages here of the rest (notion_bundle_left_places.go).
	left   map[string][]string
	leftAt map[string]*workspaceBundleLoss
	// The views the sprints are run from that are as the bundle's.
	writtenViews []notionBundleWrittenView
}

// bringNotionBundleSettings brings what the staged workspace of a bundle's
// migration has beside what the engine read of it.
func bringNotionBundleSettings(txApp core.App, job storedJob, payload notionImportJobPayload) error {
	staging, err := notionBundleStagingID(txApp, payload.ConnectionID)
	if err != nil || staging == "" {
		return err
	}
	authorization, err := authorizeWorkspace(txApp, job.Owner, job.WorkspaceID, permissionWorkspaceWrite)
	if err != nil {
		return err
	}
	run, err := loadNotionMigrationRunPlan(txApp, job.Owner, payload)
	if err != nil {
		return err
	}
	names, err := newNotionBundleNames(txApp, job, payload,
		notionBundleIDs{app: txApp, connectionID: payload.ConnectionID, stagingID: staging})
	if err != nil {
		return err
	}
	defer names.close()
	mover := &notionBundleMover{names: names, run: run, authorization: authorization, now: time.Now(), left: map[string][]string{}, leftAt: map[string]*workspaceBundleLoss{}}
	for _, bring := range []func() error{
		mover.pageLayouts, mover.taskFeatures, mover.sprints, mover.rowOrders, mover.templates, mover.looks, mover.verifications, mover.broughtShut,
		mover.automationsNotTaken, mover.htmlAsFiles,
		func() error { return mover.topsNotTaken(payload.RootIDs) }, mover.trashNotTaken,
	} {
		if err := bring(); err != nil {
			return err
		}
	}
	return mover.tellLeft()
}

// topsNotTaken names what stands at the bundle's top that the move wasn't
// asked to take: one not chosen, or one a later bundle of a move that runs
// again has beside those the move began with.
func (mover *notionBundleMover) topsNotTaken(roots []string) error {
	app, taken := mover.names.app, map[string]bool{}
	for _, root := range roots {
		taken[notionScopeID(root)] = true
	}
	tops := []struct {
		ID        string `db:"id"`
		Title     string `db:"title"`
		Container string `db:"container"`
	}{}
	// A full-page database or a wiki is a root by its database.
	if err := app.DB().NewQuery(`
		SELECT [[page]].[[id]], [[page]].[[title]], CASE WHEN [[page]].[[kind]] = 'database' OR EXISTS (
				SELECT 1 FROM {{leafen_data_sources}} AS [[wiki]] WHERE [[wiki]].[[page_id]] = [[page]].[[id]] AND [[wiki]].[[wiki]] = 1)
			THEN COALESCE((SELECT [[container]].[[id]] FROM {{leafen_database_containers}} AS [[container]]
				WHERE [[container]].[[page_id]] = [[page]].[[id]]
				ORDER BY [[container]].[[kind]] = 'linked', [[container]].[[position]], [[container]].[[id]] LIMIT 1), '') ELSE '' END AS [[container]]
		FROM {{leafen_pages}} AS [[page]]
		WHERE [[page]].[[workspace]] = {:workspace} AND [[page]].[[parent_id]] = '' AND [[page]].[[data_source_id]] = ''
			AND [[page]].[[in_trash]] = FALSE AND ` + workspaceArchiveTargetPageSQL("[[page]]") + `
		ORDER BY [[page]].[[position]], [[page]].[[id]]
	`).Bind(dbx.Params{"workspace": mover.names.ids.stagingID}).All(&tops); err != nil {
		return err
	}
	for _, top := range tops {
		var shown string
		var err error
		if top.Container != "" {
			shown, err = mover.names.shown(notionObjectIdentityDatabase, top.Container)
		} else {
			shown, err = notionPagePublicID(app, top.ID)
		}
		if err != nil {
			return err
		}
		if !taken[notionScopeID(shown)] {
			mover.leave(notionBundleLeftTop, top.Title)
		}
	}
	return nil
}

// trashNotTaken names what is in the bundle's trash, which a move leaves in it
// as a move from Notion leaves Notion's: only a file put whole into an empty
// workspace brings its trash.
func (mover *notionBundleMover) trashNotTaken() error {
	trashed := []string{}
	if err := mover.names.app.DB().NewQuery(`
		SELECT [[page]].[[title]] FROM {{leafen_pages}} AS [[page]]
		WHERE [[page]].[[workspace]] = {:workspace} AND [[page]].[[in_trash]] = TRUE AND [[page]].[[data_source_id]] = ''
			AND NOT EXISTS (SELECT 1 FROM {{leafen_pages}} AS [[above]] WHERE [[above]].[[id]] = [[page]].[[parent_id]] AND [[above]].[[in_trash]] = TRUE)
		UNION ALL
		SELECT [[title]] FROM {{leafen_deleted_databases}} WHERE [[workspace_id]] = {:workspace}
		UNION ALL
		SELECT [[template]].[[name]] FROM {{leafen_database_toolbar_template_state}} AS [[state]]
		JOIN {{leafen_database_templates}} AS [[template]] ON [[template]].[[id]] = [[state]].[[template_id]]
		WHERE [[state]].[[workspace_id]] = {:workspace} AND [[state]].[[deleted_at]] != ''
	`).Bind(dbx.Params{"workspace": mover.names.ids.stagingID}).Column(&trashed); err != nil {
		return err
	}
	for _, title := range trashed {
		mover.leave(notionBundleLeftTrash, title)
	}
	return nil
}

// pageLayouts brings how the moved databases' pages are laid out.
func (mover *notionBundleMover) pageLayouts() error {
	app, ids := mover.names.app, mover.names.ids
	stored := []struct {
		ID     string `db:"id"`
		Title  string `db:"title"`
		Layout string `db:"layout"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[source]].[[id]], [[source]].[[title]], COALESCE([[layout]].[[layout]], '') AS [[layout]] FROM {{leafen_data_sources}} AS [[source]]
		LEFT JOIN {{leafen_database_page_layouts}} AS [[layout]] ON [[layout]].[[data_source_id]] = [[source]].[[id]]
		WHERE [[source]].[[workspace_id]] = {:workspace} ORDER BY [[source]].[[id]]
	`).Bind(dbx.Params{"workspace": ids.stagingID}).All(&stored); err != nil {
		return err
	}
	for _, held := range stored {
		source, err := mover.names.source(held.ID)
		if err != nil {
			return err
		}
		if source.Native == "" {
			continue
		}
		// A database the plan joins to another goes by that one's layout.
		if _, merged := mover.run.mergeTarget(source.Database); merged {
			if held.Layout != "" {
				if err := mover.leaveTable(notionBundleLeftLayoutJoined, source.Native, held.Title, 1, ""); err != nil {
					return err
				}
			}
			continue
		}
		if err := mover.propertySettings(held.ID, source); err != nil {
			return err
		}
		if err := mover.pageLayout(held.ID, held.Title, held.Layout, source); err != nil {
			return err
		}
	}
	return mover.names.save()
}

// pageLayout gives a moved database the layout the bundle's has.
func (mover *notionBundleMover) pageLayout(stagedID, title, raw string, source notionBundleSource) error {
	app := mover.names.app
	version := notionBundleSettingVersion{ids: mover.names.ids, key: "page-layout:" + source.Key}
	last, err := version.last()
	if err != nil {
		return err
	}
	current, err := storedDatabasePageLayoutText(app, source.Native)
	if err != nil {
		return err
	}
	switch {
	case last == "" && raw == "":
		return nil
	case last == "" && current != "", last != "" && notionBundleSettingHash(current) != last:
		// Laid out here already, or since the last run: it stays so.
		return nil
	case raw == "":
		// The bundle's went back to the original layout.
		if _, err := app.DB().NewQuery(`DELETE FROM {{leafen_database_page_layouts}} WHERE [[data_source_id]] = {:id}`).
			Bind(dbx.Params{"id": source.Native}).Execute(); err != nil {
			return err
		}
		return version.keep(notionBundleSettingHash(""), mover.now)
	}
	if err := mover.names.take(json.RawMessage(raw)); err != nil {
		return err
	}
	staged, err := workspaceImportArchivePageLayout(mover.names.held, json.RawMessage(raw))
	if err != nil {
		return err
	}
	if staged.Layout != nil {
		if err := mover.tabOptions(staged.Layout.Tabs, json.RawMessage(raw)); err != nil {
			return err
		}
	}
	pageID, err := notionMigrationDataSourcePage(app, source.Native)
	if err != nil {
		return err
	}
	places, err := publishWorkspaceArchivePageLayout(app, mover.authorization, source.Native, pageID, *staged, mover.now)
	if err != nil {
		return err
	}
	for _, place := range places {
		what, tab := notionBundleLeftLayoutUnread, ""
		if place.What == workspaceImportLeftOutPageLayoutTab {
			what, tab = notionBundleLeftLayoutTab, notionBundleTabName(place.Why)
		}
		if err := mover.leaveTable(what, source.Native, title, 1, tab); err != nil {
			return err
		}
	}
	if current, err = storedDatabasePageLayoutText(app, source.Native); err != nil {
		return err
	}
	return version.keep(notionBundleSettingHash(current), mover.now)
}

// tabOptions gives the options the layout's tabs name the IDs they have here.
func (mover *notionBundleMover) tabOptions(tabs []databasePageLayoutTab, raw json.RawMessage) error {
	var staged any
	if json.Unmarshal(raw, &staged) != nil {
		return nil
	}
	renamed, err := mover.names.optionNames(map[string]any{"layout": staged})
	if err != nil || len(renamed) == 0 {
		return err
	}
	for index, tab := range tabs {
		config := map[string]any{}
		if tab.View == nil || json.Unmarshal(tab.View.Config, &config) != nil {
			continue
		}
		encoded, err := json.Marshal(notionBundleRenameOptions(config, renamed, false))
		if err != nil {
			return err
		}
		tabs[index].View = &databasePageLayoutTabView{Type: tab.View.Type, Config: encoded}
	}
	return nil
}

// propertySettings gives the moved database's properties how their pages show
// them — always, while they hold a value, or not at all — and how their values
// look (notion_bundle_property_looks.go).
func (mover *notionBundleMover) propertySettings(stagedID string, source notionBundleSource) error {
	staged := []struct {
		ID     string `db:"id"`
		Type   string `db:"type"`
		Config string `db:"config"`
	}{}
	names := mover.names
	if err := names.app.DB().NewQuery(`
		SELECT [[id]], [[type]], [[config]] FROM {{leafen_database_properties}} WHERE [[data_source_id]] = {:source} AND [[type]] != 'title' ORDER BY [[id]]
	`).Bind(dbx.Params{"source": stagedID}).All(&staged); err != nil {
		return err
	}
	pageID, err := notionMigrationDataSourcePage(names.app, source.Native)
	if err != nil {
		return err
	}
	records, err := loadDatabasePropertyRecords(names.app, pageID)
	if err != nil {
		return err
	}
	operations := []graphOperation{}
	for _, property := range staged {
		config := map[string]any{}
		if json.Unmarshal([]byte(property.Config), &config) != nil {
			continue
		}
		native, err := names.property(source, stagedID, property.ID)
		if err != nil {
			return err
		}
		held, moved := records[native]
		if !moved || held.DataSourceID != source.Native {
			continue
		}
		next := maps.Clone(held.Config)
		if next == nil {
			next = map[string]any{}
		}
		version := notionBundleSettingVersion{ids: names.ids, key: "page-property:" + source.Key + ":" + property.ID}
		last, err := version.last()
		if err != nil {
			return err
		}
		want, shown, changed := mcpPropertyVisibility(config), mcpPropertyVisibility(held.Config), false
		if last == "" && want != "show" && shown == "show" || last != "" && shown == last {
			if changed = want != shown; changed {
				next["hideInPagePanel"], next["hideWhenEmpty"] = want == "hide", want == "hide_if_empty"
			}
			if err := version.keep(want, mover.now); err != nil {
				return err
			}
		}
		if property.Type == held.Type {
			looked, err := mover.propertyLook(source.Key+":"+property.ID, held.Type, config, next)
			if err != nil {
				return err
			}
			changed = changed || looked
		}
		if !changed {
			continue
		}
		encoded, err := json.Marshal(next)
		if err != nil {
			return err
		}
		operations = append(operations, graphOperation{Kind: graphOperationKindUpsertProperty, Property: &graphProperty{
			ID: native, DataSourceID: held.DataSourceID, Type: held.Type, Name: held.Name, Position: held.Position, Config: encoded,
		}})
	}
	if len(operations) == 0 {
		return nil
	}
	return names.moved.apply(pageID, operations)
}

// notionBundleSettingVersion remembers what the last run wrote of a setting.
type notionBundleSettingVersion struct {
	ids notionBundleIDs
	key string
}

func (version notionBundleSettingVersion) last() (string, error) {
	var hash string
	err := version.ids.app.DB().NewQuery(`
		SELECT [[content_hash]] FROM {{leafen_bundle_import_versions}} WHERE [[connection_id]] = {:connection} AND [[object_id]] = {:key}
	`).Bind(dbx.Params{"connection": version.ids.connectionID, "key": version.key}).Row(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return hash, err
}

func (version notionBundleSettingVersion) keep(hash string, now time.Time) error {
	_, err := version.ids.app.DB().NewQuery(`
		INSERT OR REPLACE INTO {{leafen_bundle_import_versions}} ([[connection_id]], [[object_id]], [[content_hash]], [[edited]])
		VALUES ({:connection}, {:key}, {:hash}, {:edited})
	`).Bind(dbx.Params{"connection": version.ids.connectionID, "key": version.key, "hash": hash,
		"edited": now.UTC().Format(time.RFC3339Nano)}).Execute()
	return err
}

func notionBundleSettingHash(text string) string {
	digest := sha256.Sum256([]byte(text))
	return hex.EncodeToString(digest[:])
}

// storedDatabasePageLayoutText is a data source's layout as it is stored, ""
// for the original one.
func storedDatabasePageLayoutText(app core.App, dataSourceID string) (string, error) {
	var layout string
	err := app.DB().NewQuery(`SELECT [[layout]] FROM {{leafen_database_page_layouts}} WHERE [[data_source_id]] = {:id}`).
		Bind(dbx.Params{"id": dataSourceID}).Row(&layout)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return layout, err
}
