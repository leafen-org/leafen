package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a move made of what its bundle holds, by the name each has in the
// workspace the bundle went into. The engine keeps what it made by the IDs
// it was shown (notion_bundle_transport.go); a setting its API doesn't give
// — a database's page layout — names things by the staged workspace's own,
// so each is looked up through the ID it was shown as. The names found are
// put where an archive import keeps its own (the mappings table of
// workspace_import_archive_stage.go), for its rules to read them
// (workspace_import_archive_references.go).

type notionBundleNames struct {
	app     core.App
	jobID   string
	ids     notionBundleIDs
	moved   *notionMigrationFormatsMatcher
	held    *sql.DB
	sources map[string]notionBundleSource
	// Each staged data source's properties here, by their staged names.
	properties map[string]map[string]string
	// Each staged data source's rows that moved (notion_bundle_row_orders.go).
	placed map[string][]notionBundleRow
}

// notionBundleSource is a staged data source: the key the engine staged its
// properties under, the data source here it became, "" when it didn't move,
// and its database's shown ID.
type notionBundleSource struct {
	Key, Native, Database string
}

// notionBundleStagingID is the workspace a connection's bundle went into,
// "" for a connection to Notion.
func notionBundleStagingID(app core.App, connectionID string) (string, error) {
	var staging string
	err := app.DB().NewQuery(`SELECT [[staging_workspace_id]] FROM {{leafen_bundle_import_sources}} WHERE [[connection_id]] = {:id}`).
		Bind(dbx.Params{"id": connectionID}).Row(&staging)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return staging, err
}

func newNotionBundleNames(app core.App, job storedJob, payload notionImportJobPayload, ids notionBundleIDs) (*notionBundleNames, error) {
	held, err := sql.Open("sqlite", "file::memory:")
	if err != nil {
		return nil, err
	}
	// One connection: each has a memory of its own.
	held.SetMaxOpenConns(1)
	// No door is settled here (settleBroughtGate): what is moved came through it
	// into the workspace it is moved from, and names nothing outside that by now.
	if _, err := held.Exec(`
		CREATE TABLE mappings (source_id TEXT NOT NULL, target_id TEXT NOT NULL, kind TEXT NOT NULL, PRIMARY KEY (kind, source_id));
		CREATE TABLE files (source_id TEXT PRIMARY KEY, target_id TEXT NOT NULL);
		` + broughtGateTable + workspaceImportArchivePeopleTable); err != nil {
		held.Close()
		return nil, err
	}
	return &notionBundleNames{
		app: app, jobID: job.ID, ids: ids, held: held,
		sources: map[string]notionBundleSource{}, properties: map[string]map[string]string{}, placed: map[string][]notionBundleRow{},
		moved: &notionMigrationFormatsMatcher{app: app, job: job, payload: payload, batches: map[string]*structuralMutationBatch{}},
	}, nil
}

func (names *notionBundleNames) close() {
	_ = names.held.Close()
}

// save writes the changes made through moved so far, for what comes after to
// find them in place.
func (names *notionBundleNames) save() error {
	err := saveStructuralMutationBatches(names.app, names.moved.job.Owner, names.moved.batches)
	names.moved.batches = map[string]*structuralMutationBatch{}
	return err
}

// shown is the ID the engine was shown for one of the staged workspace's.
func (names *notionBundleNames) shown(kind, id string) (string, error) {
	return notionCompatibleObjectID(kind, "bundle:"+names.ids.connectionID, id)
}

