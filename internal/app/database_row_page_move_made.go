package app

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a row's move makes in the database it goes into — the properties its
// values brought along, the options they added to a select it has, sub-items
// turned on for those that came with it — goes with the row as the move is
// undone: the move back names the move it undoes (undoes, its requestId), and
// the database is as it was before. Moved back by hand, a row leaves them.
//
// Only what the move made goes, and only while it is still what it was: a
// property renamed or changed since, one whose value the row's own database
// can't take back, or one anything else uses by now (databasePropertyUse) —
// another row's value, a view, a formula, an automation, a template — stays,
// as does one the person may no longer delete. The move keeps what it made in
// its receipt on the page of the database it went into, as a change of dates
// keeps what undoes it (databaseDateCommand); a receipt let go after its 30
// days leaves everything where it is.

type databaseRowPageMoveMade struct {
	DataSourceID string                            `json:"source"`
	Properties   []databaseRowPageMoveMadeProperty `json:"properties,omitempty"`
	Options      []databaseRowPageMoveMadeOption   `json:"options,omitempty"`
	Subitems     *databaseRowPageMoveMadeSubitems  `json:"subitems,omitempty"`
}

// databaseRowPageMoveMadeProperty is a property the move made of the
// property From of the database the row left: as the change stored it, its
// settings but for its options by their digest.
type databaseRowPageMoveMadeProperty struct {
	ID       string `json:"id"`
	From     string `json:"from"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Settings string `json:"settings"`
}

// databaseRowPageMoveMadeOption is an option added to a property the
// database had, for the option From of the row's own database.
type databaseRowPageMoveMadeOption struct {
	PropertyID string `json:"property"`
	ID         string `json:"id"`
	From       string `json:"from"`
	Name       string `json:"name"`
	Color      string `json:"color"`
}

// databaseRowPageMoveMadeSubitems are sub-items turned on for the ones that
// came along: the settings before, and those written by their digest.
type databaseRowPageMoveMadeSubitems struct {
	Before string `json:"before"`
	Set    string `json:"set"`
}

func (made *databaseRowPageMoveMade) empty() bool {
	return made == nil || len(made.Properties) == 0 && len(made.Options) == 0 && made.Subitems == nil
}

// databaseSettingsDigest names settings by what they say, without the keys
// left out, whatever order they were written in.
func databaseSettingsDigest(settings string, without ...string) string {
	value := map[string]any{}
	// dropped read: settings that don't read are named by their text
	if json.Unmarshal([]byte(settings), &value) == nil {
		for _, key := range without {
			delete(value, key)
		}
		// A status's groups name its options, which stand on their own.
		groups, _ := value["statusGroups"].([]any)
		for _, group := range groups {
			if named, ok := group.(map[string]any); ok && slices.Contains(without, "options") {
				delete(named, "optionIds")
			}
		}
		if encoded, err := json.Marshal(value); err == nil {
			settings = string(encoded)
		}
	}
	digest := sha256.Sum256([]byte(settings))
	return hex.EncodeToString(digest[:12])
}

// asStored reads the properties made as the change stored them.
func (made *databaseRowPageMoveMade) asStored(app core.App) error {
	if made == nil {
		return nil
	}
	stored := made.Properties[:0]
	for _, property := range made.Properties {
		config := ""
		found, err := queryRow(app.DB().NewQuery(`SELECT [[name]], [[type]], [[config]] FROM {{leafen_database_properties}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": property.ID}), &property.Name, &property.Type, &config)
		if err != nil {
			return err
		}
		if found {
			property.Settings = databaseSettingsDigest(config, "options")
			stored = append(stored, property)
		}
	}
	made.Properties = stored
	return nil
}

