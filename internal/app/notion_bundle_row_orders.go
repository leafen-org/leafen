package app

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The order each view of a bundle's databases shows its rows in, which
// Leafen's Notion API doesn't give and the engine that reads the bundle
// through it can't bring: rows a person dragged into place, and the database's
// one order in a view made before views kept their own, or by another tool's
// bundle. A move brought every view newest first, so a Leafen file put under
// the pages of a workspace had its rows in another order than the same file
// put into a new one (2026-12-30: a table dragged 3 7 6 5 4 showed 7 6 5 4 3,
// and one kept 1 2 showed 2 1). The views take the bundle's order with its
// other settings (notion_bundle_settings.go), a view that keeps none of its
// own keeps none here, its rows at the places they have in the bundle, and the
// check compares what they show with what the bundle's do.
//
// A run again gives a view the bundle's order as it is now, unless its rows
// were moved here since the last run: then they stay as they stand here, and
// the rows the bundle has beside them go in after the row they follow there.

// notionBundleRowOrderVersion starts the key a view's order is remembered by.
const notionBundleRowOrderVersion = "row-order:"

// notionBundleRow is a row of a staged data source with what orders it, and
// the row it became.
type notionBundleRow struct {
	databaseRowPlaceRecord
	native string
}

// databaseRowPlaceRecord is what a row's place among its database's is told by.
type databaseRowPlaceRecord struct {
	ID       string `db:"id"`
	Position string `db:"position"`
	Created  int64  `db:"created"`
}

// loadDatabaseRowPlaces reads a data source's rows out of the trash.
func loadDatabaseRowPlaces(app core.App, dataSourceID string) ([]databaseRowPlaceRecord, error) {
	rows := []databaseRowPlaceRecord{}
	err := app.DB().NewQuery(`
		SELECT [[row]].[[id]], [[row]].[[position]], [[row]].[[created]] FROM {{leafen_database_rows}} AS [[row]]
		JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[row]].[[id]] AND [[page]].[[in_trash]] = FALSE
		WHERE ` + databaseSourceRowsSQL("[[row]]", "{:source}")).Bind(dbx.Params{"source": dataSourceID}).All(&rows)
	return rows, err
}

// databaseRowsShown is the rows, by their IDs, as a view of the order with no
// sort of its own shows them.
func databaseRowsShown(rows []databaseRowPlaceRecord, order databaseNaturalOrder) []string {
	type shownRow struct{ id, key string }
	shown := make([]shownRow, len(rows))
	for index, row := range rows {
		shown[index] = shownRow{row.ID, order.placeOf(storedDatabaseQueryRow{
			ID: row.ID, Position: row.Position, RowCreated: row.Created,
		}).sortKey()}
	}
	slices.SortStableFunc(shown, func(left, right shownRow) int { return strings.Compare(left.key, right.key) })
	ids := make([]string, len(shown))
	for index, row := range shown {
		ids[index] = row.id
	}
	return ids
}

// rows are a staged data source's rows out of the trash that moved, with what
// each became.
func (names *notionBundleNames) rows(dataSourceID string) ([]notionBundleRow, error) {
	if known, read := names.placed[dataSourceID]; read {
		return known, nil
	}
	staged, err := loadDatabaseRowPlaces(names.app, dataSourceID)
	if err != nil {
		return nil, err
	}
	shown, ids := make([]string, len(staged)), make([]string, len(staged))
	for index, row := range staged {
		if shown[index], err = names.shown(notionObjectIdentityRowPage, row.ID); err != nil {
			return nil, err
		}
		ids[index] = shown[index]
	}
	became := map[string]string{}
	if err := notionBundleIDBatch(ids, func(placeholders string, params dbx.Params) error {
		params["jobId"] = names.jobID
		found := []struct {
			SourceID string `db:"source_id"`
			NativeID string `db:"native_id"`
		}{}
		if err := names.app.DB().NewQuery(`
			SELECT [[source_id]], [[native_id]] FROM {{leafen_notion_import_mappings}}
			WHERE [[job_id]] = {:jobId} AND [[kind]] = 'row' AND [[source_id]] IN (` + placeholders + `)
		`).Bind(params).All(&found); err != nil {
			return err
		}
		for _, row := range found {
			became[row.SourceID] = row.NativeID
		}
		return nil
	}); err != nil {
		return nil, err
	}
	rows := make([]notionBundleRow, 0, len(staged))
	for index, row := range staged {
		if native := became[shown[index]]; native != "" {
			rows = append(rows, notionBundleRow{databaseRowPlaceRecord: row, native: native})
		}
	}
	names.placed[dataSourceID] = rows
	return rows, nil
}

