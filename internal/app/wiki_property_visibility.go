package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A wiki's page shows a property in its bar under the title as its
// database's pages show it — the property's own "속성 표시 여부"
// (hideWhenEmpty, hideInPagePanel) — and the rest under "⋯": a property
// shown always, or while it holds a value, stands in the bar in the page's
// order; one hidden, or empty while hidden when empty, goes under "⋯". A
// wiki starts its Owner, Verification and Tags shown always, in that order
// before the rest, its Last edited time hidden always, and a property added
// to it by its table's "+" or its API hidden while empty, whatever its type
// (a formula and a rollup hide while they show nothing, a box while
// unticked; the times and people a page records of itself, never empty,
// show, their menu ticking neither of its two choices), one added under a
// page's "⋯" hidden always (the web says so as it makes it): a wiki made here starts
// so (wikiDatabaseOperations), a property made in a wiki's data source
// with no word on how its pages show it starts hidden while empty
// (withWikiNewPropertyVisibility), and the
// wikis made before took the same once (settleWikiPropertyVisibility,
// migration 887, then settleWikiComputedPropertyVisibility, migration 888,
// for the types 887 left).

// wikiPropertyAlwaysHasValue names the types migration 887 left as they
// were, the web then offering them no "hide when empty"; migration 888
// gives them a wiki's start.
var wikiPropertyAlwaysHasValue = map[string]bool{
	graphValueTypeTitle: true, graphValueTypeFormula: true, graphValueTypeRollup: true, graphValueTypeUniqueID: true,
	graphValueTypeCreatedTime: true, graphValueTypeLastEditedTime: true, graphValueTypeCreatedBy: true, graphValueTypeLastEditedBy: true,
}

// wikiOwnPropertyPagePosition is the place in its pages' order of a wiki's
// own property, the index-th of Owner, Verification, Tags and Last edited
// time (the web's nthPosition, rowPropertiesModel.ts).
func wikiOwnPropertyPagePosition(index int) string {
	return fmt.Sprintf("a%08d", index)
}

