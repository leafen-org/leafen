package app

import (
	"encoding/json"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A template presets cells for the rows made from it, and keeps them with itself
// rather than among the rows'. What is put away of one is as what is put away of
// a row's cell (held_things_fields.go), and goes back to where the template has it.

// heldCell is the value a cell of a row has, or a template presets; "" for none.
func heldCell(app core.App, rowID, propertyID string) (string, error) {
	cell := ""
	if found, err := queryRow(app.DB().NewQuery(`SELECT [[value]] FROM {{leafen_database_row_values}} WHERE [[row_id]] = {:row} AND [[property_id]] = {:property}`).
		Bind(dbx.Params{"row": rowID, "property": propertyID}), &cell); err != nil || found {
		return cell, err
	}
	presets, _, err := heldTemplateCells(app, rowID)
	return string(presets[propertyID]), err
}

// heldTemplateCells are the values a template presets, and whether it is there.
func heldTemplateCells(app core.App, templateID string) (map[string]json.RawMessage, bool, error) {
	kept, presets := "", map[string]json.RawMessage{}
	found, err := queryRow(app.DB().NewQuery(`SELECT [[properties_json]] FROM {{leafen_database_templates}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": templateID}), &kept)
	if err != nil || !found || kept == "" {
		return presets, found, err
	}
	if err := json.Unmarshal([]byte(kept), &presets); err != nil {
		return nil, true, err
	}
	if presets == nil {
		presets = map[string]json.RawMessage{}
	}
	return presets, true, nil
}

// turnHeldTemplateCell changes a cell a template presets. A template read before
// is an old one then, as after any other change of it.
func turnHeldTemplateCell(app core.App, templateID, propertyID string, turn func(at map[string]any) bool) error {
	return app.RunInTransaction(func(txApp core.App) error {
		presets, found, err := heldTemplateCells(txApp, templateID)
		if err != nil || !found {
			return cmpErr(err, errHeldFieldGone)
		}
		at := map[string]any{}
		if preset := presets[propertyID]; len(preset) > 0 {
			var value any
			if err := json.Unmarshal(preset, &value); err != nil {
				return err
			}
			at["value"] = value
		} else if known, err := databaseTemplateHasProperty(txApp, templateID, propertyID); err != nil || !known {
			return cmpErr(err, errHeldFieldGone)
		}
		if !turn(at) {
			return nil
		}
		if at["value"] == nil {
			delete(presets, propertyID)
		} else if presets[propertyID], err = json.Marshal(at["value"]); err != nil {
			return err
		}
		written, err := json.Marshal(presets)
		if err != nil {
			return err
		}
		if _, err := txApp.DB().NewQuery(`UPDATE {{leafen_database_templates}} SET [[properties_json]] = {:presets}, [[updated_at]] = {:now} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"presets": string(written), "now": time.Now().UTC().Format(time.RFC3339Nano), "id": templateID}).Execute(); err != nil {
			return err
		}
		_, err = txApp.DB().NewQuery(`UPDATE {{leafen_database_toolbar_template_state}} SET [[authority_revision]] = [[authority_revision]] + 1 WHERE [[template_id]] = {:id}`).
			Bind(dbx.Params{"id": templateID}).Execute()
		return err
	})
}

// databaseTemplateHasProperty is whether a template's database has a property.
func databaseTemplateHasProperty(app core.App, templateID, propertyID string) (bool, error) {
	there := 0
	_, err := queryRow(app.DB().NewQuery(`SELECT 1 FROM {{leafen_database_templates}} [[template]] JOIN {{leafen_database_properties}} [[property]]
		ON [[property]].[[data_source_id]] = [[template]].[[data_source_id]] WHERE [[template]].[[id]] = {:id} AND [[property]].[[id]] = {:property}`).
		Bind(dbx.Params{"id": templateID, "property": propertyID}), &there)
	return there == 1, err
}

// heldCellProperty is the property a thing of a cell is of.
func heldCellProperty(place heldFieldPlace) string { return strings.Join(place.Within, ".") }