// source is what a staged data source became.
func (names *notionBundleNames) source(id string) (notionBundleSource, error) {
	if known, found := names.sources[id]; found {
		return known, nil
	}
	var container string
	err := names.app.DB().NewQuery(`
		SELECT [[container]].[[id]] FROM {{leafen_database_container_sources}} AS [[member]]
		JOIN {{leafen_database_containers}} AS [[container]] ON [[container]].[[id]] = [[member]].[[container_id]] AND [[container]].[[kind]] = 'source'
		WHERE [[member]].[[data_source_id]] = {:source} AND [[member]].[[source_container_id]] = '' AND [[container]].[[workspace_id]] = {:workspace}
		LIMIT 1
	`).Bind(dbx.Params{"source": id, "workspace": names.ids.stagingID}).Row(&container)
	if errors.Is(err, sql.ErrNoRows) {
		names.sources[id] = notionBundleSource{}
		return notionBundleSource{}, nil
	}
	if err != nil {
		return notionBundleSource{}, err
	}
	database, err := names.shown(notionObjectIdentityDatabase, container)
	if err != nil {
		return notionBundleSource{}, err
	}
	own, err := names.shown(notionObjectIdentityDataSource, id)
	if err != nil {
		return notionBundleSource{}, err
	}
	whole, err := names.moved.mapped(database, "data_source")
	if err != nil {
		return notionBundleSource{}, err
	}
	// A database of several stages each source under a key of its own, the
	// first's properties under the database's (notion_import_data_sources.go).
	found := notionBundleSource{Key: notionImportDataSourceKey(database, own), Database: database}
	if found.Native, err = names.moved.mapped(found.Key, "data_source"); err != nil {
		return notionBundleSource{}, err
	}
	several := 0
	if err := names.app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_notion_import_sources}}
		WHERE [[job_id]] = {:jobId} AND [[parent_source_id]] = {:database} AND [[kind]] = 'database'
	`).Bind(dbx.Params{"jobId": names.jobID, "database": database}).Row(&several); err != nil {
		return notionBundleSource{}, err
	}
	if found.Native == whole || found.Native == "" && several == 0 {
		found.Key, found.Native = database, whole
	}
	names.sources[id] = found
	return found, nil
}

// take looks up each of the things of the staged workspace the values name,
// so the archive import's rules find the ones that moved.
func (names *notionBundleNames) take(values ...any) error {
	candidates := []string{}
	for _, value := range values {
		notionBundleNamed(value, func(text string) {
			if workspaceImportArchiveIDShaped(text) {
				candidates = append(candidates, text)
			}
		})
	}
	return notionBundleIDBatch(uniqueStrings(candidates), func(placeholders string, params dbx.Params) error {
		params["workspace"] = names.ids.stagingID
		rows := []struct {
			Kind   string `db:"kind"`
			ID     string `db:"id"`
			Source string `db:"source"`
		}{}
		if err := names.app.DB().NewQuery(`
			SELECT 'dataSource' AS [[kind]], [[id]], [[id]] AS [[source]] FROM {{leafen_data_sources}}
			WHERE [[workspace_id]] = {:workspace} AND [[id]] IN (` + placeholders + `)
			UNION ALL
			SELECT 'property', [[property]].[[id]], [[property]].[[data_source_id]] FROM {{leafen_database_properties}} AS [[property]]
			JOIN {{leafen_data_sources}} AS [[source]] ON [[source]].[[id]] = [[property]].[[data_source_id]] AND [[source]].[[workspace_id]] = {:workspace}
			WHERE [[property]].[[id]] IN (` + placeholders + `)
			UNION ALL
			SELECT 'row', [[id]], [[data_source_id]] FROM {{leafen_database_rows}}
			WHERE [[workspace_id]] = {:workspace} AND [[id]] IN (` + placeholders + `)
			UNION ALL
			SELECT 'page', [[id]], '' FROM {{leafen_pages}}
			WHERE [[workspace]] = {:workspace} AND [[data_source_id]] = '' AND [[id]] IN (` + placeholders + `)
			UNION ALL
			SELECT 'view', [[id]], [[data_source_id]] FROM {{leafen_database_views}}
			WHERE [[workspace_id]] = {:workspace} AND [[id]] IN (` + placeholders + `)
		`).Bind(params).All(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			native, kind, err := names.became(row.Kind, row.ID, row.Source)
			if err != nil {
				return err
			}
			if native == "" {
				continue
			}
			if _, err := names.held.Exec(`INSERT OR IGNORE INTO mappings (source_id, target_id, kind) VALUES (?, ?, ?)`, row.ID, native, kind); err != nil {
				return err
			}
		}
		return nil
	})
}

// became is what a staged data source, property, row, page or view became
// here, "" when it didn't move, and its kind as an archive import names it.
func (names *notionBundleNames) became(kind, id, dataSourceID string) (string, string, error) {
	switch kind {
	case "page":
		page, err := names.page(id)
		return page, workspaceExportItemPage, err
	case "view":
		view, err := names.view(id, dataSourceID)
		return view, workspaceExportItemView, err
	case "row":
		shown, err := names.shown(notionObjectIdentityRowPage, id)
		if err != nil {
			return "", "", err
		}
		native, err := names.moved.mapped(shown, "row")
		return native, workspaceExportItemRow, err
	}
	source, err := names.source(dataSourceID)
	if err != nil || source.Native == "" {
		return "", "", err
	}
	if kind == "dataSource" {
		return source.Native, workspaceExportItemDataSource, nil
	}
	property, err := names.property(source, dataSourceID, id)
	return property, workspaceExportItemProperty, err
}

// page is what a staged page became: by its own ID, or by its database's for
// the page a database fills (notionDatabaseRootPageSourceID).
func (names *notionBundleNames) page(id string) (string, error) {
	shown, err := notionPagePublicID(names.app, id)
	if err != nil {
		return "", err
	}
	if native, err := names.moved.mapped(shown, "page"); err != nil || native != "" {
		return native, err
	}
	var container string
	if _, err := queryRow(names.app.DB().NewQuery(`
		SELECT [[container]].[[id]] FROM {{leafen_database_containers}} AS [[container]]
		JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[container]].[[page_id]] AND [[page]].[[kind]] = 'database'
		WHERE [[container]].[[page_id]] = {:id} ORDER BY [[container]].[[kind]] = 'linked', [[container]].[[position]], [[container]].[[id]] LIMIT 1
	`).Bind(dbx.Params{"id": id}), &container); err != nil || container == "" {
		return "", err
	}
	if shown, err = names.shown(notionObjectIdentityDatabase, container); err != nil {
		return "", err
	}
	return names.moved.mapped(notionDatabaseRootPageSourceID(shown), "page")
}

// view is what a staged view became.
func (names *notionBundleNames) view(id, dataSourceID string) (string, error) {
	source, err := names.viewSource(id, dataSourceID)
	if err != nil || source == "" {
		return "", err
	}
	return names.moved.mapped(source, "view")
}

// viewSource is what the engine staged a view as: a view of its data source's
// own database, or of the database that shows it; "" for one in neither.
func (names *notionBundleNames) viewSource(id, dataSourceID string) (string, error) {
	shown, err := names.shown(notionObjectIdentityView, id)
	if err != nil {
		return "", err
	}
	var container string
	if _, err := queryRow(names.app.DB().NewQuery(`SELECT [[container_id]] FROM {{leafen_database_views}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": id}), &container); err != nil {
		return "", err
	}
	database := ""
	if container != "" {
		database, err = names.shown(notionObjectIdentityDatabase, container)
	} else {
		source, sourceErr := names.source(dataSourceID)
		database, err = source.Database, sourceErr
	}
	if err != nil || database == "" {
		return "", err
	}
	return notionImportViewSourceID(database, shown), nil
}

