package app

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database copied with a page may name what is on the page: a relation to a
// database there, a rollup through it, a button that opens the page, a cell
// that mentions it. The database is copied first, so its settings and cells
// name the first page's until the page's copy is made, and then the copy's. A
// two-way relation between the two is two-way between the copies: each was
// made to relate one way while the other side had no copy
// (pageDuplicationRelationsOneWayOutside).

// besideSetting is a property or a view of a copied database, with the
// settings of the one it is a copy of.
type besideSetting struct {
	ID           string `db:"id"`
	PageID       string `db:"page_id"`
	DataSourceID string `db:"data_source_id"`
	ContainerID  string `db:"container_id"`
	Type         string `db:"type"`
	Name         string `db:"name"`
	Position     string `db:"position"`
	Config       string `db:"config"`
	SourceConfig string `db:"source_config"`
}

func (setting besideSetting) property(config json.RawMessage) graphOperation {
	return graphOperation{Kind: graphOperationKindUpsertProperty, Property: &graphProperty{
		ID: setting.ID, DataSourceID: setting.DataSourceID, Type: setting.Type, Name: setting.Name, Position: setting.Position, Config: config,
	}}
}

// besideRelation is a copied database's relation to a database the page's copy
// copied, its cells' rows to be named by their copies.
type besideRelation struct{ propertyID, pageID string }

// nameTablesCopiedBeside points the settings and cells of the databases copied
// beside a page's copy, or by the block copy that carries it, at what that
// copy made of what they name, and says whether they all do.
func nameTablesCopiedBeside(app core.App, job storedPageDuplicationJob, beside *pageDuplicationBeside, deadline time.Time) (bool, error) {
	jobs, err := copyJobsBeside(app, job.ID)
	if err != nil || len(jobs) == 0 {
		return true, err
	}
	encoded, err := json.Marshal(jobs)
	if err != nil {
		return false, err
	}
	relations, err := nameSettingsCopiedBeside(app, job, string(encoded))
	if err != nil {
		return false, err
	}
	for _, relation := range relations {
		if done, err := relateRowsCopiedBeside(app, job, relation, beside, deadline); err != nil || !done {
			return false, err
		}
	}
	return nameCellsCopiedBeside(app, job, string(encoded), beside, deadline)
}

// nameSettingsCopiedBeside names the copy in the databases' properties and
// views, in both sides of a two-way relation, and gives the relations to a
// database the page's copy copied. Asked again it changes nothing.
func nameSettingsCopiedBeside(app core.App, job storedPageDuplicationJob, jobs string) ([]besideRelation, error) {
	operations, relations := map[string][]graphOperation{}, []besideRelation{}
	for _, kind := range []struct{ name, table, container string }{
		{"property", "leafen_database_properties", "''"}, {"view", "leafen_database_views", "[[item]].[[container_id]]"},
	} {
		settings := []besideSetting{}
		if err := app.DB().NewQuery(`
			SELECT [[item]].[[id]],[[item]].[[page_id]],[[item]].[[data_source_id]],` + kind.container + ` AS [[container_id]],[[item]].[[type]],
				[[item]].[[name]],[[item]].[[position]],[[item]].[[config]],COALESCE([[source]].[[config]],'{}') AS [[source_config]]
			FROM {{leafen_page_duplication_identity_map}} [[made]]
			JOIN {{` + kind.table + `}} [[item]] ON [[item]].[[id]]=[[made]].[[target_id]]
			LEFT JOIN {{` + kind.table + `}} [[source]] ON [[source]].[[id]]=[[made]].[[source_id]]
			WHERE [[made]].[[job_id]] IN (SELECT [[value]] FROM json_each({:jobs})) AND [[made]].[[kind]]={:kind}
			ORDER BY [[item]].[[id]]
		`).Bind(dbx.Params{"jobs": jobs, "kind": kind.name}).All(&settings); err != nil {
			return nil, err
		}
		configs := make([]json.RawMessage, len(settings))
		for index, setting := range settings {
			configs[index] = json.RawMessage(setting.Config)
		}
		configs, err := remapPageDuplicationDatabaseJSON(app, job.ID, configs)
		if err != nil {
			return nil, err
		}
		for index, setting := range settings {
			config := configs[index]
			if kind.name == "property" && setting.Type == graphValueTypeRelation {
				copied := false
				if config, copied, err = pairRelationCopiedBeside(app, job, setting, config, operations); err != nil {
					return nil, err
				}
				if copied {
					relations = append(relations, besideRelation{setting.ID, setting.PageID})
				}
			}
			if sameJSON(config, json.RawMessage(setting.Config)) {
				continue
			}
			operation := setting.property(config)
			if kind.name == "view" {
				operation = graphOperation{Kind: graphOperationKindUpsertView, View: &graphDatabaseView{
					ID: setting.ID, DataSourceID: setting.DataSourceID, ContainerID: setting.ContainerID, Type: setting.Type,
					Name: setting.Name, Position: setting.Position, Config: config,
				}}
			}
			operations[setting.PageID] = append(operations[setting.PageID], operation)
		}
	}
	return relations, writeCopiesBeside(app, job.ActorID, operations)
}

