package app

import (
	"encoding/json"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

// Whether anything uses a property of a database, or one of its options, but
// the rows that are leaving it: another row holds a value, in the trash too,
// or keeps one for its return; a template fills it; a view filters, sorts,
// groups or adds by it; a formula, a rollup, a button or an automation reads
// or writes it; a rule shares pages by it or someone's access to it is set; a
// comment is on it; the page layout pins it or gives it a place of its own.
// Where a property only stands among the others — a view's order, the ones it
// shows or hides, a column's width, the property group's order — nothing uses
// it: a view writes those for every property as one of them is moved.

// databaseEmptyCellValuesSQL are the stored values of a cell that hold nothing.
const databaseEmptyCellValuesSQL = `('', 'null', '""', '[]', '{}', 'false')`

type databasePropertyUse struct {
	app                                        core.App
	ownerID, workspaceID, pageID, dataSourceID string
	// leaving are the rows that go, whose values and comments don't count.
	leaving []string
	// together are the properties that go with it, which may name each other.
	together []string
	// since is when what is asked about was made, in milliseconds: nothing
	// written before it names it, and a formula written before means something
	// else by its name.
	since int64
	// What every question reads alike, once read.
	reading map[string]bool
	buttons []string
}

// ofProperty reports whether anything uses the property.
func (use *databasePropertyUse) ofProperty(propertyID, name string) (bool, error) {
	leaving, err := json.Marshal(use.leaving)
	if err != nil {
		return true, err
	}
	const empty = databaseEmptyCellValuesSQL
	for _, query := range []string{
		`SELECT EXISTS (SELECT 1 FROM {{leafen_database_row_values}} WHERE [[owner]] = {:owner} AND [[page_id]] = {:page}
			AND [[property_id]] = {:id} AND [[value]] NOT IN ` + empty + ` AND [[row_id]] NOT IN (SELECT [[value]] FROM json_each({:leaving})))`,
		`SELECT EXISTS (SELECT 1 FROM {{leafen_database_row_kept_values}} WHERE [[property_id]] = {:id}
			AND [[value]] NOT IN ` + empty + ` AND [[page_id]] NOT IN (SELECT [[value]] FROM json_each({:leaving})))`,
		// Its type changed, or put in Deleted properties; pages shared or its access set by it.
		`SELECT EXISTS (SELECT 1 FROM {{leafen_database_property_conversions}} WHERE [[property_id]] = {:id})
			OR EXISTS (SELECT 1 FROM {{leafen_database_property_trash}} WHERE [[property_id]] = {:id})
			OR EXISTS (SELECT 1 FROM {{leafen_database_page_rules}} WHERE [[data_source_id]] = {:source} AND [[property_id]] = {:id})
			OR EXISTS (SELECT 1 FROM {{leafen_database_property_access}} WHERE [[data_source_id]] = {:source} AND [[property_id]] = {:id})
			OR EXISTS (SELECT 1 FROM {{leafen_database_task_features}} WHERE [[data_source_id]] = {:source}
				AND instr([[dependencies_json]] || [[tasks_json]], {:id}) > 0)
			OR EXISTS (SELECT 1 FROM {{leafen_database_sprints}} WHERE [[workspace_id]] = {:workspace}
				AND {:id} IN ([[task_sprint_property_id]], [[sprint_tasks_property_id]], [[sprint_status_property_id]], [[sprint_dates_property_id]]))`,
		`SELECT EXISTS (SELECT 1 FROM {{leafen_comments}} WHERE [[workspace_id]] = {:workspace} AND [[page_id]] = {:page}
			AND [[target_kind]] = '` + commentTargetDatabaseRow + `' AND [[target_id]] NOT IN (SELECT [[value]] FROM json_each({:leaving}))
			AND json_extract([[body_json]], '$.propertyId') = {:id})`,
	} {
		if used, err := use.holds(query, dbx.Params{"id": propertyID, "leaving": string(leaving)}); err != nil || used {
			return used, err
		}
	}
	return use.named(propertyID, name)
}

// ofOption reports whether anything uses an option of the property.
func (use *databasePropertyUse) ofOption(propertyID, optionID string) (bool, error) {
	leaving, err := json.Marshal(use.leaving)
	if err != nil {
		return true, err
	}
	for _, query := range []string{
		`SELECT EXISTS (SELECT 1 FROM {{leafen_database_row_values}} WHERE [[owner]] = {:owner} AND [[page_id]] = {:page}
			AND [[property_id]] = {:property} AND instr([[value]], {:id}) > 0 AND [[row_id]] NOT IN (SELECT [[value]] FROM json_each({:leaving})))`,
		`SELECT EXISTS (SELECT 1 FROM {{leafen_database_row_kept_values}} WHERE [[property_id]] = {:property}
			AND instr([[value]], {:id}) > 0 AND [[page_id]] NOT IN (SELECT [[value]] FROM json_each({:leaving})))`,
	} {
		if used, err := use.holds(query, dbx.Params{"id": optionID, "property": propertyID, "leaving": string(leaving)}); err != nil || used {
			return used, err
		}
	}
	together := use.together
	use.together = append(slices.Clone(together), propertyID)
	defer func() { use.together = together }()
	return use.named(optionID, "")
}

func (use *databasePropertyUse) holds(query string, params dbx.Params) (bool, error) {
	params["owner"], params["workspace"] = use.ownerID, use.workspaceID
	params["page"], params["source"] = use.pageID, use.dataSourceID
	bound := dbx.Params{}
	for name, value := range params {
		if strings.Contains(query, "{:"+name+"}") {
			bound[name] = value
		}
	}
	var held int
	err := use.app.DB().NewQuery(query).Bind(bound).Row(&held)
	return held != 0, err
}

// readers are the data sources whose formulas may read a property of the
// database: its own, and those that relate to it, one through another.
func (use *databasePropertyUse) readers() (map[string]bool, error) {
	if use.reading != nil {
		return use.reading, nil
	}
	relations := []struct {
		From string `db:"from_id"`
		To   string `db:"to_id"`
	}{}
	if err := use.app.DB().NewQuery(`SELECT DISTINCT [[data_source_id]] AS [[from_id]], COALESCE(json_extract([[config]], '$.relationDatabaseId'), '') AS [[to_id]]
		FROM {{leafen_database_properties}} WHERE [[workspace_id]] = {:workspace} AND [[type]] = {:relation}`).
		Bind(dbx.Params{"workspace": use.workspaceID, "relation": graphValueTypeRelation}).All(&relations); err != nil {
		return nil, err
	}
	reading := map[string]bool{use.dataSourceID: true}
	for more := true; more; {
		more = false
		for _, relation := range relations {
			if reading[relation.To] && !reading[relation.From] {
				reading[relation.From], more = true, true
			}
		}
	}
	use.reading = reading
	return reading, nil
}

// buttonSteps are the steps of the buttons on the workspace's pages edited
// since, and in the templates of the database.
func (use *databasePropertyUse) buttonSteps() ([]string, error) {
	if use.buttons != nil {
		return use.buttons, nil
	}
	buttons := []string{}
	if err := use.app.DB().NewQuery(`SELECT [[block]].[[content]] FROM {{leafen_pages}} AS [[page]]
			JOIN {{leafen_blocks}} AS [[block]] ON [[block]].[[page_id]] = [[page]].[[id]] AND [[block]].[[type]] = {:button}
			WHERE [[page]].[[workspace]] = {:workspace} AND [[page]].[[updated]] >= {:since}
		UNION ALL SELECT [[block]].[[content]] FROM {{leafen_database_templates}} AS [[template]]
			JOIN {{leafen_blocks}} AS [[block]] ON [[block]].[[page_id]] = [[template]].[[id]] AND [[block]].[[type]] = {:button}
			WHERE [[template]].[[data_source_id]] = {:source}`).
		Bind(dbx.Params{
			"workspace": use.workspaceID, "source": use.dataSourceID, "button": graphBlockTypeButton,
			"since": time.UnixMilli(use.since).UTC().Format(types.DefaultDateLayout),
		}).Column(&buttons); err != nil {
		return nil, err
	}
	use.buttons = buttons
	return buttons, nil
}

// named reports whether a template, a view, another property's settings, an
// automation, a button or the page layout names an ID, or a formula written
// since names the property by its name, as a formula does.
func (use *databasePropertyUse) named(id, name string) (bool, error) {
	templates := []struct {
		Values string `db:"properties_json"`
		Blocks string `db:"blocks_json"`
	}{}
	if err := use.app.DB().NewQuery(`SELECT [[properties_json]], [[blocks_json]] FROM {{leafen_database_templates}}
		WHERE [[data_source_id]] = {:source} AND instr([[properties_json]] || [[blocks_json]], {:id}) > 0`).
		Bind(dbx.Params{"source": use.dataSourceID, "id": id}).All(&templates); err != nil {
		return true, err
	}
	for _, template := range templates {
		values := map[string]json.RawMessage{}
		if json.Unmarshal([]byte(template.Values), &values) != nil || strings.Contains(template.Blocks, id) {
			return true, nil
		}
		for propertyID, value := range values {
			held := struct {
				Value json.RawMessage `json:"value"`
			}{}
			if json.Unmarshal(value, &held) != nil || len(held.Value) == 0 {
				held.Value = value
			}
			if propertyID == id && !databaseRowPageMoveValueEmpty(held.Value) || propertyID != id && strings.Contains(string(value), id) {
				return true, nil
			}
		}
	}
	// Views anywhere in the workspace may show the database, a linked one's too.
	settings := []string{}
	if err := use.app.DB().NewQuery(`SELECT [[config]] FROM {{leafen_database_views}}
			WHERE [[workspace_id]] = {:workspace} AND [[updated]] >= {:since} AND instr([[config]], {:id}) > 0
		UNION ALL SELECT [[layout]] FROM {{leafen_database_page_layouts}} WHERE [[data_source_id]] = {:source} AND instr([[layout]], {:id}) > 0`).
		Bind(dbx.Params{"workspace": use.workspaceID, "source": use.dataSourceID, "since": use.since, "id": id}).Column(&settings); err != nil {
		return true, err
	}
	for _, setting := range settings {
		var value any
		if json.Unmarshal([]byte(setting), &value) != nil {
			return true, nil
		}
		used, _ := withoutDatabaseListings(value, []string{id})
		if encoded, err := json.Marshal(used); err != nil || strings.Contains(string(encoded), id) {
			return true, err
		}
	}
	together, err := json.Marshal(append(slices.Clone(use.together), id))
	if err != nil {
		return true, err
	}
	properties := []struct {
		Type         string `db:"type"`
		Config       string `db:"config"`
		DataSourceID string `db:"data_source_id"`
	}{}
	if err := use.app.DB().NewQuery(`SELECT [[type]], [[config]], [[data_source_id]] FROM {{leafen_database_properties}}
		WHERE [[workspace_id]] = {:workspace} AND [[updated]] >= {:since} AND [[id]] NOT IN (SELECT [[value]] FROM json_each({:together}))
			AND (instr([[config]], {:id}) > 0 OR {:name} != '' AND [[type]] IN ({:formula}, {:button}))`).
		Bind(dbx.Params{
			"workspace": use.workspaceID, "together": string(together), "id": id, "name": name, "since": use.since,
			"formula": graphValueTypeFormula, "button": graphValueTypeButton,
		}).All(&properties); err != nil {
		return true, err
	}
	reading := map[string]bool{}
	if name != "" {
		if reading, err = use.readers(); err != nil {
			return true, err
		}
	}
	for _, property := range properties {
		if strings.Contains(property.Config, id) ||
			reading[property.DataSourceID] && databaseFormulasName(property.Config, property.Type == graphValueTypeFormula, name) {
			return true, nil
		}
	}
	automations := []struct {
		Steps      string `db:"steps"`
		DatabaseID string `db:"database_id"`
	}{}
	if err := use.app.DB().NewQuery(`SELECT json_array(json([[trigger_json]]), json([[action_json]])) AS [[steps]], [[database_id]]
		FROM {{leafen_database_automation_definitions}} WHERE [[workspace_id]] = {:workspace} AND [[status]] != 'deleted'
			AND [[updated]] >= {:since} AND (instr([[trigger_json]] || [[action_json]], {:id}) > 0 OR {:name} != '')`).
		Bind(dbx.Params{"workspace": use.workspaceID, "id": id, "name": name, "since": use.since}).All(&automations); err != nil {
		return true, err
	}
	for _, automation := range automations {
		if strings.Contains(automation.Steps, id) || reading[automation.DatabaseID] && databaseFormulasName(automation.Steps, false, name) {
			return true, nil
		}
	}
	buttons, err := use.buttonSteps()
	if err != nil {
		return true, err
	}
	return slices.ContainsFunc(buttons, func(steps string) bool { return strings.Contains(steps, id) }), nil
}

// databaseFormulasName reports whether a formula in the settings, a formula
// property's own (own) or a step's, reads a property of that name.
func databaseFormulasName(settings string, own bool, name string) bool {
	if name == "" {
		return false
	}
	named := false
	// dropped read: settings that don't read hold no formula
	_, _ = databaseFormulaRewrittenJSON(settings, own, func(expression string) (string, bool) {
		named = named || slices.ContainsFunc(databaseFormulaPropCalls([]rune(expression)), func(call databaseFormulaPropCall) bool {
			return call.Name == name
		})
		return expression, false
	})
	return named
}

// databaseListings are the settings that say where a property, or an option's
// group, stands among the others.
var databaseListings = map[string]bool{
	"visibleProperties": true, "hiddenProperties": true, "propertyOrder": true, "rowPagePropertyOrder": true,
	"wrappedColumns": true, databaseViewTimelineColumns: true, "propertyGroup": true,
	"groupOrder": true, "hiddenGroups": true, "shownGroups": true,
	"chartGroupOrder": true, "chartHiddenGroups": true, "chartHiddenStackGroups": true,
}

// withoutDatabaseListings is a view's or a page layout's settings with the
// IDs taken out of its listings, in those a layout it left behind keeps too,
// and whether any listed one.
func withoutDatabaseListings(value any, ids []string) (any, bool) {
	listed := func(item any) bool {
		if named, ok := item.(map[string]any); ok {
			for _, key := range []string{"id", "propertyId"} {
				if id, _ := named[key].(string); slices.Contains(ids, id) {
					return true
				}
			}
			return false
		}
		id, _ := item.(string)
		return slices.Contains(ids, id)
	}
	changed := false
	switch typed := value.(type) {
	case []any:
		next := make([]any, len(typed))
		for index, item := range typed {
			left, inside := withoutDatabaseListings(item, ids)
			next[index], changed = left, changed || inside
		}
		return next, changed
	case map[string]any:
		next := make(map[string]any, len(typed))
		for key, item := range typed {
			if list, ok := item.([]any); ok && databaseListings[key] {
				if kept := slices.DeleteFunc(slices.Clone(list), listed); len(kept) != len(list) {
					item, changed = kept, true
				}
			}
			if widths, ok := item.(map[string]any); ok && key == "propertyWidths" {
				kept := map[string]any{}
				for id, width := range widths {
					if !slices.Contains(ids, id) {
						kept[id] = width
					}
				}
				if len(kept) != len(widths) {
					item, changed = kept, true
				}
			}
			left, inside := withoutDatabaseListings(item, ids)
			next[key], changed = left, changed || inside
		}
		return next, changed
	}
	return value, false
}