// template is what a staged template became, by the ledger of the runs, as a
// template comes in as a row and is made one after (notion_import_template_ledger.go).
func (names *notionBundleNames) template(id string) (string, error) {
	shown, err := names.shown(notionObjectIdentityRowPage, id)
	if err != nil {
		return "", err
	}
	return notionMigrationTemplateNative(names.app, names.moved.payload.MigrationID, shown)
}

// property is what a staged data source's property became.
func (names *notionBundleNames) property(source notionBundleSource, dataSourceID, id string) (string, error) {
	known, read := names.properties[dataSourceID]
	if !read {
		public, err := loadNotionPropertyIDs(names.app, dataSourceID)
		if err != nil {
			return "", err
		}
		moved, err := names.moved.properties(source.Key)
		if err != nil {
			return "", err
		}
		known = make(map[string]string, len(public.public))
		for staged, shown := range public.public {
			known[staged] = moved[notionImportPropertyKey(shown)]
		}
		names.properties[dataSourceID] = known
	}
	return known[id], nil
}

// notionBundleNamed visits every string a value holds, its maps' keys too:
// settings are keyed by properties.
func notionBundleNamed(value any, visit func(string)) {
	switch typed := value.(type) {
	case string:
		visit(typed)
	case []any:
		for _, child := range typed {
			notionBundleNamed(child, visit)
		}
	case map[string]any:
		for key, child := range typed {
			visit(key)
			notionBundleNamed(child, visit)
		}
	case json.RawMessage:
		var decoded any
		if json.Unmarshal(typed, &decoded) == nil {
			notionBundleNamed(decoded, visit)
		}
	}
}

