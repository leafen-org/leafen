package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

// An app put back to an earlier version and brought up again finds in the
// trash what the earlier one had no place for: the column people wrote notes
// in, the whole table. A version that has it takes it out of there, with what
// was written, instead of making another of the same name beside it, empty —
// as each going back and forth used to, one more deleted column a time. Only
// what the app's own account put there comes back — what an update took away,
// or the app's code — and only by the same name and, for a column, of the
// same type: what a person deleted stays deleted, and a table or column they
// renamed is theirs. Of several of one name, the newest that holds anything.
//
// An app's columns are read as they are now, not as an earlier version's
// steps say: one already there is taken as it is, and one a person removed or
// renamed isn't there to drop or change.

// appDataColumnNow is a column of a database as it is.
type appDataColumnNow struct {
	ID      string `db:"id"`
	PageID  string `db:"page_id"`
	Name    string `db:"name"`
	Type    string `db:"type"`
	Config  string `db:"config"`
	Written bool   `db:"written"`
}

// appDataColumnsNow are a database's columns out of the trash, by name.
func appDataColumnsNow(app core.App, sourceID string) (map[string]appDataColumnNow, error) {
	rows := []appDataColumnNow{}
	if err := queryAll(app.DB().NewQuery(`SELECT [[id]], [[page_id]], [[name]], [[type]], [[config]], 0 AS [[written]]
		FROM {{leafen_database_properties}} WHERE [[data_source_id]] = {:source} AND `+databasePropertyNotTrashedSQL("[[id]]")).
		Bind(dbx.Params{"source": sourceID}), &rows); err != nil {
		return nil, err
	}
	columns := make(map[string]appDataColumnNow, len(rows))
	for _, row := range rows {
		columns[row.Name] = row
	}
	return columns, nil
}

// appDataColumnTrashed is the deleted column of a database that a column of
// an app's step comes back as. A formula and a rollup hold nothing anyone
// wrote and are made as the version says; a relation comes back only to the
// database it is to.
func appDataColumnTrashed(app core.App, sourceID, accountID string, column mcpDatabaseSchemaProperty) (appDataColumnNow, bool, error) {
	trashed := appDataColumnNow{}
	if column.Type == graphValueTypeFormula || column.Type == graphValueTypeRollup || accountID == "" {
		return trashed, false, nil
	}
	found, err := queryOne(app.DB().NewQuery(`
		SELECT [[property]].[[id]], [[property]].[[page_id]], [[property]].[[name]], [[property]].[[type]], [[property]].[[config]],
			(EXISTS (SELECT 1 FROM {{leafen_database_row_values}} AS [[cell]]
				WHERE [[cell]].[[owner]] = [[property]].[[owner]] AND [[cell]].[[page_id]] = [[property]].[[page_id]]
					AND [[cell]].[[property_id]] = [[property]].[[id]] AND [[cell]].[[value]] NOT IN `+databaseEmptyCellValuesSQL+`)
			OR EXISTS (SELECT 1 FROM {{leafen_database_row_kept_values}} AS [[kept]]
				WHERE [[kept]].[[property_id]] = [[property]].[[id]] AND [[kept]].[[value]] NOT IN `+databaseEmptyCellValuesSQL+`)) AS [[written]]
		FROM {{leafen_database_properties}} AS [[property]]
		JOIN {{leafen_database_property_trash}} AS [[trash]] ON [[trash]].[[property_id]] = [[property]].[[id]]
		WHERE [[property]].[[data_source_id]] = {:source} AND [[property]].[[name]] = {:name} AND [[property]].[[type]] = {:type}
			AND [[trash]].[[deleted_by]] = {:account} AND [[trash]].[[deleting]] = 0
			AND ({:relation} = '' OR json_extract([[property]].[[config]], '$.relationDatabaseId') = {:relation})
		ORDER BY [[written]] DESC, [[trash]].[[deleted_at]] DESC, [[property]].[[id]] LIMIT 1`).
		Bind(dbx.Params{"source": sourceID, "name": column.Name, "type": column.Type, "account": accountID,
			"relation": strings.TrimPrefix(column.Relation, "collection://")}), &trashed)
	return trashed, found, err
}

