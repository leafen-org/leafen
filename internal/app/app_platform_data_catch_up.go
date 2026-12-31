package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

// A workspace made from an earlier version of an app catches up with the
// installed one (docs/app-platform.md 6): what is new is made, or taken out
// of the trash an earlier update put it in (app_platform_data_returns.go), a
// database's columns change, and what is gone goes to the trash.
// catchUpAppData brings a workspace made from an earlier version up to the
// installed one.
func catchUpAppData(app core.App, install storedAppInstall, manifest appManifest, workspace storedAppWorkspace) error {
	var applied, accepted string
	// An app of the platform has no install row of a page plugin's: it never
	// takes what a new version drops (platform_app_tables.go).
	if err := app.DB().NewQuery(`SELECT w.[[data_package]], COALESCE(i.[[data_removals_accepted]], '') FROM {{leafen_app_workspaces}} w
		LEFT JOIN {{leafen_app_installs}} i ON i.[[id]] = w.[[install_id]] WHERE w.[[workspace_id]] = {:workspace}`).
		Bind(dbx.Params{"workspace": workspace.WorkspaceID}).Row(&applied, &accepted); err != nil {
		return err
	}
	if applied == install.PackageHash {
		return nil
	}
	state, err := loadAppDataMadeState(app, install.ID, workspace.TenancyKey)
	if err != nil {
		return err
	}
	steps, err := loadAppDataSteps(app, install.PackageHash, manifest)
	if err != nil {
		return err
	}
	before, results, roots, madeIn := state.before, state.results, state.roots, state.madeIn
	session, err := newAppDataSession(app, install, manifest, workspace)
	if err != nil {
		return err
	}
	updates, err := appDataUpdatesDone(app, install.ID, workspace.TenancyKey)
	if err != nil {
		return err
	}
	session.madeFor += fmt.Sprintf("\x00update %d", updates)
	removals, language := accepted == install.PackageHash, appOrganizationLanguage(app, workspace.TenancyKey)
	for _, change := range appDataChanges(before, steps) {
		if change.Kind != appDataChangeRemove || !removals {
			continue
		}
		if err := trashAppData(app, session, change.Tool, results[change.Key]); err != nil {
			return err
		}
		if _, err := app.DB().Delete(appDataTable, dbx.HashExp{"install_id": install.ID, "tenancy_key": workspace.TenancyKey, "data_key": change.Key}).Execute(); err != nil {
			return err
		}
	}
	for _, step := range steps {
		previous, known := before[step.Key]
		made, recorded := results[step.Key]
		if recorded && step.Tool == appDataToolDatabase {
			if err := session.returnDatabase(app, made["data_source_id"]); err != nil {
				return err
			}
		}
		// What was made keeps the language and names it took.
		spec := appDataSpecWith(step, madeIn[step.Key].Language, madeIn[step.Key].Names)
		switch {
		case !recorded:
			place := appDataPlace(manifest, step.Key)
			root, err := appDataRoot(app, roots, place, results, before, manifest)
			if err == nil && root == "" {
				// The first entry an update marks locked or hidden makes its place.
				root, err = catchUpAppDataPlace(app, session, install, manifest, workspace, place)
				roots[place] = root
			}
			if err != nil {
				return err
			}
			back := false
			if made, spec, back, err = session.bringBack(app, workspace, step, language, results); err != nil {
				return err
			}
			if !back {
				// A new step is made in the organization's language, and what
				// its database holds — views, rows — with it.
				var args json.RawMessage
				args, spec = appDataMakeArgs(step, language)
				if made, err = session.runStep(app, step, fillAppDataPlaceholders(args, root, results)); err != nil {
					return err
				}
				for _, held := range steps {
					if appDataStepUses(held, step.Key) {
						delete(results, held.Key)
					}
				}
			}
			results[step.Key] = made
		case known && step.Tool == appDataToolDatabase && previous.Tool == appDataToolDatabase && !appDataSameArgs(previous.Args, step.Args):
			// New columns name earlier steps' data as they were made.
			filled := appDataStep{Key: step.Key, Tool: step.Tool, Args: fillAppDataPlaceholders(step.Args, "", results), words: step.words}
			now, err := appDataColumnsNow(app, made["data_source_id"])
			if err != nil {
				return err
			}
			var statements []string
			var added []mcpDatabaseSchemaProperty
			statements, added, spec = appDataColumnStatements(previous, step, filled, madeIn[step.Key], removals, now)
			if err := session.changeColumns(app, step.Key, made["data_source_id"], statements); err != nil {
				return err
			}
			if err := session.addColumns(app, step.Key, made["data_source_id"], added); err != nil {
				return err
			}
		case known && appDataSameArgs(previous.Args, step.Args):
			continue
		}
		if err := recordAppData(app, install, workspace, step.Key, made["id"], made["data_source_id"], made["view_id"], spec); err != nil {
			return err
		}
	}
	// The update counts as done with its line in the app's audit; without it,
	// it runs again, its steps already made skipped.
	return app.RunInTransaction(func(tx core.App) error {
		if err := setAppDataPackage(tx, workspace, install.PackageHash); err != nil {
			return err
		}
		return recordAppAudit(tx, install, "data-update", "", map[string]any{"tenancy": workspace.TenancyKey, "removals": removals})
	})
}