// optionNames are the IDs the options and status groups of the properties a
// staged view's settings name have here, by the ones they had, but those that
// stayed: the API names an option by a UUID made from its ID alone
// (notion_option_public_ids.go), which the import keeps, so only one that was
// a UUID already has the ID it had.
func (names *notionBundleNames) optionNames(config map[string]any) (map[string]string, error) {
	properties, renamed := []string{}, map[string]string{}
	notionBundleNamed(config, func(text string) {
		if workspaceImportArchiveIDShaped(text) {
			properties = append(properties, text)
		}
	})
	err := notionBundleIDBatch(uniqueStrings(properties), func(placeholders string, params dbx.Params) error {
		params["workspace"] = names.ids.stagingID
		configs := []string{}
		if err := names.app.DB().NewQuery(`
			SELECT [[property]].[[config]] FROM {{leafen_database_properties}} AS [[property]]
			JOIN {{leafen_data_sources}} AS [[source]] ON [[source]].[[id]] = [[property]].[[data_source_id]] AND [[source]].[[workspace_id]] = {:workspace}
			WHERE [[property]].[[id]] IN (` + placeholders + `)
		`).Bind(params).Column(&configs); err != nil {
			return err
		}
		for _, encoded := range configs {
			for id, moved := range notionBundleOptionIDs(encoded) {
				renamed[id] = moved
			}
		}
		return nil
	})
	return renamed, err
}

// notionBundleOptionIDs are the IDs a property's options and status groups
// took as they moved, by the ones they had, but those that stayed.
func notionBundleOptionIDs(config string) map[string]string {
	held, moved := struct {
		Options, StatusGroups []struct{ ID, Name string }
	}{}, map[string]string{}
	if json.Unmarshal([]byte(config), &held) != nil {
		return moved
	}
	for _, option := range append(held.Options, held.StatusGroups...) {
		if id := notionImportOptionID(notionOptionPublicID(option.ID), option.Name); id != option.ID {
			moved[option.ID] = id
		}
	}
	return moved
}

// notionBundleRenameOptions gives the options a view's settings name the IDs
// they have here: in what a condition compares (value), and in the lists of
// its groups (groupOrder, hiddenGroups and the like).
func notionBundleRenameOptions(value any, renamed map[string]string, named bool) any {
	switch typed := value.(type) {
	case string:
		if moved := renamed[typed]; named && moved != "" {
			return moved
		}
	case []any:
		for index, child := range typed {
			typed[index] = notionBundleRenameOptions(child, renamed, named)
		}
	case map[string]any:
		next := make(map[string]any, len(typed))
		for key, child := range typed {
			_, single := child.(string)
			child = notionBundleRenameOptions(child, renamed, named || key == "value" || !single && strings.Contains(strings.ToLower(key), "group"))
			if moved := renamed[key]; named && moved != "" {
				key = moved
			}
			next[key] = child
		}
		return next
	}
	return value
}