// addColumns gives a database an app's columns: one already there of its
// type stays, one the app deleted comes back, and the rest are made. A
// choice's options the version has and the column lacks are added to it.
func (session appDataSession) addColumns(app core.App, stepKey, sourceID string, columns []mcpDatabaseSchemaProperty) error {
	if len(columns) == 0 {
		return nil
	}
	now, err := appDataColumnsNow(app, sourceID)
	if err != nil {
		return err
	}
	statements := []string{}
	for _, column := range columns {
		held, there := now[column.Name]
		if !there {
			trashed, found, err := appDataColumnTrashed(app, sourceID, session.accountID, column)
			if err != nil {
				return err
			}
			if found {
				if there, err = session.takenBack("POST", "/pages/"+trashed.PageID+"/database-properties/"+trashed.ID+"/restore",
					map[string]any{"requestId": "app-data-return:" + security.RandomString(20)}); err != nil {
					return fmt.Errorf("step %s: %w", stepKey, err)
				}
				held = trashed
			}
		}
		if there && held.Type == column.Type {
			statements = append(statements, appDataOptionStatements(held, column)...)
			continue
		}
		statements = append(statements, "ADD COLUMN "+appDataColumnDDL(column))
	}
	return session.changeColumns(app, stepKey, sourceID, statements)
}

// changeColumns runs statements on an app's database.
func (session appDataSession) changeColumns(app core.App, stepKey, sourceID string, statements []string) error {
	if len(statements) == 0 {
		return nil
	}
	if _, _, err := updateMCPDataSource(session.mcp, nil, app, notionMCPUpdateDataSourceInput{
		DataSourceID: sourceID, Statements: strings.Join(statements, "; "),
	}); err != nil {
		return fmt.Errorf("step %s: %w", stepKey, err)
	}
	return nil
}

// appDataOptionStatements add the options of an app's column that the column
// there lacks.
func appDataOptionStatements(held appDataColumnNow, column mcpDatabaseSchemaProperty) []string {
	config := struct {
		Options []struct {
			Name string `json:"name"`
		} `json:"options"`
	}{}
	if len(column.Options) == 0 || json.Unmarshal([]byte(held.Config), &config) != nil {
		return nil
	}
	statements := []string{}
	for _, option := range column.Options {
		if slices.ContainsFunc(config.Options, func(there struct {
			Name string `json:"name"`
		}) bool {
			return there.Name == option.Name
		}) {
			continue
		}
		statements = append(statements, "ALTER COLUMN "+appDataQuoted(column.Name)+" ADD OPTION "+appDataOptionDDL(option))
	}
	return statements
}

// takenBack asks for something out of the trash as the app's account, and
// says whether it is: refused — a person's lock, a hold — the version makes
// its own, as it does where there is nothing to take back.
func (session appDataSession) takenBack(method, path string, body any) (bool, error) {
	_, err := session.native(method, path, body)
	var refused *appDataCallRefused
	if errors.As(err, &refused) && refused.status < 500 {
		return false, nil
	}
	return err == nil, err
}

// appDataMadeName is what a step's own thing — a database, or the first of
// its pages — may be named, each with the language it is named so in: the
// organization's first, then the others the app has names in.
type appDataMadeName struct{ language, name string }

func appDataMadeNames(step appDataStep, language string) []appDataMadeName {
	languages := []string{language, ""}
	if step.words != nil {
		languages = append(languages, appDataSortedKeys(step.words.Names)...)
	}
	names := []appDataMadeName{}
	for _, language := range languages {
		table, in := appDataNamesIn(step.words, language)
		args, _ := appDataNamed(step.Args, table)
		named := struct {
			Title string `json:"title"`
			Pages []struct {
				Properties map[string]any `json:"properties"`
			} `json:"pages"`
		}{}
		if json.Unmarshal(args, &named) != nil {
			continue
		}
		name := named.Title
		if step.Tool == appDataToolPages && len(named.Pages) > 0 {
			name, _ = named.Pages[0].Properties["title"].(string)
		}
		if name != "" && !slices.ContainsFunc(names, func(known appDataMadeName) bool { return known.name == name }) {
			names = append(names, appDataMadeName{language: in, name: name})
		}
	}
	return names
}

// appDataTrashed is what an update of an app put in the trash of what one of
// its steps made: a database or a page.
type appDataTrashed struct {
	Page   string `db:"page_id"`
	Block  string `db:"block_id"`
	Source string `db:"data_source_id"`
	Name   string `db:"name"`
	// Written says a database holds rows; a page comes back as it was.
	Written bool `db:"written"`
}

