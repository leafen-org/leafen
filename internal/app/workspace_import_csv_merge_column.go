package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

type workspaceCSVMergeColumn struct {
	property workspaceCSVMergeProperty
	// clock is the importer's: a time a cell writes without one is theirs.
	clock *time.Location
	// dayFirst is a date column whose days of two numbers read day first
	// (workspace_import_csv_day_order.go).
	dayFirst bool
	// decimalComma is an importer who writes a decimal comma
	// (workspace_import_csv_numbers.go).
	decimalComma bool
	options      []notionDatabaseRowPageOption
	added        []notionDatabaseRowPageOption
	// titles are a relation's related rows by title, the first of each.
	titles map[string]string
	// people are a person property's workspace members by email and by a
	// name only one of them has.
	people map[string]string
	// related is where a relation cell's titles its database doesn't have
	// go, when the importer may add to it.
	related *workspaceCSVMergeRelated
	// newDatabase is a column of the database a CSV's import makes, not of
	// one a merge adds to (option).
	newDatabase bool
	// tooLong marks a merge's cell naming a new option longer than a merge
	// takes (workspaceCSVMergeNewOptionNameRunes).
	tooLong bool
}

// workspaceCSVMergeNewOptionNameRunes is the longest name a merge's new
// option takes: Notion's merge fails whole past it (seen 2026-10-14).
const workspaceCSVMergeNewOptionNameRunes = 100

// workspaceCSVMergeRelated is a related database a merge adds rows to: a
// relation cell's title its database doesn't have becomes a new row of it
// with that title, as Notion's merge makes one (seen 2026-10-14).
type workspaceCSVMergeRelated struct {
	pageID, dataSourceID, titleID, base string
	next                                int
	rows                                []graphDatabaseRow
}

func newWorkspaceCSVMergeColumn(
	app core.App,
	ownerID, workspaceID, dataSourceID string,
	records int,
	property workspaceCSVMergeProperty,
) (*workspaceCSVMergeColumn, error) {
	column := &workspaceCSVMergeColumn{property: property}
	switch property.Type {
	case graphValueTypeSelect, graphValueTypeMultiSelect, graphValueTypeStatus:
		options, err := notionDatabaseRowPageOptions(storedNotionDatabaseRowPageProperty{Config: property.Config})
		if err != nil {
			return nil, workspaceImportInputError()
		}
		column.options = options
	case graphValueTypeRelation:
		target := graphRelationTarget(property.Type, json.RawMessage(property.Config))
		titles, err := workspaceCSVMergeRelatedTitles(app, ownerID, target)
		if err != nil {
			return nil, err
		}
		column.titles = titles
		if column.related, err = workspaceCSVMergeRelatedDatabase(app, ownerID, workspaceID, target); err != nil {
			return nil, err
		}
		// A database related to itself gets its new rows after the merge's.
		if column.related != nil && target == dataSourceID {
			column.related.next = records
		}
	case graphValueTypePerson:
		people, err := workspaceCSVMergePeople(app, property.ID)
		if err != nil {
			return nil, err
		}
		column.people = people
	}
	return column, nil
}

// workspaceCSVMergePeople are the members of a property's workspace by
// lowercased email, and by lowercased name where only one has it, as a
// person cell names them. Notion leaves a cell naming no member empty (seen
// 2026-10-01).
func workspaceCSVMergePeople(app core.App, propertyID string) (map[string]string, error) {
	members := []struct {
		ID    string `db:"id"`
		Name  string `db:"name"`
		Email string `db:"email"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[user]].[[id]], [[user]].[[name]], [[user]].[[email]]
		FROM {{leafen_database_properties}} AS [[property]]
		JOIN {{leafen_workspaces}} AS [[workspace]] ON [[workspace]].[[id]]=[[property]].[[workspace_id]]
		JOIN {{leafen_organization_memberships}} AS [[organization_member]]
			ON [[organization_member]].[[organization]]=[[workspace]].[[organization]] AND [[organization_member]].[[status]]='active'
		JOIN {{users}} AS [[user]] ON [[user]].[[id]]=[[organization_member]].[[user]]
		WHERE [[property]].[[id]]={:propertyId} AND ([[user]].[[id]]=[[workspace]].[[workspace_owner]] OR EXISTS (
			SELECT 1 FROM {{leafen_workspace_memberships}} AS [[member]] WHERE [[member]].[[workspace_id]]=[[workspace]].[[id]]
			AND [[member]].[[user_id]]=[[user]].[[id]] AND [[member]].[[role]]='member'))
	`).Bind(dbx.Params{"propertyId": propertyID}).All(&members); err != nil {
		return nil, err
	}
	people, names := map[string]string{}, map[string][]string{}
	for _, member := range members {
		if email := strings.ToLower(strings.TrimSpace(member.Email)); email != "" {
			people[email] = member.ID
		}
		if name := strings.ToLower(strings.TrimSpace(member.Name)); name != "" {
			names[name] = append(names[name], member.ID)
		}
	}
	for name, ids := range names {
		if _, email := people[name]; !email && len(ids) == 1 {
			people[name] = ids[0]
		}
	}
	return people, nil
}