// appDataMadeState is what a workspace's data was made as: each step's
// made ids and the step it was made from (with the language and names it
// took), and its places' root pages. A step recorded before what it was made
// from was kept has ids but no step.
type appDataMadeState struct {
	before  map[string]appDataStep
	results map[string]map[string]string
	roots   map[string]string
	madeIn  map[string]appDataMade
	// workspace is whose, where one of several is read (appDataBehindStates).
	workspace storedAppWorkspace
}

func loadAppDataMadeState(app core.App, installID, tenancyKey string) (appDataMadeState, error) {
	rows, err := loadAppDataRows(app, installID, tenancyKey)
	if err != nil {
		return appDataMadeState{}, err
	}
	state := appDataMadeState{before: map[string]appDataStep{}, results: map[string]map[string]string{},
		roots: map[string]string{}, madeIn: map[string]appDataMade{}}
	for _, row := range rows {
		if place, isRoot := strings.CutPrefix(row.Key, "root-"); isRoot {
			state.roots[place] = row.Page
			continue
		}
		if strings.HasPrefix(row.Key, "teamspace-") {
			continue
		}
		state.results[row.Key] = map[string]string{"id": row.Page, "data_source_id": row.Source, "view_id": row.View}
		made := appDataMade{}
		if json.Unmarshal([]byte(row.Spec), &made) == nil && made.Key == row.Key {
			state.before[row.Key], state.madeIn[row.Key] = appDataStep{Key: made.Key, Tool: made.Tool, Args: made.Args}, made
		}
	}
	return state, nil
}