// moveUndone is what the move the rows' mover undoes made in the database
// they leave, and when, as its receipt on the page of that database has it;
// nothing when no move is undone, or it went somewhere else.
func (authority databaseRowPageAuthority) moveUndone(app core.App) (*databaseRowPageMoveMade, int64, error) {
	if authority.mover.undoes == "" {
		return nil, 0, nil
	}
	counts, created := "", int64(0)
	err := app.DB().NewQuery(`SELECT [[counts_json]], [[created]] FROM {{leafen_graph_mutations}}
		WHERE [[owner]] = {:owner} AND [[page_id]] = {:page} AND [[mutation_id]] = {:mutation}`).
		Bind(dbx.Params{"owner": authority.OwnerID, "page": authority.ContainerPageID, "mutation": authority.mover.undoes}).Row(&counts, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	receipt := storedGraphMutationReceipt{}
	if err := json.Unmarshal([]byte(counts), &receipt); err != nil {
		return nil, 0, err
	}
	if made := receipt.MoveMade; !made.empty() && made.DataSourceID == authority.DataSourceID {
		return made, created, nil
	}
	return nil, 0, nil
}

// optionsBack are the options home has that a property's values, taken there
// by the move, came from, by the options they are now: a property made with
// home's own keeps their IDs, whatever they are named since.
func (made *databaseRowPageMoveMade) optionsBack(propertyID string, home *databaseRowPageMoveOptions) map[string]string {
	if made == nil {
		return nil
	}
	back := map[string]string{}
	copied := slices.ContainsFunc(made.Properties, func(property databaseRowPageMoveMadeProperty) bool { return property.ID == propertyID })
	for _, option := range home.options {
		id, _ := option["id"].(string)
		if copied {
			back[id] = id
		}
		for _, added := range made.Options {
			if added.PropertyID == propertyID && added.From == id {
				back[added.ID] = id
			}
		}
	}
	return back
}

// databaseRowPageMoveTakenBack is what an undone move's database lets go of
// as the rows leave it.
type databaseRowPageMoveTakenBack struct {
	// Operations are the changes of its page: its properties deleted, its
	// options and the views that listed them written without them.
	Operations []graphOperation
	subitems   *databaseRowPageMoveMadeSubitems
}

// planDatabaseRowPageMoveTakenBack plans what goes from the database the rows
// leave, authority's, as they go back to targetPageID with the values planned.
func planDatabaseRowPageMoveTakenBack(
	app core.App, authority databaseRowPageAuthority, targetPageID string, rowIDs []string, values databaseRowPageMoveValues,
) (databaseRowPageMoveTakenBack, error) {
	taken, pageID, sourceID := databaseRowPageMoveTakenBack{}, authority.ContainerPageID, authority.DataSourceID
	made, created, err := authority.moveUndone(app)
	if err != nil || made == nil {
		return taken, err
	}
	if held, err := authority.mover.heldFrom(app, pageID, sourceID); err != nil || held {
		return taken, err
	}
	use := &databasePropertyUse{
		app: app, ownerID: authority.OwnerID, workspaceID: authority.WorkspaceID, pageID: pageID, dataSourceID: sourceID,
		// The receipt is written once the change is made.
		leaving: rowIDs, since: created - time.Minute.Milliseconds(),
	}
	waiting := map[string]bool{}
	for _, cells := range values.Kept {
		for _, cell := range cells {
			waiting[cell.PropertyID] = true
		}
	}
	mayDelete := func(propertyID string) (bool, error) {
		_, err := authorizeDatabasePropertyDeletion(app, authority.mover.principalID, pageID, propertyID)
		if storageFailure(err) {
			return false, err
		}
		return err == nil, nil
	}
	gone := []string{}
	for _, property := range made.Properties {
		stored, exists, err := loadDatabasePropertyRecord(app, pageID, property.ID)
		if err != nil {
			return taken, err
		}
		config, err := json.Marshal(stored.Config)
		if err != nil {
			return taken, err
		}
		if !exists || waiting[property.ID] || stored.DataSourceID != sourceID || stored.Name != property.Name || stored.Type != property.Type ||
			databaseSettingsDigest(string(config), "options") != property.Settings {
			continue
		}
		if home, err := values.optionsAtHome(app, targetPageID, property, stored.Config); err != nil {
			return taken, err
		} else if !home {
			continue
		}
		if may, err := mayDelete(property.ID); err != nil {
			return taken, err
		} else if !may {
			continue
		}
		used, err := use.ofProperty(property.ID, property.Name)
		if err != nil {
			return taken, err
		}
		if !used {
			gone = append(gone, property.ID)
		}
	}
	listed := slices.Clone(gone)
	options := map[string][]string{}
	for _, option := range made.Options {
		if waiting[option.PropertyID] || slices.Contains(gone, option.PropertyID) {
			continue
		}
		if used, err := use.ofOption(option.PropertyID, option.ID); err != nil {
			return taken, err
		} else if !used {
			options[option.PropertyID] = append(options[option.PropertyID], option.ID)
		}
	}
	for _, propertyID := range slices.Sorted(maps.Keys(options)) {
		operation, left, err := databaseOptionsUnmade(app, pageID, sourceID, propertyID, options[propertyID], made.Options)
		if err != nil {
			return taken, err
		}
		if len(left) == 0 {
			continue
		}
		if may, err := mayDelete(propertyID); err != nil {
			return taken, err
		} else if !may {
			continue
		}
		taken.Operations = append(taken.Operations, operation)
		listed = append(listed, left...)
	}
	pair := []string{}
	if taken.subitems, pair, err = databaseSubitemsUnmade(app, use, made.Subitems); err != nil {
		return taken, err
	}
	listed = append(listed, pair...)
	if len(listed) > 0 {
		views, err := databaseViewsWithoutListings(app, pageID, listed)
		if err != nil {
			return taken, err
		}
		taken.Operations = append(taken.Operations, views...)
	}
	for _, propertyID := range gone {
		taken.Operations = append(taken.Operations, graphOperation{
			Kind: graphOperationKindDeleteProperty, PropertyDeletion: &graphDatabaseDelete{ID: propertyID},
		})
	}
	return taken, nil
}

// optionsAtHome reports whether each option the property has is one of the
// property's its values go back to, by its name and color: an option someone
// added or changed since isn't lost with it.
func (values databaseRowPageMoveValues) optionsAtHome(
	app core.App, targetPageID string, property databaseRowPageMoveMadeProperty, config map[string]any,
) (bool, error) {
	options := databasePropertyConversionOptions(config)
	if len(options) == 0 {
		return true, nil
	}
	homeID := property.From
	for addedID, from := range values.AddedFrom {
		if from == property.ID {
			homeID = addedID
		}
	}
	home, changed := values.Options[homeID]
	if !changed {
		if stored, exists, err := loadDatabasePropertyRecord(app, targetPageID, homeID); err != nil {
			return false, err
		} else if exists {
			home = databasePropertyConversionOptions(stored.Config)
		} else if index := slices.IndexFunc(values.Added, func(added graphProperty) bool { return added.ID == homeID }); index >= 0 {
			added := map[string]any{}
			// dropped read: settings that don't read have no option
			_ = json.Unmarshal(values.Added[index].Config, &added)
			home = databasePropertyConversionOptions(added)
		}
	}
	said := func(option map[string]any) string {
		name, _ := option["name"].(string)
		color, _ := option["color"].(string)
		return strings.TrimSpace(name) + "\x00" + color
	}
	there := map[string]bool{}
	for _, option := range home {
		there[said(option)] = true
	}
	return !slices.ContainsFunc(options, func(option map[string]any) bool { return !there[said(option)] }), nil
}

// databaseOptionsUnmade is the property written without the options of those
// named that are still as the move made them, and which they are.
func databaseOptionsUnmade(
	app core.App, pageID, sourceID, propertyID string, optionIDs []string, made []databaseRowPageMoveMadeOption,
) (graphOperation, []string, error) {
	stored, exists, err := loadDatabasePropertyRecord(app, pageID, propertyID)
	if err != nil || !exists || stored.DataSourceID != sourceID {
		return graphOperation{}, nil, err
	}
	left := []string{}
	kept := slices.DeleteFunc(slices.Clone(databasePropertyConversionOptions(stored.Config)), func(option map[string]any) bool {
		unmade := slices.ContainsFunc(made, func(each databaseRowPageMoveMadeOption) bool {
			return slices.Contains(optionIDs, each.ID) && len(option) == 3 && option["id"] == each.ID && option["name"] == each.Name && option["color"] == each.Color
		})
		if unmade {
			left = append(left, option["id"].(string))
		}
		return unmade
	})
	if len(left) == 0 {
		return graphOperation{}, nil, nil
	}
	operation, err := databaseRowPageMovePropertyOperation(app, pageID, propertyID, kept)
	return operation, left, err
}

// databaseViewsWithoutListings writes the page's views that list a property
// or an option going without it.
func databaseViewsWithoutListings(app core.App, pageID string, ids []string) ([]graphOperation, error) {
	views, err := loadDatabaseViewRecords(app, pageID)
	if err != nil {
		return nil, err
	}
	operations := []graphOperation{}
	for _, viewID := range slices.Sorted(maps.Keys(views)) {
		view := views[viewID]
		config, listed := withoutDatabaseListings(view.Config, ids)
		if !listed {
			continue
		}
		encoded, err := json.Marshal(config)
		if err != nil {
			return nil, err
		}
		operations = append(operations, graphOperation{Kind: graphOperationKindUpsertView, View: &graphDatabaseView{
			ID: viewID, DataSourceID: view.DataSourceID, ContainerID: view.ContainerID, Type: view.Type,
			Name: view.Name, Position: view.Position, Config: encoded,
		}})
	}
	return operations, nil
}

// databaseSubitemsUnmade is what sub-items go back to, where the move turned
// them on and nothing uses them since: no row but the ones leaving is under
// another, and their Parent item and Sub-items, made once they were on, are as
// they were made and unused: those two go too. Nil leaves them on.
func databaseSubitemsUnmade(
	app core.App, use *databasePropertyUse, made *databaseRowPageMoveMadeSubitems,
) (*databaseRowPageMoveMadeSubitems, []string, error) {
	if made == nil {
		return nil, nil, nil
	}
	settings := ""
	found, err := queryRow(app.DB().NewQuery(`SELECT [[subitems_json]] FROM {{leafen_database_task_features}} WHERE [[data_source_id]] = {:source}`).
		Bind(dbx.Params{"source": use.dataSourceID}), &settings)
	if err != nil || !found || databaseSettingsDigest(settings, "parentPropertyId", "subitemsPropertyId") != made.Set {
		return nil, nil, err
	}
	leaving, err := json.Marshal(use.leaving)
	if err != nil {
		return nil, nil, err
	}
	if nested, err := use.holds(`SELECT EXISTS (SELECT 1 FROM {{leafen_database_rows}} WHERE [[owner]] = {:owner} AND [[page_id]] = {:page}
		AND [[data_source_id]] = {:source} AND [[subitem_parent_id]] != '' AND [[id]] NOT IN (SELECT [[value]] FROM json_each({:leaving})))`,
		dbx.Params{"leaving": string(leaving)}); err != nil || nested {
		return nil, nil, err
	}
	pairs, err := loadDatabaseSubitemPairs(app, []string{use.dataSourceID})
	if err != nil {
		return nil, nil, err
	}
	pair, paired := pairs[use.dataSourceID]
	if !paired || strings.Contains(made.Before, `"parentPropertyId"`) {
		return made, nil, nil
	}
	use.together = []string{pair.Parent, pair.Children}
	for _, propertyID := range use.together {
		name, asMade := "", 0
		if found, err := queryRow(app.DB().NewQuery(`SELECT [[name]], [[updated]] = [[created]] FROM {{leafen_database_properties}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": propertyID}), &name, &asMade); err != nil || !found || asMade == 0 {
			return nil, nil, err
		}
		if used, err := use.ofProperty(propertyID, name); err != nil || used {
			return nil, nil, err
		}
	}
	return made, use.together, nil
}

// finish turns sub-items off again once the rows are out of the database,
// their Parent item and Sub-items deleted as turning them off without keeping
// the properties deletes them.
func (taken databaseRowPageMoveTakenBack) finish(app core.App, actorID, pageID, sourceID string) error {
	if taken.subitems == nil {
		return nil
	}
	if !strings.Contains(taken.subitems.Before, `"parentPropertyId"`) {
		if _, err := app.DB().NewQuery(`UPDATE {{leafen_database_task_features}}
			SET [[subitems_json]] = json_set([[subitems_json]], '$.enabled', json('false'), '$.propertyDisposition', 'remove')
			WHERE [[data_source_id]] = {:source}`).Bind(dbx.Params{"source": sourceID}).Execute(); err != nil {
			return err
		}
		if err := dropDatabaseSubitemPair(app, actorID, pageID, sourceID); err != nil {
			return err
		}
	}
	_, err := app.DB().NewQuery(`UPDATE {{leafen_database_task_features}} SET [[subitems_json]] = {:before},
		[[authority_revision]] = [[authority_revision]] + 1, [[updated_at]] = {:now} WHERE [[data_source_id]] = {:source}`).
		Bind(dbx.Params{"before": taken.subitems.Before, "source": sourceID, "now": time.Now().UTC().Format(time.RFC3339Nano)}).Execute()
	return err
}