// workspaceCSVMergeRelatedTitles are the rows of a relation's database by
// title, when the importer can read them; none otherwise.
func workspaceCSVMergeRelatedTitles(app core.App, ownerID, dataSourceID string) (map[string]string, error) {
	titles := map[string]string{}
	var pageID string
	if found, err := queryRow(app.DB().NewQuery(`
		SELECT [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}
	`).Bind(dbx.Params{"id": dataSourceID}), &pageID); dataSourceID == "" || err != nil || !found {
		return titles, err
	}
	if _, err := authorizePageBody(app, ownerID, pageID, permissionWorkspaceRead); err != nil {
		if isPermissionDenied(err) {
			return titles, nil
		}
		return nil, err
	}
	rows := []struct {
		ID    string `db:"id"`
		Value string `db:"value"`
	}{}
	// The database's rows from their source's index, each with its title
	// cell by its key: by the cells' type alone it read every cell there is.
	if err := app.DB().NewQuery(`
		SELECT [[row]].[[id]] AS [[id]], [[cell]].[[value]] AS [[value]] FROM {{leafen_database_rows}} AS [[row]]
		CROSS JOIN {{leafen_database_row_values}} AS [[cell]]
			ON [[cell]].[[row_id]] = [[row]].[[id]] AND [[cell]].[[property_id]] = (
				SELECT [[title]].[[id]] FROM {{leafen_database_properties}} AS [[title]]
				WHERE [[title]].[[data_source_id]] = {:dataSourceId} AND [[title]].[[type]] = {:title} LIMIT 1
			) AND [[cell]].[[type]] = {:title}
		WHERE ` + databaseSourceRowsSQL("[[row]]", "{:dataSourceId}") + ` AND ` + databaseRowNotTrashedSQL("[[row]].[[id]]") + `
		ORDER BY [[row]].[[position]], [[row]].[[id]]
	`).Bind(dbx.Params{"dataSourceId": dataSourceID, "title": graphValueTypeTitle}).All(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		var title string
		if json.Unmarshal([]byte(row.Value), &title) != nil || strings.TrimSpace(title) == "" {
			continue
		}
		if _, known := titles[strings.TrimSpace(title)]; !known {
			titles[strings.TrimSpace(title)] = row.ID
		}
	}
	return titles, nil
}

// workspaceCSVMergeRelatedDatabase is a relation's database when the
// importer may add rows to it in the merge's workspace; none otherwise.
func workspaceCSVMergeRelatedDatabase(app core.App, ownerID, workspaceID, dataSourceID string) (*workspaceCSVMergeRelated, error) {
	related := &workspaceCSVMergeRelated{dataSourceID: dataSourceID}
	if found, err := queryRow(app.DB().NewQuery(`
		SELECT [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}
	`).Bind(dbx.Params{"id": dataSourceID}), &related.pageID); dataSourceID == "" || err != nil || !found {
		return nil, err
	}
	authorization, err := authorizePageBody(app, ownerID, related.pageID, permissionWorkspaceWrite)
	if isPermissionDenied(err) || (err == nil && authorization.Workspace.WorkspaceID != workspaceID) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if app.DB().NewQuery(`
		SELECT [[id]] FROM {{leafen_database_properties}}
		WHERE [[data_source_id]] = {:dataSourceId} AND [[type]] = {:title} AND `+databasePropertyNotTrashedSQL("[[id]]")+`
		LIMIT 1
	`).Bind(dbx.Params{"dataSourceId": dataSourceID, "title": graphValueTypeTitle}).Row(&related.titleID) != nil {
		return nil, nil
	}
	var tail string
	if err := app.DB().NewQuery(`
		SELECT COALESCE(MAX([[row]].[[position]]), '') FROM {{leafen_database_rows}} AS [[row]] WHERE ` + databaseSourceRowsSQL("[[row]]", "{:dataSourceId}") + `
	`).Bind(dbx.Params{"dataSourceId": dataSourceID}).Row(&tail); err != nil {
		return nil, err
	}
	if related.base, err = databasePositionAfter(tail); err != nil || len(related.base)+8 > maxGraphPositionLength {
		return nil, nil
	}
	return related, nil
}

// relatedRow is a new row of the related database with the title a cell
// names, made once however many cells name it.
func (column *workspaceCSVMergeColumn) relatedRow(name string) (string, bool) {
	related := column.related
	if related == nil || name == "" {
		return "", false
	}
	title, err := json.Marshal(name)
	if err != nil {
		return "", false
	}
	row := graphDatabaseRow{
		ID: security.RandomString(15), DataSourceID: related.dataSourceID,
		Position: fmt.Sprintf("%s%08d", related.base, related.next),
		Values:   map[string]graphRowValue{related.titleID: {Type: graphValueTypeTitle, Value: title}},
	}
	if normalizeGraphRow(&row, nil) != nil {
		return "", false
	}
	related.next++
	related.rows = append(related.rows, row)
	column.titles[name] = row.ID
	return row.ID, true
}

