package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// refuseRelationsIntoHeldDatabases refuses a relation property made to a
// database being taken back, or turned to or from one, whose other side is
// made, changed or taken away there. One left as it relates, its name or
// place changed, goes on.
func refuseRelationsIntoHeldDatabases(app core.App, principalID, ownerID string, operations []graphOperation) error {
	next := map[string]*databaseRelationPair{}
	for _, operation := range operations {
		if operation.Kind != graphOperationKindUpsertProperty || operation.Property == nil {
			continue
		}
		config := map[string]any{}
		// One that doesn't parse is refused as the change is checked.
		_ = json.Unmarshal(operation.Property.Config, &config)
		next[operation.Property.ID] = relationOutOf(operation.Property.Type, config)
	}
	if len(next) == 0 {
		return nil
	}
	stored, err := loadDatabaseRelationPairProperties(app, ownerID, slices.Collect(maps.Keys(next)))
	if err != nil {
		return err
	}
	related := map[string]bool{}
	for id, relation := range next {
		before := relationOutOf(stored[id].Type, stored[id].Config)
		if before != nil && relation != nil && *before == *relation {
			continue
		}
		for _, side := range []*databaseRelationPair{before, relation} {
			if side != nil {
				related[side.TargetDataSourceID] = true
			}
		}
	}
	if len(related) == 0 {
		return nil
	}
	sources, err := json.Marshal(slices.Collect(maps.Keys(related)))
	if err != nil {
		return err
	}
	pageID := ""
	err = app.DB().NewQuery(`
		SELECT [[move]].[[source_page_id]] FROM {{leafen_block_move_jobs}} [[move]]
		JOIN {{leafen_block_move_database_scopes}} [[scope]] ON [[scope]].[[job_id]]=[[move]].[[job_id]]
		WHERE ` + blockMoveActiveFenceSQL("[[move]]") + ` AND [[move]].[[phase]]='rolling_back'
			AND [[scope]].[[data_source_id]] IN (SELECT [[value]] FROM json_each({:sources})) LIMIT 1
	`).Bind(dbx.Params{"sources": string(sources)}).Row(&pageID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return relationTargetHeld(app, principalID, pageID, errRelationTargetUnreadable)
}

// relationOutOf is what a relation property relates to, and the property
// kept on that side, if any; nil for any other property.
func relationOutOf(valueType string, config map[string]any) *databaseRelationPair {
	target, _ := config["relationDatabaseId"].(string)
	if valueType != graphValueTypeRelation || target == "" {
		return nil
	}
	pair, _ := config["relatedPropertyId"].(string)
	return &databaseRelationPair{TargetDataSourceID: target, PairPropertyID: pair}
}