// appDataColumnStatements change a database made from one version's step
// to the next's, by the names its columns took: a column dropped or
// converted by its made name, while it is there, and the ones to add
// (addColumns) in the language the database was made in. They answer what is
// kept of it then.
func appDataColumnStatements(
	previous, step, filled appDataStep, made appDataMade, removals bool, now map[string]appDataColumnNow,
) ([]string, []mcpDatabaseSchemaProperty, string) {
	names := map[string]string{}
	for written, as := range made.Names {
		names[written] = as
	}
	madeName := func(name string) string {
		if as, found := names[name]; found {
			return as
		}
		return name
	}
	table, _ := appDataNamesIn(step.words, made.Language)
	localized, _ := appDataNamed(filled.Args, table)
	_, order := appDataColumns(filled)
	madeColumns, madeOrder := appDataColumns(appDataStep{Args: localized})
	columns := appDataColumnDiff(previous, filled)
	statements, added := []string{}, []mcpDatabaseSchemaProperty{}
	if removals {
		for _, column := range columns.removed {
			if _, there := now[madeName(column.Name)]; there {
				statements = append(statements, "DROP COLUMN "+appDataQuoted(madeName(column.Name)))
			}
		}
	}
	for _, column := range columns.added {
		if !removals && appDataColumnTaken(columns.removed, column.Name) {
			continue
		}
		as := column
		if index := slices.Index(order, column.Name); index >= 0 && index < len(madeOrder) {
			as = madeColumns[madeOrder[index]]
		}
		if as.Name != column.Name {
			names[column.Name] = as.Name
		}
		for index, option := range column.Options {
			if index < len(as.Options) && as.Options[index].Name != option.Name {
				names[option.Name] = as.Options[index].Name
			}
		}
		added = append(added, as)
	}
	for _, column := range columns.converted {
		if held, there := now[madeName(column.Name)]; there && held.Type != column.Type {
			statements = append(statements, "ALTER COLUMN "+appDataQuoted(madeName(column.Name))+" SET "+appDataTypeKeyword(column.Type))
		}
	}
	return statements, added, appDataSpecWith(step, made.Language, names)
}

// appDataRoot is the root page a step's place has, "" where the workspace
// has none there yet. One the workspace made before roots were kept is
// where an earlier step there made its data at {{root}}: the parent of the
// page it made, or of a database's own page, or the page a view's block is
// on.
func appDataRoot(app core.App, roots map[string]string, place string, results map[string]map[string]string, before map[string]appDataStep, manifest appManifest) (string, error) {
	if roots[place] != "" {
		return roots[place], nil
	}
	for key, made := range results {
		step, known := before[key]
		if !known || appDataPlace(manifest, key) != place || made["id"] == "" || !strings.Contains(string(step.Args), "{{root}}") {
			continue
		}
		var parent string
		err := app.DB().NewQuery(`SELECT COALESCE((SELECT [[parent_id]] FROM {{leafen_pages}} WHERE [[id]] = {:id}),
			(SELECT CASE WHEN [[page]].[[kind]] = {:database} THEN [[page]].[[parent_id]] ELSE [[page]].[[id]] END
				FROM {{leafen_blocks}} [[block]] JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[block]].[[page_id]]
				WHERE [[block]].[[id]] = {:id}), '')`).Bind(dbx.Params{"id": made["id"], "database": pageKindDatabase}).Row(&parent)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
		if parent != "" {
			roots[place] = parent
			return parent, nil
		}
	}
	return "", nil
}

// trashAppData moves what a step made to the trash, where people can bring
// it back: a database's data source, or a page; a view stays with its
// database. What is there already stays there.
func trashAppData(app core.App, session appDataSession, tool string, made map[string]string) error {
	switch tool {
	case appDataToolDatabase:
		var host string
		err := app.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_blocks}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": made["id"]}).Row(&host)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if inTrash, err := databaseSourceIsTrashed(app, made["data_source_id"]); err != nil || inTrash {
			return err
		}
		_, err = session.native("POST", "/pages/"+host+"/data-sources/"+made["data_source_id"]+"/trash", map[string]any{})
		return err
	case appDataToolPages:
		_, err := session.turnPage(made["id"], true)
		return err
	}
	return nil
}