// decodedPropertyConfig reads a property's settings, its numbers kept as
// written; settings that aren't an object read as none.
func decodedPropertyConfig(raw []byte) (map[string]any, bool) {
	config := map[string]any{}
	if len(bytes.TrimSpace(raw)) == 0 {
		return config, true
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if decoder.Decode(&config) != nil || config == nil {
		return nil, false
	}
	return config, true
}

// propertyVisibilityChosen tells settings that say how the pages show the property.
func propertyVisibilityChosen(config map[string]any) bool {
	_, whenEmpty := config["hideWhenEmpty"]
	_, hidden := config["hideInPagePanel"]
	return whenEmpty || hidden
}

// withWikiNewPropertyVisibility gives each property the operations make in
// a wiki's data source, saying nothing of how its pages show it, a wiki's
// start: hidden while empty. The caller's operations stay as they were.
func withWikiNewPropertyVisibility(app core.App, owner string, operations []graphOperation) ([]graphOperation, error) {
	copied := false
	wikis := map[string]bool{}
	for index, operation := range operations {
		if operation.Kind != graphOperationKindUpsertProperty || operation.Property == nil ||
			operation.Property.Type == graphValueTypeTitle {
			continue
		}
		property := *operation.Property
		config, ok := decodedPropertyConfig(property.Config)
		if !ok || propertyVisibilityChosen(config) {
			continue
		}
		wiki, seen := wikis[property.DataSourceID]
		if !seen {
			count := 0
			if err := app.DB().NewQuery(`
				SELECT COUNT(*) FROM {{leafen_data_sources}} WHERE [[owner]] = {:owner} AND [[id]] = {:id} AND [[wiki]] = 1
			`).Bind(dbx.Params{"owner": owner, "id": property.DataSourceID}).Row(&count); err != nil {
				return nil, err
			}
			wiki = count > 0
			wikis[property.DataSourceID] = wiki
		}
		if !wiki {
			continue
		}
		stored := 0
		if err := app.DB().NewQuery(`
			SELECT COUNT(*) FROM {{leafen_database_properties}} WHERE [[owner]] = {:owner} AND [[id]] = {:id}
		`).Bind(dbx.Params{"owner": owner, "id": property.ID}).Row(&stored); err != nil {
			return nil, err
		}
		if stored > 0 {
			continue
		}
		config["hideWhenEmpty"] = true
		raw, err := json.Marshal(config)
		if err != nil {
			return nil, err
		}
		property.Config = raw
		if !copied {
			operations, copied = append([]graphOperation(nil), operations...), true
		}
		operations[index] = graphOperation{Kind: graphOperationKindUpsertProperty, Property: &property}
	}
	return operations, nil
}

// settleWikiPropertyVisibility gives the wikis made before their pages'
// start once (migration 887): in a wiki with no page order yet, its Owner,
// Verification, Tags and Last edited time lead the page in that order; its
// Last edited time hides always and its other properties while empty, each
// one nobody said how its pages show.
func settleWikiPropertyVisibility(app core.App) error {
	sources := []struct {
		ID           string `db:"id"`
		Owner        string `db:"owner"`
		OwnerID      string `db:"wiki_owner_property_id"`
		Verification string `db:"wiki_verification_property_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[owner]], [[wiki_owner_property_id]], [[wiki_verification_property_id]]
		FROM {{leafen_data_sources}} WHERE [[wiki]] = 1 ORDER BY [[id]]
	`).All(&sources); err != nil {
		return err
	}
	now := time.Now().UTC().UnixMilli()
	settled := 0
	for _, source := range sources {
		properties := []struct {
			ID     string `db:"id"`
			Type   string `db:"type"`
			Config string `db:"config"`
		}{}
		if err := app.DB().NewQuery(`
			SELECT [[id]], [[type]], [[config]] FROM {{leafen_database_properties}}
			WHERE [[owner]] = {:owner} AND [[data_source_id]] = {:source} ORDER BY [[id]]
		`).Bind(dbx.Params{"owner": source.Owner, "source": source.ID}).All(&properties); err != nil {
			return err
		}
		configs := make([]map[string]any, len(properties))
		ordered := false
		for index, property := range properties {
			configs[index], _ = decodedPropertyConfig([]byte(property.Config))
			if position, _ := configs[index]["pagePosition"].(string); position != "" {
				ordered = true
			}
		}
		for index, property := range properties {
			config := configs[index]
			if config == nil {
				continue
			}
			lastEdited := property.Type == graphValueTypeLastEditedTime && strings.HasPrefix(property.ID, "wiki-edited-")
			own := []bool{property.ID == source.OwnerID && source.OwnerID != "",
				property.ID == source.Verification && source.Verification != "", isWikiTagsPropertyID(property.ID), lastEdited}
			changed := false
			for place, is := range own {
				if is && !ordered {
					config["pagePosition"], changed = wikiOwnPropertyPagePosition(place), true
				}
			}
			if !propertyVisibilityChosen(config) {
				switch {
				case lastEdited:
					config["hideInPagePanel"], changed = true, true
				case !own[0] && !own[1] && !own[2] && !wikiPropertyAlwaysHasValue[property.Type]:
					config["hideWhenEmpty"], changed = true, true
				}
			}
			if !changed {
				continue
			}
			raw, err := json.Marshal(config)
			if err != nil {
				return err
			}
			if _, err := app.DB().NewQuery(`
				UPDATE {{leafen_database_properties}} SET [[config]] = {:config}, [[updated]] = {:updated}
				WHERE [[owner]] = {:owner} AND [[id]] = {:id}
			`).Bind(dbx.Params{"config": string(raw), "updated": now, "owner": source.Owner, "id": property.ID}).Execute(); err != nil {
				return err
			}
			settled++
		}
	}
	if settled > 0 {
		app.Logger().Info("wikis' properties took a wiki's start on their pages", "properties", settled)
	}
	return nil
}

// settleWikiComputedPropertyVisibility gives the properties migration 887
// left in the wikis made before — a formula, a rollup, an ID, and the times
// and people a page records of itself — a wiki's start once (migration
// 888): hidden while empty, each one nobody said how its pages show.
func settleWikiComputedPropertyVisibility(app core.App) error {
	properties := []struct {
		ID     string `db:"id"`
		Owner  string `db:"owner"`
		Type   string `db:"type"`
		Config string `db:"config"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT p.[[id]], p.[[owner]], p.[[type]], p.[[config]] FROM {{leafen_database_properties}} p
		JOIN {{leafen_data_sources}} s ON s.[[owner]] = p.[[owner]] AND s.[[id]] = p.[[data_source_id]]
		WHERE s.[[wiki]] = 1 ORDER BY p.[[owner]], p.[[id]]
	`).All(&properties); err != nil {
		return err
	}
	now := time.Now().UTC().UnixMilli()
	settled := 0
	for _, property := range properties {
		// The wiki's own Owner, Verification and Tags show always with no word said, and 887 settled the rest.
		if property.Type == graphValueTypeTitle || !wikiPropertyAlwaysHasValue[property.Type] {
			continue
		}
		config, ok := decodedPropertyConfig([]byte(property.Config))
		if !ok || propertyVisibilityChosen(config) {
			continue
		}
		config["hideWhenEmpty"] = true
		raw, err := json.Marshal(config)
		if err != nil {
			return err
		}
		if _, err := app.DB().NewQuery(`
			UPDATE {{leafen_database_properties}} SET [[config]] = {:config}, [[updated]] = {:updated}
			WHERE [[owner]] = {:owner} AND [[id]] = {:id}
		`).Bind(dbx.Params{"config": string(raw), "updated": now, "owner": property.Owner, "id": property.ID}).Execute(); err != nil {
			return err
		}
		settled++
	}
	if settled > 0 {
		app.Logger().Info("wikis' computed properties took a wiki's start on their pages", "properties", settled)
	}
	return nil
}

func validateWikiPropertyVisibility(app core.App) error {
	for _, table := range []string{"leafen_data_sources", "leafen_database_properties"} {
		if !app.HasTable(table) {
			return fmt.Errorf("wiki property visibility: the table %s is missing", table)
		}
	}
	return nil
}