// appDataStepTrashed is what a step that made nothing here yet comes back
// as, and the language it was made in: a database the app's account put in
// the trash, by its name; a page an update of the app did.
func appDataStepTrashed(app core.App, workspace storedAppWorkspace, step appDataStep, language string) (appDataTrashed, string, bool, error) {
	trashed := appDataTrashed{}
	names := appDataMadeNames(step, language)
	listed := make([]string, 0, len(names))
	for _, named := range names {
		listed = append(listed, named.name)
	}
	params := dbx.Params{"workspace": workspace.WorkspaceID, "account": workspace.AccountID, "names": string(appDataNamesJSON(listed))}
	var statement string
	switch {
	case len(names) == 0 || workspace.AccountID == "":
		return trashed, "", false, nil
	case step.Tool == appDataToolDatabase:
		statement = `SELECT [[trash]].[[page_id]], [[trash]].[[container_id]] AS [[block_id]], [[trash]].[[data_source_id]], [[source]].[[title]] AS [[name]],
				EXISTS (SELECT 1 FROM {{leafen_database_rows}} AS [[row]] WHERE [[row]].[[page_id]] = [[source]].[[page_id]]
					AND [[row]].[[data_source_id]] = [[trash]].[[data_source_id]]) AS [[written]]
			FROM {{leafen_data_source_trash_in_place}} AS [[trash]]
			JOIN {{leafen_data_sources}} AS [[source]] ON [[source]].[[id]] = [[trash]].[[data_source_id]]
			JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[trash]].[[page_id]] AND [[page]].[[in_trash]] = 0
			WHERE [[trash]].[[workspace_id]] = {:workspace} AND [[trash]].[[deleted_by]] = {:account}
				AND [[source]].[[title]] IN (SELECT [[value]] FROM json_each({:names}))
			ORDER BY [[written]] DESC, [[trash]].[[deleted_at]] DESC, [[trash]].[[data_source_id]] LIMIT 1`
	case step.Tool == appDataToolPages && !appDataMakesRows(step):
		// Whoever put a page there isn't kept with it, but the update's own
		// change of it is, made as it went (turnPage).
		params["updates"] = appDataUpdateMutationPrefix
		statement = `SELECT [[page]].[[id]] AS [[page_id]], [[page]].[[id]] AS [[block_id]], '' AS [[data_source_id]], [[page]].[[title]] AS [[name]], 1 AS [[written]]
			FROM {{leafen_pages}} AS [[page]]
			WHERE [[page]].[[workspace]] = {:workspace} AND [[page]].[[in_trash]] = 1 AND [[page]].[[data_source_id]] = ''
				AND [[page]].[[created_by]] = {:account} AND [[page]].[[deletion_job_id]] = ''
				AND [[page]].[[title]] IN (SELECT [[value]] FROM json_each({:names}))
				AND EXISTS (SELECT 1 FROM {{leafen_mutation_receipts}} AS [[receipt]] WHERE [[receipt]].[[owner]] = {:account}
					AND [[receipt]].[[mutation_id]] >= {:updates} AND [[receipt]].[[mutation_id]] < {:updates} || 'z' AND [[receipt]].[[page]] = [[page]].[[id]]
					AND abs(unixepoch([[receipt]].[[created]]) - unixepoch([[page]].[[trashed_at]])) <= 5)
			ORDER BY [[page]].[[trashed_at]] DESC, [[page]].[[id]] LIMIT 1`
	default:
		return trashed, "", false, nil
	}
	found, err := queryOne(app.DB().NewQuery(statement).Bind(params), &trashed)
	if err != nil || !found {
		return trashed, "", false, err
	}
	index := slices.IndexFunc(names, func(named appDataMadeName) bool { return named.name == trashed.Name })
	if index < 0 {
		return trashed, "", false, nil
	}
	return trashed, names[index].language, true, nil
}

func appDataNamesJSON(names []string) []byte {
	encoded, _ := json.Marshal(names)
	return encoded
}