// pairRelationCopiedBeside is a copied relation's settings, `config` already
// naming the copy, related both ways again with the copy of its other side,
// whose settings `operations` takes; and whether it relates to a database the
// page's copy copied.
func pairRelationCopiedBeside(
	app core.App, job storedPageDuplicationJob, setting besideSetting, config json.RawMessage, operations map[string][]graphOperation,
) (json.RawMessage, bool, error) {
	source, next := map[string]any{}, map[string]any{}
	if json.Unmarshal([]byte(setting.SourceConfig), &source) != nil || json.Unmarshal(config, &next) != nil {
		return config, false, nil
	}
	related, _ := source["relationDatabaseId"].(string)
	databases, err := pageDuplicationOwnMappings(app, job.ID, "data_source", []string{related})
	if err != nil || databases[related] == "" || next["relationDatabaseId"] != databases[related] {
		return config, false, err
	}
	pairID, _ := source["relatedPropertyId"].(string)
	pairs, err := pageDuplicationOwnMappings(app, job.ID, "property", []string{pairID})
	if err != nil || pairs[pairID] == "" || next["relatedPropertyId"] != nil {
		return config, true, err
	}
	other := besideSetting{}
	if err := app.DB().NewQuery(`
		SELECT [[item]].[[id]],[[item]].[[page_id]],[[item]].[[data_source_id]],[[item]].[[type]],[[item]].[[name]],[[item]].[[position]],
			[[item]].[[config]],COALESCE([[source]].[[config]],'{}') AS [[source_config]]
		FROM {{leafen_database_properties}} [[item]] LEFT JOIN {{leafen_database_properties}} [[source]] ON [[source]].[[id]]={:source}
		WHERE [[item]].[[id]]={:id}
	`).Bind(dbx.Params{"id": pairs[pairID], "source": pairID}).One(&other); err != nil {
		return config, true, err
	}
	back, backSource := map[string]any{}, map[string]any{}
	if json.Unmarshal([]byte(other.Config), &back) != nil || json.Unmarshal([]byte(other.SourceConfig), &backSource) != nil {
		return config, true, nil
	}
	back["relatedPropertyId"], next["relatedPropertyId"] = setting.ID, other.ID
	for _, side := range []struct{ of, from map[string]any }{{back, backSource}, {next, source}} {
		if name, held := side.from["reciprocalName"]; held {
			side.of["reciprocalName"] = name
		}
	}
	paired, err := json.Marshal(back)
	if err != nil {
		return config, true, err
	}
	operations[other.PageID] = append(operations[other.PageID], other.property(paired))
	config, err = json.Marshal(next)
	return config, true, err
}

