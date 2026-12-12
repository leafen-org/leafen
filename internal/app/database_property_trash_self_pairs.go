package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A two-way relation to its own database goes to Deleted properties with
// its other side, unasked: deleting either side, a sub-item pair's too,
// takes both there at once, and one ⌘Z brings both back with their values;
// the API's deletion takes both too. Deleting either of the sub-item pair
// also turns sub-items off, so rows stop nesting, and they stop naming
// it: turning them on again brings it back (ensureDatabaseSubitemPair).
// Restored from Deleted properties on its own, a side comes back two-way
// with a new other side, named "<database> (<property>)", while the old
// one stays deleted; the pairs of sub-items and of dependencies come back
// together, as their features name them.

// databaseSelfRelationPartnerOf names the other side of the two-way relation
// to its own database a property is, while that side names it back; "" for
// a one-way or symmetric relation, one to another database, or another type.
func databaseSelfRelationPartnerOf(app core.App, target databasePropertyTrashTarget) (string, error) {
	if target.Type != graphValueTypeRelation {
		return "", nil
	}
	property, config, exists, err := loadDatabaseRelationPairTargetProperty(app, target.Owner, target.ID)
	if err != nil || !exists {
		return "", err
	}
	pair := databaseRelationPairOf(property.ID, property.DataSourceID, property.Type, config)
	if pair == nil || pair.TargetDataSourceID != property.DataSourceID || pair.selfPaired(property.ID) {
		return "", nil
	}
	partner := ""
	err = app.DB().NewQuery(`
		SELECT [[id]] FROM {{leafen_database_properties}}
		WHERE [[owner]] = {:owner} AND [[id]] = {:pairId} AND [[data_source_id]] = {:sourceId}
			AND [[type]] = {:relation} AND json_extract([[config]], '$.relatedPropertyId') = {:propertyId}
	`).Bind(dbx.Params{
		"owner": target.Owner, "pairId": pair.PairPropertyID, "sourceId": property.DataSourceID,
		"relation": graphValueTypeRelation, "propertyId": property.ID,
	}).Row(&partner)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return partner, err
}

// databaseFeaturePairProperty reports whether a property is one of its data
// source's sub-item pair — named by its settings, or the pair turning them on
// makes — or its dependency pair, which keep each other.
func databaseFeaturePairProperty(app core.App, dataSourceID, propertyID string) (bool, error) {
	made, _, err := databaseSubitemPairIDsFor(app, dataSourceID)
	if err != nil || propertyID == made.Parent || propertyID == made.Children {
		return err == nil, err
	}
	var named int
	err = app.DB().NewQuery(`
		SELECT (SELECT COUNT(*) FROM {{leafen_database_task_features}}
				WHERE [[data_source_id]] = {:sourceId}
					AND {:propertyId} IN (COALESCE(json_extract([[subitems_json]], '$.parentPropertyId'), ''),
						COALESCE(json_extract([[subitems_json]], '$.subitemsPropertyId'), '')))
			+ (SELECT COUNT(*) FROM {{leafen_database_dependency_bindings}}
				WHERE [[data_source_id]] = {:sourceId}
					AND {:propertyId} IN ([[predecessor_property_id]], [[successor_property_id]]))
	`).Bind(dbx.Params{"sourceId": dataSourceID, "propertyId": propertyID}).Row(&named)
	return named > 0, err
}

// turnDatabaseSubitemsOffForPair turns a source's sub-items off when a
// property of the pair they nest by leaves, and stops naming the pair.
func turnDatabaseSubitemsOffForPair(app core.App, target databasePropertyTrashTarget) error {
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_database_task_features}} SET
			[[authority_revision]] = [[authority_revision]] + 1,
			[[subitems_json]] = json_remove(json_set([[subitems_json]], '$.enabled', json('false')),
				'$.parentPropertyId', '$.subitemsPropertyId'),
			[[updated_at]] = {:now}
		WHERE [[data_source_id]] = {:sourceId} AND json_type([[subitems_json]]) = 'object'
			AND {:propertyId} IN (COALESCE(json_extract([[subitems_json]], '$.parentPropertyId'), ''),
				COALESCE(json_extract([[subitems_json]], '$.subitemsPropertyId'), ''))
	`).Bind(dbx.Params{
		"sourceId": target.DataSourceID, "propertyId": target.ID,
		"now": time.Now().UTC().Format(time.RFC3339Nano),
	}).Execute()
	return err
}

// databaseSelfRelationNewPairOperation makes a relation to its own database,
// restored from Deleted properties on its own, two-way with a new other side
// while the one it named isn't there naming it back: the pair runner makes
// that side under the name given and relates its rows back
// (database_relation_pairs.go), the old side staying in Deleted properties.
func databaseSelfRelationNewPairOperation(
	ctx context.Context, app core.App, actorID string, target databasePropertyTrashTarget,
) ([]graphOperation, error) {
	if target.Type != graphValueTypeRelation {
		return nil, nil
	}
	property, config, exists, err := loadDatabaseRelationPairTargetProperty(app, target.Owner, target.ID)
	if err != nil || !exists {
		return nil, err
	}
	pair := databaseRelationPairOf(property.ID, property.DataSourceID, property.Type, config)
	if pair == nil || pair.TargetDataSourceID != property.DataSourceID || pair.selfPaired(property.ID) {
		return nil, nil
	}
	if feature, err := databaseFeaturePairProperty(app, property.DataSourceID, property.ID); err != nil || feature {
		return nil, err
	}
	var live int
	if err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_database_properties}}
		WHERE [[owner]] = {:owner} AND [[id]] = {:pairId} AND [[data_source_id]] = {:sourceId}
			AND [[type]] = {:relation} AND json_extract([[config]], '$.relatedPropertyId') = {:propertyId}
			AND ` + databasePropertyNotTrashedSQL("[[id]]"),
	).Bind(dbx.Params{
		"owner": target.Owner, "pairId": pair.PairPropertyID, "sourceId": property.DataSourceID,
		"relation": graphValueTypeRelation, "propertyId": property.ID,
	}).Row(&live); err != nil || live > 0 {
		return nil, err
	}
	title := ""
	if err := app.DB().NewQuery(`SELECT [[title]] FROM {{leafen_data_sources}} WHERE [[owner]] = {:owner} AND [[id]] = {:id}`).
		Bind(dbx.Params{"owner": target.Owner, "id": property.DataSourceID}).Row(&title); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	next := make(map[string]any, len(config)+1)
	for key, value := range config {
		next[key] = value
	}
	names := generatedNamesFor(ctx, app, actorID)
	if title = strings.TrimSpace(title); title == "" {
		title = names.UntitledDatabase
	}
	next["relatedPropertyId"] = core.GenerateDefaultRandomId()
	next["reciprocalName"] = fmt.Sprintf(names.RelatedTo, title, property.Name)
	encoded, err := json.Marshal(next)
	if err != nil {
		return nil, err
	}
	return []graphOperation{{Kind: graphOperationKindUpsertProperty, Property: &graphProperty{
		ID: property.ID, DataSourceID: property.DataSourceID, Type: property.Type,
		Name: property.Name, Position: property.Position, Config: encoded,
	}}}, nil
}