// value is a CSV cell as the column's property holds it.
func (column *workspaceCSVMergeColumn) value(text string) (json.RawMessage, bool) {
	var parsed any
	switch column.property.Type {
	case graphValueTypeSelect, graphValueTypeStatus:
		id, ok := column.option(strings.TrimSpace(text))
		if !ok {
			return nil, false
		}
		parsed = id
	case graphValueTypeMultiSelect, graphValueTypeRelation, graphValueTypePerson:
		ids := []string{}
		for _, part := range column.listedNames(text) {
			id, ok := "", false
			switch column.property.Type {
			case graphValueTypeRelation:
				name := workspaceCSVMergeRelationName(part)
				if id, ok = column.titles[name]; !ok {
					id, ok = column.relatedRow(name)
				}
			case graphValueTypePerson:
				id, ok = column.people[strings.ToLower(strings.TrimSpace(part))]
			default:
				id, ok = column.option(strings.TrimSpace(part))
			}
			// Every name a cell lists, however many.
			if ok && !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 {
			return nil, false
		}
		parsed = ids
	case graphValueTypeURL, graphValueTypeEmail, graphValueTypePhone:
		parsed = strings.TrimSpace(text)
	case graphValueTypeNumber:
		// A percent into a percent property is its fraction ("25.6%" 0.256),
		// as an export writes one and Notion's merge reads it (seen 2026-11-29).
		if strings.HasSuffix(strings.TrimSpace(asciiDigitsText(text)), "%") && column.percent() {
			return workspaceImportCSVPercentValue(asciiDigitsText(text), column.decimalComma)
		}
		// In the importer's decimal mark (workspace_import_csv_numbers.go).
		number, ok := parseWorkspaceImportCSVNumber(text, column.decimalComma)
		if !ok {
			return nil, false
		}
		parsed = number
	default:
		return workspaceImportCSVValue(column.property.Type, text, column.clock, column.dayFirst)
	}
	encoded, err := json.Marshal(parsed)
	return encoded, err == nil
}

// workspaceCSVMergeRelationName is the title a relation cell's part names;
// Notion's export follows each with its link in parentheses.
func workspaceCSVMergeRelationName(part string) string {
	name := strings.TrimSpace(part)
	if open := strings.LastIndex(name, " (http"); open > 0 && strings.HasSuffix(name, ")") {
		name = strings.TrimSpace(name[:open])
	}
	return name
}

// option is the option a name names: one the property has, or a new one —
// a status's in its first group — in the default color, as Notion's merge
// adds it (seen 2026-10-14, and again 2026-12-01 in two tabs: twelve new
// names of a select beside a blue option, ten beside blue and red, and a
// multi-select's and a status's all default, though its preview draws them
// in colors), not the color no option has yet that one typed into a cell
// takes (databaseNewOptionColor), however many the property has already
// (100 is the Notion API's limit for one request, not a property's). A new
// database's option keeps its name whole however long, as Notion's CSV
// import keeps one (seen 2026-12-05 in two tabs: names of 154, 300, 2,000,
// 3,000 and 10,000 characters); only its settings' bound holds it. It takes
// a color no option of its property has yet, then any of the ten, as one a
// value names through the API does (databaseNewOptionColor) — Notion's CSV
// import colors a new database's options so (seen 2026-12-05 in two tabs:
// nine, six and twelve new names in the CSV's order, the first ten each a
// color of its own, default among them, in no fixed order).
func (column *workspaceCSVMergeColumn) option(name string) (string, bool) {
	if name == "" {
		return "", false
	}
	for _, option := range column.options {
		if option.Name == name {
			return option.ID, true
		}
	}
	for _, option := range column.options {
		if strings.EqualFold(option.Name, name) {
			return option.ID, true
		}
	}
	if !column.newDatabase && utf8.RuneCountInString(name) > workspaceCSVMergeNewOptionNameRunes {
		column.tooLong = true
		return "", false
	}
	color := "default"
	if column.newDatabase {
		taken := make([]string, 0, len(column.options))
		for _, option := range column.options {
			taken = append(taken, option.Color)
		}
		color = databaseNewOptionColor(taken)
	}
	option := notionDatabaseRowPageOption{ID: security.RandomString(15), Name: name, Color: color}
	column.options = append(column.options, option)
	column.added = append(column.added, option)
	return option.ID, true
}

// percent is whether a number column's property shows a percent.
func (column *workspaceCSVMergeColumn) percent() bool {
	config := map[string]any{}
	return json.Unmarshal([]byte(column.property.Config), &config) == nil && workspaceExportNumberFormat(config) == "percent"
}

// workspaceCSVMergeDateFormat is a date property's format, as its config
// names it; none for another property.
func workspaceCSVMergeDateFormat(property workspaceCSVMergeProperty) string {
	if property.Type != graphValueTypeDate {
		return ""
	}
	config := map[string]any{}
	if json.Unmarshal([]byte(property.Config), &config) != nil {
		return ""
	}
	format, _ := config["dateFormat"].(string)
	return format
}