// returnDatabase takes a database a step is recorded as having made out of
// the trash where the app's own account put it: an earlier update recorded
// the one it had put there as made again.
func (session appDataSession) returnDatabase(app core.App, sourceID string) error {
	var page string
	found, err := queryRow(app.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_data_source_trash_in_place}}
		WHERE [[data_source_id]] = {:source} AND [[deleted_by]] = {:account}`).Bind(dbx.Params{"source": sourceID, "account": session.accountID}), &page)
	if err != nil || !found {
		return err
	}
	_, err = session.takenBack("POST", "/pages/"+page+"/data-sources/"+sourceID+"/restore", map[string]any{})
	return err
}

// appDataUpdateMutationPrefix begins the changes an update makes of a page a
// step made: into the trash, and out of it (appDataStepTrashed).
const appDataUpdateMutationPrefix = "app-data-update:"

// turnPage puts a page a step made in the trash, or takes it out, and says
// whether it is there then: one deleted for good isn't.
func (session appDataSession) turnPage(pageID string, trash bool) (bool, error) {
	answer, err := session.native("GET", "/pages/"+pageID, nil)
	var refused *appDataCallRefused
	if errors.As(err, &refused) && refused.status == http.StatusNotFound {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if inTrash, _ := answer["inTrash"].(bool); inTrash == trash {
		return true, nil
	}
	title, _ := answer["title"].(string)
	parent, _ := answer["parentId"].(string)
	cursor, _ := answer["cursor"].(float64)
	change := map[string]any{
		"title": title, "parentId": parent, "inTrash": trash, "mutationId": appDataUpdateMutationPrefix + security.RandomString(20), "baseCursor": cursor,
	}
	if teamspace, ok := answer["teamspaceId"].(string); ok && teamspace != "" {
		change["teamspaceId"] = teamspace
	}
	if trash {
		_, err = session.native("PATCH", "/pages/"+pageID+"/metadata", change)
		return err == nil, err
	}
	return session.takenBack("PATCH", "/pages/"+pageID+"/metadata", change)
}

func appDataQuoted(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func appDataColumnTaken(columns []mcpDatabaseSchemaProperty, name string) bool {
	for _, column := range columns {
		if column.Name == name {
			return true
		}
	}
	return false
}

func appDataTypeKeyword(propertyType string) string {
	for keyword, known := range mcpDatabaseSchemaPropertyTypes {
		if known == propertyType {
			return keyword
		}
	}
	return strings.ToUpper(propertyType)
}

// appDataOptionDDL writes an option back as CREATE TABLE does, a status's
// with its group.
func appDataOptionDDL(option mcpDatabaseSchemaOption) string {
	ddl := "'" + strings.ReplaceAll(option.Name, "'", "''") + "':" + option.Color
	if option.Group != "" {
		ddl += ":" + option.Group
	}
	return ddl
}

// appDataColumnDDL writes a column back as CREATE TABLE does.
func appDataColumnDDL(column mcpDatabaseSchemaProperty) string {
	ddl := appDataQuoted(column.Name) + " " + appDataTypeKeyword(column.Type)
	if len(column.Options) > 0 {
		options := []string{}
		for _, option := range column.Options {
			options = append(options, appDataOptionDDL(option))
		}
		ddl += "(" + strings.Join(options, ", ") + ")"
	}
	quoted := func(text string) string { return "'" + strings.ReplaceAll(text, "'", "''") + "'" }
	switch column.Type {
	case graphValueTypeFormula:
		ddl += "(" + quoted(column.Formula) + ")"
	case graphValueTypeRelation:
		ddl += "(" + quoted(column.Relation)
		if column.Dual {
			ddl += ", DUAL"
			if column.SyncedName != "" {
				ddl += " " + quoted(column.SyncedName)
			}
		}
		ddl += ")"
	case graphValueTypeRollup:
		ddl += "(" + quoted(column.RollupRelation) + ", " + quoted(column.RollupTarget) + ", " + quoted(column.RollupFunction) + ")"
	case graphValueTypeUniqueID:
		if column.IDPrefix != "" {
			ddl += " PREFIX " + quoted(column.IDPrefix)
		}
	}
	if column.NumberFormat != "" {
		ddl += " FORMAT '" + column.NumberFormat + "'"
	}
	if column.Description != "" {
		ddl += " COMMENT '" + strings.ReplaceAll(column.Description, "'", "''") + "'"
	}
	return ddl
}