// relateRowsCopiedBeside relates a copied relation's rows to the copies of
// those they were related to, as many as there is time for, and says whether
// they all are. The relations are taken in the order of their properties.
func relateRowsCopiedBeside(
	app core.App, job storedPageDuplicationJob, relation besideRelation, beside *pageDuplicationBeside, deadline time.Time,
) (bool, error) {
	reached, after, _ := strings.Cut(beside.Related, ":")
	if reached > relation.propertyID {
		return true, nil
	}
	if reached != relation.propertyID {
		after = ""
	}
	for {
		cells := []besideCell{}
		// CROSS JOIN steps from a cell's few rows, not from all the page's copy made.
		if err := app.DB().NewQuery(besideCellColumnsSQL + `
			FROM {{leafen_database_row_values}} [[cell]] JOIN {{leafen_database_rows}} [[row]] ON [[row]].[[id]]=[[cell]].[[row_id]]
			WHERE [[cell]].[[owner]]={:ownerId} AND [[cell]].[[page_id]]={:pageId} AND [[cell]].[[property_id]]={:propertyId}
				AND [[cell]].[[row_id]]>{:after} AND EXISTS (SELECT 1 FROM json_each([[cell]].[[value]]) [[held]]
					CROSS JOIN {{leafen_page_duplication_identity_map}} [[copied]] ON [[copied]].[[job_id]]={:jobId}
						AND [[copied]].[[kind]]='row' AND [[copied]].[[source_id]]=[[held]].[[value]])
			ORDER BY [[cell]].[[row_id]] LIMIT {:limit}
		`).Bind(dbx.Params{
			"ownerId": job.OwnerID, "pageId": relation.pageID, "propertyId": relation.propertyID, "after": after, "jobId": job.ID,
			"limit": pagesCopiedBesidePerTurn,
		}).All(&cells); err != nil {
			return false, err
		}
		operations := []graphOperation{}
		for _, cell := range cells {
			after = cell.RowID
			rows, err := pageDuplicationOwnMappings(app, job.ID, "row", graphRelationRowIDs(json.RawMessage(cell.Value)))
			if err != nil {
				return false, err
			}
			value, err := remapPageDuplicationRelationValue(json.RawMessage(cell.Value), rows, map[string]struct{}{})
			if err != nil {
				return false, err
			}
			operations = append(operations, cell.write(value, nil))
		}
		if err := writeCopiesBeside(app, job.ActorID, map[string][]graphOperation{relation.pageID: operations}); err != nil {
			return false, err
		}
		beside.Related = relation.propertyID + ":" + after
		if len(cells) < pagesCopiedBesidePerTurn {
			return true, nil
		}
		if time.Now().After(deadline) {
			return false, nil
		}
	}
}

// nameCellsCopiedBeside names the copy in the words of the databases' cells
// that mention or link to the pages it copied, and says whether they all do.
func nameCellsCopiedBeside(
	app core.App, job storedPageDuplicationJob, jobs string, beside *pageDuplicationBeside, deadline time.Time,
) (bool, error) {
	for {
		cells := []besideCell{}
		// From the pages copied, by the cells that name each (page_field_references_schema.go).
		if err := app.DB().NewQuery(besideCellColumnsSQL + `,[[named]].[[block_id]] AS [[place]]
			FROM {{leafen_page_duplication_identity_map}} [[copied]]
			CROSS JOIN {{leafen_block_page_references}} [[named]]
				ON [[named]].[[workspace_id]]={:workspaceId} AND [[named]].[[target_page_id]]=[[copied]].[[source_id]]
			CROSS JOIN {{leafen_page_duplication_identity_map}} [[made]]
				ON [[made]].[[job_id]] IN (SELECT [[value]] FROM json_each({:jobs})) AND [[made]].[[kind]]='row'
				AND [[made]].[[target_id]]=[[named]].[[source_page_id]]
			CROSS JOIN {{leafen_database_rows}} [[row]] ON [[row]].[[id]]=[[named]].[[source_page_id]]
			CROSS JOIN {{leafen_database_row_values}} [[cell]] ON [[cell]].[[row_id]]=[[row]].[[id]]
				AND [[cell]].[[property_id]]=substr([[named]].[[block_id]],length({:prefix} || [[row]].[[id]])+2)
			WHERE [[copied]].[[job_id]]={:jobId} AND [[copied]].[[kind]] IN ('page','row') AND [[named]].[[block_id]]>{:after}
				AND substr([[named]].[[block_id]],1,length({:prefix}))={:prefix} AND [[cell]].[[type]] IN ('title','rich_text')
			GROUP BY [[named]].[[block_id]] ORDER BY [[named]].[[block_id]] LIMIT {:limit}
		`).Bind(dbx.Params{
			"workspaceId": job.WorkspaceID, "jobs": jobs, "jobId": job.ID, "prefix": pageFieldReferenceCellPrefix, "after": beside.Cells,
			"limit": pagesCopiedBesidePerTurn,
		}).All(&cells); err != nil {
			return false, err
		}
		operations := map[string][]graphOperation{}
		for _, cell := range cells {
			beside.Cells = cell.Place
			spans, pageIDs, blockIDs := databaseStoredSpans(cell.Spans), map[string]struct{}{}, map[string]struct{}{}
			collectPageDuplicationSpanTargets(spans, pageIDs, blockIDs)
			pages, blocks, err := rowPageSubPageCopyMappings(app, []string{job.ID}, pageIDs, blockIDs)
			if err != nil {
				return false, err
			}
			pageDuplicationSpanCopy(spans, pages, blocks)
			operations[cell.PageID] = append(operations[cell.PageID], cell.write(json.RawMessage(cell.Value), spans))
		}
		if err := writeCopiesBeside(app, job.ActorID, operations); err != nil {
			return false, err
		}
		if len(cells) < pagesCopiedBesidePerTurn {
			return true, nil
		}
		if time.Now().After(deadline) {
			return false, nil
		}
	}
}

