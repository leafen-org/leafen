package app

import (
	"encoding/json"
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A row says more than its own words. A rollup shows what its related rows
// say, and a formula what it reads of them, however many relations over
// (databaseComputedReach): where one of those came from outside, an agent that
// reads the row has read its words as one that reads it there has. It is
// followed as it is read, as a synced block is, and by the relations of the row
// itself: one that is related to nothing from outside shows nothing of it. What
// only counts or adds up its related rows says none of their words.

// broughtShownByValues is one of the pages that came from outside whose words
// the rollups and formulas of any of these show, those of them that are rows;
// "" for none.
func broughtShownByValues(app core.App, ids []string) (string, error) {
	pageID := ""
	given, err := json.Marshal(ids)
	if err != nil {
		return "", err
	}
	sources := []struct {
		ID    string `db:"data_source_id"`
		Owner string `db:"owner"`
	}{}
	if err := queryAll(app.DB().NewQuery(`SELECT DISTINCT [[row]].[[data_source_id]], [[row]].[[owner]] FROM json_each({:ids}) [[one]]
		CROSS JOIN {{leafen_database_rows}} [[row]] ON [[row]].[[id]] = [[one]].[[value]]`).Bind(dbx.Params{"ids": string(given)}), &sources); err != nil {
		return "", err
	}
	relations := map[string]string{}
	for _, source := range sources {
		read, err := relationsValuesRead(app, source.Owner, source.ID)
		if err != nil {
			return "", err
		}
		maps.Copy(relations, read)
	}
	if len(relations) == 0 {
		return "", nil
	}
	followed, err := json.Marshal(slices.Collect(maps.Keys(relations)))
	if err != nil {
		return "", err
	}
	_, err = queryRow(app.DB().NewQuery(`WITH RECURSIVE [[followed]] AS MATERIALIZED (SELECT [[value]] AS [[id]] FROM json_each({:relations})),
		[[read]]([[page]]) AS (SELECT [[value]] FROM json_each({:ids})
			UNION SELECT [[item]].[[target_row_id]] FROM [[read]]
				CROSS JOIN {{leafen_database_relation_items}} [[item]] ON [[item]].[[row_id]] = [[read]].[[page]] AND [[item]].[[property_id]] IN (SELECT [[id]] FROM [[followed]]))
		`+broughtPagesSQL("[[read]]")+` LIMIT 1`).Bind(dbx.Params{"ids": string(given), "relations": string(followed)}), &pageID)
	return pageID, err
}

// relationsValuesRead are the relations by which a data source's rows show the
// words of others, over every source between: those its formulas read, and
// those of its rollups that show what they gather. None for one with neither.
func relationsValuesRead(app core.App, owner, sourceID string) (map[string]string, error) {
	properties, err := loadRollupReachProperties(app, owner, sourceID)
	if err != nil {
		return nil, err
	}
	reach := newDatabaseComputedReach()
	reach.load(sourceID, properties)
	for _, property := range properties {
		if property.Type == graphValueTypeRollup {
			// dropped read: one that can't be read works out nothing
			config, err := decodeDatabaseComputedConfig(property.Config)
			if _, _, function := config.rollupFields(); err != nil || !databaseRollupShowsValues(function) {
				continue
			}
		} else if property.Type != graphValueTypeFormula {
			continue
		}
		reach.read(sourceID, property.ID)
	}
	for hop := 0; hop < databaseRollupReachLimit; hop++ {
		waiting := slices.DeleteFunc(reach.waiting(), func(id string) bool { return !reach.asked(id) })
		if len(waiting) == 0 {
			break
		}
		for _, id := range waiting {
			there, err := loadRollupReachProperties(app, owner, id)
			if err != nil {
				return nil, err
			}
			reach.load(id, there)
		}
	}
	return reach.Targets, nil
}

// noteRelatedGiven is noteOutsideReads for the rows an answer gives beside the
// one asked for, with their values, as it is related to them.
func noteRelatedGiven(event *core.RequestEvent, userID string, related []databaseRowPageRelatedPageWire) {
	reads := []contentRead{}
	for _, one := range related {
		if len(one.Values) > 0 {
			reads = append(reads, contentRead{Kind: "row", ID: one.ID, How: contentReadList})
		}
	}
	noteOutsideReads(event.App, contentReaderOf(event.App, userID), reads)
}