// bringBack takes a step's database or page out of the trash an update of
// the app put it in, gives the database the columns this version has that it
// lacks, and answers what the step made and how: found is false where there
// is none, and the step makes its own.
func (session appDataSession) bringBack(
	app core.App, workspace storedAppWorkspace, step appDataStep, language string, results map[string]map[string]string,
) (made map[string]string, spec string, found bool, err error) {
	trashed, madeIn, found, err := appDataStepTrashed(app, workspace, step, language)
	if err != nil || !found {
		return nil, "", false, err
	}
	args, spec := appDataMakeArgs(step, madeIn)
	made = map[string]string{"id": trashed.Block, "data_source_id": trashed.Source}
	if step.Tool == appDataToolPages {
		back, err := session.turnPage(trashed.Page, false)
		return made, spec, back, err
	}
	back, err := session.takenBack("POST", "/pages/"+trashed.Page+"/data-sources/"+trashed.Source+"/restore", map[string]any{})
	if err != nil || !back {
		return nil, "", false, err
	}
	view := ""
	if _, err := queryRow(app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_database_views}} WHERE [[page_id]] = {:page} AND [[data_source_id]] = {:source}
		ORDER BY [[position]], [[id]] LIMIT 1`).Bind(dbx.Params{"source": trashed.Source, "page": trashed.Page}), &view); err != nil {
		return nil, "", false, err
	}
	made["view_id"] = view
	columns, order := appDataColumns(appDataStep{Args: fillAppDataPlaceholders(args, "", results)})
	wanted := []mcpDatabaseSchemaProperty{}
	for _, name := range order {
		if columns[name].Type != graphValueTypeTitle {
			wanted = append(wanted, columns[name])
		}
	}
	return made, spec, true, session.addColumns(app, step.Key, trashed.Source, wanted)
}

// appDataStepUses says a step names what another made.
func appDataStepUses(step appDataStep, key string) bool {
	return slices.ContainsFunc(appDataPlaceholder.FindAllStringSubmatch(string(step.Args), -1), func(match []string) bool { return match[1] == key })
}

// appDataUpdatesDone is how many updates a workspace took to the end: what
// one makes is made for it alone (appDataMadeFor), and the same version
// installed again after another makes its own.
func appDataUpdatesDone(app core.App, installID, tenancyKey string) (int, error) {
	count := 0
	_, err := queryRow(app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_app_audit_events}} WHERE [[install_id]] = {:install} AND [[action]] = 'data-update'
		AND json_extract([[detail_json]], '$.tenancy') = {:tenancy}`).Bind(dbx.Params{"install": installID, "tenancy": tenancyKey}), &count)
	return count, err
}

// markAppDataReturns says, on an update's lines, what the workspaces they are
// for already have for what the update adds: the columns that come back with
// what was written in them (Returned), the ones there (There), and a
// database or page that comes back whole (Returns). What no workspace makes
// anew leaves Added; a column one makes and another takes back is in both.
func markAppDataReturns(app core.App, workspaces []storedAppWorkspace, changes []appDataChangeWire, steps []appDataStep) error {
	after := map[string]appDataStep{}
	for _, step := range steps {
		after[step.Key] = step
	}
	fresh, returned, there := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, workspace := range workspaces {
		state, err := loadAppDataMadeState(app, workspace.InstallID, workspace.TenancyKey)
		if err != nil {
			return err
		}
		for index := range changes {
			change := &changes[index]
			step := after[change.Key]
			made, recorded := state.results[change.Key]
			switch {
			case change.Kind == appDataChangeAdd && !recorded:
				trashed, _, found, err := appDataStepTrashed(app, workspace, step, appOrganizationLanguage(app, workspace.TenancyKey))
				if err != nil {
					return err
				}
				change.Returns = change.Returns || found && trashed.Written
			case change.Kind == appDataChangeProperties && recorded && len(change.Added) > 0:
				names, _ := appDataNamesIn(step.words, state.madeIn[change.Key].Language)
				now, err := appDataColumnsNow(app, made["data_source_id"])
				if err != nil {
					return err
				}
				columns, _ := appDataColumns(appDataStep{Args: fillAppDataPlaceholders(step.Args, "", state.results)})
				for _, written := range change.Added {
					key := change.Key + "\x00" + written
					column := columns[written]
					column.Name = appDataWrittenName(names, written)
					if held, is := now[column.Name]; is && held.Type == column.Type {
						there[key] = true
						continue
					}
					trashed, found, err := appDataColumnTrashed(app, made["data_source_id"], workspace.AccountID, column)
					if err != nil {
						return err
					}
					if found && trashed.Written {
						returned[key] = true
					} else {
						fresh[key] = true
					}
				}
			}
		}
	}
	for index := range changes {
		change := &changes[index]
		if change.Kind != appDataChangeProperties {
			continue
		}
		of := func(held map[string]bool) []string {
			return slices.DeleteFunc(slices.Clone(change.Added), func(name string) bool { return !held[change.Key+"\x00"+name] })
		}
		change.Returned, change.There = of(returned), of(there)
		change.Added = slices.DeleteFunc(change.Added, func(name string) bool {
			key := change.Key + "\x00" + name
			return !fresh[key] && (returned[key] || there[key])
		})
	}
	return nil
}