// rowsShown is the rows of a staged data source that moved, by what they are
// here, as a view of the settings shows them there.
func (names *notionBundleNames) rowsShown(dataSourceID, config string) ([]string, error) {
	rows, err := names.rows(dataSourceID)
	if err != nil {
		return nil, err
	}
	staged, native := make([]databaseRowPlaceRecord, len(rows)), make(map[string]string, len(rows))
	for index, row := range rows {
		staged[index], native[row.ID] = row.databaseRowPlaceRecord, row.native
	}
	shown := databaseRowsShown(staged, parseDatabaseNaturalOrder(config))
	for index, id := range shown {
		shown[index] = native[id]
	}
	return shown, nil
}

// notionBundleViewShowsRows says whether a view shows rows one after another.
func notionBundleViewShowsRows(viewType string) bool {
	return viewType != graphViewTypeForm && viewType != graphViewTypeChart && viewType != graphViewTypeDashboard
}

// rowOrder is the order of its own a staged view of the settings has here:
// the rows it placed there, first, and the rest unplaced; or none, as there.
func (names *notionBundleNames) rowOrder(dataSourceID, config string) (databaseNaturalOrder, error) {
	staged := parseDatabaseNaturalOrder(config)
	if staged.Mode != databaseNaturalOrderPlaced {
		return staged, nil
	}
	rows, err := names.rows(dataSourceID)
	if err != nil {
		return staged, err
	}
	became := make(map[string]string, len(rows))
	for _, row := range rows {
		became[row.ID] = row.native
	}
	placed := []string{}
	for _, id := range staged.Order {
		if native := became[id]; native != "" {
			placed = append(placed, native)
		}
	}
	return databaseNaturalOrderOf(placed), nil
}

// notionBundleView is a view of a bundle's databases as it is staged.
type notionBundleView struct {
	ID           string `db:"id"`
	Name         string `db:"name"`
	Type         string `db:"type"`
	DataSourceID string `db:"data_source_id"`
	Config       string `db:"config"`
	Database     string `db:"database"`
}

func (names *notionBundleNames) views() ([]notionBundleView, error) {
	views := []notionBundleView{}
	err := names.app.DB().NewQuery(`
		SELECT [[view]].[[id]], [[view]].[[name]], [[view]].[[type]], [[view]].[[data_source_id]], [[view]].[[config]], [[source]].[[title]] AS [[database]]
		FROM {{leafen_database_views}} AS [[view]]
		JOIN {{leafen_data_sources}} AS [[source]] ON [[source]].[[id]] = [[view]].[[data_source_id]]
		WHERE [[view]].[[workspace_id]] = {:workspace} ORDER BY [[view]].[[data_source_id]], [[view]].[[position]], [[view]].[[id]]
	`).Bind(dbx.Params{"workspace": names.ids.stagingID}).All(&views)
	return views, err
}

// rowOrders gives each view that moved the order the bundle's shows its rows
// in, but the sprints' views, which have it with the rest of their settings
// (sprintView), and the rows a view shows by their places those places.
func (mover *notionBundleMover) rowOrders() error {
	views, err := mover.names.views()
	if err != nil {
		return err
	}
	whole, places := map[string]bool{}, []string{}
	for _, view := range mover.writtenViews {
		whole[view.native] = true
	}
	for _, view := range views {
		if notionBundleViewShowsRows(view.Type) && parseDatabaseNaturalOrder(view.Config).Mode == databaseNaturalOrderPosition &&
			!slices.Contains(places, view.DataSourceID) {
			places = append(places, view.DataSourceID)
		}
		native, err := mover.names.view(view.ID, view.DataSourceID)
		if err != nil {
			return err
		}
		if native == "" || whole[native] {
			continue
		}
		if err := mover.viewRowOrder(view, native); err != nil {
			return err
		}
	}
	if err := mover.names.save(); err != nil {
		return err
	}
	for _, dataSourceID := range places {
		if err := mover.names.placeRows(dataSourceID); err != nil {
			return err
		}
	}
	return nil
}