// besideCell is a cell of a copied database, with its row's place.
type besideCell struct {
	PageID          string `db:"page_id"`
	RowID           string `db:"row_id"`
	DataSourceID    string `db:"data_source_id"`
	SubitemParentID string `db:"subitem_parent_id"`
	Position        string `db:"position"`
	PropertyID      string `db:"property_id"`
	Type            string `db:"type"`
	Value           string `db:"value"`
	Spans           string `db:"spans"`
	// Place is the cell's key among what names a page.
	Place string `db:"place"`
}

const besideCellColumnsSQL = `
			SELECT [[cell]].[[page_id]],[[cell]].[[row_id]],[[row]].[[data_source_id]],[[row]].[[subitem_parent_id]],[[row]].[[position]],
				[[cell]].[[property_id]],[[cell]].[[type]],[[cell]].[[value]],[[cell]].[[spans]]`

func (cell besideCell) write(value json.RawMessage, spans []graphTextSpan) graphOperation {
	return graphOperation{Kind: graphOperationKindUpsertRow, Row: &graphDatabaseRow{
		ID: cell.RowID, DataSourceID: cell.DataSourceID, SubitemParentID: optionalDatabaseRowParent(cell.SubitemParentID), Position: cell.Position,
		Values: map[string]graphRowValue{cell.PropertyID: {Type: cell.Type, Value: value, Spans: spans}},
	}}
}

// writeCopiesBeside writes a copy's names on the pages holding the databases,
// no edit of their rows.
func writeCopiesBeside(app core.App, actorID string, operations map[string][]graphOperation) error {
	batches := map[string]*structuralMutationBatch{}
	for _, pageID := range workspaceExportSortedKeys(operations) {
		if len(operations[pageID]) == 0 {
			continue
		}
		page, err := app.FindRecordById(pagesCollection, pageID)
		if err != nil {
			return err
		}
		batch, err := loadStructuralMutationBatch(app, pageID, batches)
		if err != nil {
			return err
		}
		if err := applyDatabaseGraphMutationWithOptions(
			app, batch.doc, page.GetString("owner"), page.GetString("workspace"), pageID, actorID, operations[pageID], nil,
			databaseRecordMutationOptions{PreserveRowEditStamps: true},
		); err != nil {
			return err
		}
	}
	if len(batches) == 0 {
		return nil
	}
	return saveStructuralMutationBatches(app, actorID, batches)
}

// sameJSON says whether two settings read the same, however they are written.
func sameJSON(left, right json.RawMessage) bool {
	var one, other any
	if json.Unmarshal(left, &one) != nil || json.Unmarshal(right, &other) != nil {
		return false
	}
	first, firstErr := json.Marshal(one)
	second, secondErr := json.Marshal(other)
	return firstErr == nil && secondErr == nil && bytes.Equal(first, second)
}