func (mover *notionBundleMover) viewRowOrder(view notionBundleView, native string) error {
	names := mover.names
	var pageID string
	if _, err := queryRow(names.app.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_database_views}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": native}), &pageID); err != nil || pageID == "" {
		return err
	}
	held, found, err := loadDatabaseViewRecord(names.app, pageID, native)
	if err != nil || !found {
		return err
	}
	config, err := json.Marshal(held.Config)
	if err != nil {
		return err
	}
	order, err := names.rowOrder(view.DataSourceID, view.Config)
	if err != nil {
		return err
	}
	version, err := names.rowOrderVersion(view)
	if err != nil {
		return err
	}
	last, err := version.last()
	if err != nil {
		return err
	}
	now := parseDatabaseNaturalOrder(string(config))
	if names.movedRowsHere(now, last) {
		if now.Mode != databaseNaturalOrderPlaced || order.Mode == databaseNaturalOrderNewest {
			return nil
		}
		if order.Mode == databaseNaturalOrderPosition {
			shown, err := names.rowsShown(view.DataSourceID, view.Config)
			if err != nil {
				return err
			}
			order = databaseNaturalOrderOf(shown)
		}
		stood := databaseNaturalOrderOf(slices.DeleteFunc(slices.Clone(order.Order), func(id string) bool { return !now.has(id) }))
		merged := databaseNaturalOrderOf(mergeViewRowOrder(stood, stood, order, now))
		if len(merged.Order) > max(importViewPlacedRowsMax, len(now.Order)) || slices.Equal(merged.Order, now.Order) {
			return nil
		}
		return names.orderView(pageID, native, held, merged)
	}
	if now.Mode != order.Mode || !slices.Equal(now.Order, order.Order) {
		if err := names.orderView(pageID, native, held, order); err != nil {
			return err
		}
	}
	if last == "" && order.Mode == databaseNaturalOrderNewest {
		return nil
	}
	return version.keep(notionBundleRowOrderHash(order), mover.now)
}

// orderView gives a view an order of its own, or none.
func (names *notionBundleNames) orderView(pageID, native string, held databaseViewAuthority, order databaseNaturalOrder) error {
	config := maps.Clone(held.Config)
	if config == nil {
		config = map[string]any{}
	}
	setNotionBundleViewOrder(config, order)
	encoded, err := json.Marshal(config)
	if err != nil {
		return err
	}
	return names.moved.apply(pageID, []graphOperation{{Kind: graphOperationKindUpsertView, View: &graphDatabaseView{
		ID: native, DataSourceID: held.DataSourceID, ContainerID: held.ContainerID, Type: held.Type, Name: held.Name, Position: held.Position, Config: encoded,
	}}})
}

func setNotionBundleViewOrder(config map[string]any, order databaseNaturalOrder) {
	switch order.Mode {
	case databaseNaturalOrderPosition:
		delete(config, databaseViewRowOrderKey)
	case databaseNaturalOrderPlaced:
		config[databaseViewRowOrderKey] = order.Order
	default:
		config[databaseViewRowOrderKey] = []string{}
	}
}

// notionBundlePlacedRows is how many rows one statement gives their places.
const notionBundlePlacedRows = 1000

// placeRows puts the rows of a staged data source at the places they have
// there, unless they stand in that order already.
func (names *notionBundleNames) placeRows(dataSourceID string) error {
	source, err := names.source(dataSourceID)
	if err != nil || source.Native == "" {
		return err
	}
	there, err := names.rowsShown(dataSourceID, `{}`)
	if err != nil {
		return err
	}
	rows, err := loadDatabaseRowPlaces(names.app, source.Native)
	if err != nil {
		return err
	}
	from := databaseNaturalOrderOf(there)
	if slices.Equal(there, slices.DeleteFunc(databaseRowsShown(rows, databaseNaturalOrder{}), func(id string) bool { return !from.has(id) })) {
		return nil
	}
	for placed := range slices.Chunk(names.placed[dataSourceID], notionBundlePlacedRows) {
		places := make([][2]string, len(placed))
		for index, row := range placed {
			places[index] = [2]string{row.native, row.Position}
		}
		encoded, err := json.Marshal(places)
		if err != nil {
			return err
		}
		if _, err := names.app.DB().NewQuery(`
			UPDATE {{leafen_database_rows}} SET [[position]] = json_extract([[placed]].[[value]], '$[1]')
			FROM json_each({:places}) AS [[placed]]
			WHERE {{leafen_database_rows}}.[[id]] = json_extract([[placed]].[[value]], '$[0]')
				AND {{leafen_database_rows}}.[[position]] != json_extract([[placed]].[[value]], '$[1]')
		`).Bind(dbx.Params{"places": string(encoded)}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// movedRowsHere says whether the rows of a view were put in an order here
// since the last run, whose own (last, its hash) a run remembers but for a
// view it left showing the newest first.
func (names *notionBundleNames) movedRowsHere(now databaseNaturalOrder, last string) bool {
	if last == "" {
		return names.moved.payload.MigrationRerunSince > 0 && now.Mode == databaseNaturalOrderPlaced
	}
	return notionBundleRowOrderHash(now) != last
}

func (names *notionBundleNames) rowOrderVersion(view notionBundleView) (notionBundleSettingVersion, error) {
	source, err := names.viewSource(view.ID, view.DataSourceID)
	return notionBundleSettingVersion{ids: names.ids, key: notionBundleRowOrderVersion + source}, err
}

func notionBundleRowOrderHash(order databaseNaturalOrder) string {
	return notionBundleSettingHash(order.Mode + "\n" + strings.Join(order.Order, "\n"))
}

// bundleRowOrders compares the order each view a bundle's became shows its
// rows in with the one the bundle's does, over the rows both hold.
func (v *notionMigrationVerifier) bundleRowOrders() error {
	bundle := struct {
		Connection string `db:"connection_id"`
		Staging    string `db:"staging_workspace_id"`
	}{}
	if found, err := queryRow(v.app.DB().NewQuery(`
		SELECT [[bundle]].[[connection_id]], [[bundle]].[[staging_workspace_id]] FROM {{leafen_bundle_import_sources}} AS [[bundle]]
		JOIN {{leafen_notion_migrations}} AS [[migration]] ON [[migration]].[[connection_id]] = [[bundle]].[[connection_id]]
		WHERE [[migration]].[[id]] = {:migration}
	`).Bind(dbx.Params{"migration": v.migrationID}), &bundle.Connection, &bundle.Staging); err != nil || !found || bundle.Staging == "" {
		return err
	}
	names, err := newNotionBundleNames(v.app, storedJob{ID: v.jobID},
		notionImportJobPayload{MigrationID: v.migrationID, ConnectionID: bundle.Connection},
		notionBundleIDs{app: v.app, connectionID: bundle.Connection, stagingID: bundle.Staging})
	if err != nil {
		return err
	}
	defer names.close()
	made := make(map[string]notionMigrationVerifyDifference, len(v.compared))
	for _, view := range v.compared {
		made[view.ID] = view
	}
	views, err := names.views()
	if err != nil {
		return err
	}
	here := map[string][]databaseRowPlaceRecord{}
	for _, view := range views {
		native, err := names.view(view.ID, view.DataSourceID)
		if err != nil {
			return err
		}
		difference, compared := made[native]
		if !compared || !notionBundleViewShowsRows(view.Type) {
			continue
		}
		if err := v.bundleRowOrder(names, view, difference, here); err != nil {
			return err
		}
	}
	return nil
}

func (v *notionMigrationVerifier) bundleRowOrder(
	names *notionBundleNames, view notionBundleView, difference notionMigrationVerifyDifference, here map[string][]databaseRowPlaceRecord,
) error {
	there, err := names.rowsShown(view.DataSourceID, view.Config)
	if err != nil {
		return err
	}
	var dataSourceID, config string
	if _, err := queryRow(v.app.DB().NewQuery(`SELECT [[data_source_id]], [[config]] FROM {{leafen_database_views}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": difference.ID}), &dataSourceID, &config); err != nil {
		return err
	}
	if _, read := here[dataSourceID]; !read {
		if here[dataSourceID], err = loadDatabaseRowPlaces(v.app, dataSourceID); err != nil {
			return err
		}
	}
	now := parseDatabaseNaturalOrder(config)
	order := databaseNaturalOrderOf(there)
	shown := slices.DeleteFunc(databaseRowsShown(here[dataSourceID], now), func(id string) bool { return !order.has(id) })
	held := databaseNaturalOrderOf(shown)
	there = slices.DeleteFunc(there, func(id string) bool { return !held.has(id) })
	if slices.Equal(there, shown) {
		return nil
	}
	version, err := names.rowOrderVersion(view)
	if err != nil {
		return err
	}
	last, err := version.last()
	if err != nil {
		return err
	}
	difference.Setting, difference.Reason = notionMigrationVerifySettingRowOrder, notionMigrationVerifyUnexplained
	if last == "" && now.Mode == databaseNaturalOrderPlaced || last != "" && notionBundleRowOrderHash(now) != last {
		difference.Reason = notionMigrationVerifyKeptAsChanged
	}
	standing := rowsLeftInOrder(databaseNaturalOrderOf(there), shown, func(string) bool { return true })
	difference.Notion, difference.Leafen = fmt.Sprint(len(there)), fmt.Sprint(len(standing))
	v.differ(difference)
	return nil
}
