package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A template's values are the values of the rows made from it, so it takes
// what a row takes. One of another shape than its property's was saved, and
// every row made from the template was refused for it after, by whoever made
// one and without saying which value it was. A template change is held to
// the check a row's values are (normalizeGraphRowValue), and one made with a
// key to what a row's values name too: a property of the database, one that
// is set and not worked out, an option it has, a file and a page that are
// there. The screen's own change naming one of those taken away meanwhile is
// kept as before, as a row's is (database_option_values.go).
//
// A value changes type with its property
// (database_property_conversion_templates.go). What a template still holds
// that its property doesn't take — saved before this, or an option taken away
// since — stays in it as it is, and doesn't refuse a change of the rest. A row
// made from it is made without it, and the template says which it leaves out
// and why (leftOut).

// databaseTemplateValueGiver is who gives a template change its values.
type databaseTemplateValueGiver int

const (
	// A copy's, a migration's, a starter's: taken as they are.
	databaseTemplateValuesOfServer databaseTemplateValueGiver = iota
	databaseTemplateValuesOfScreen
	databaseTemplateValuesOfKey
)

// Why a value is left out of a template's rows.
const (
	databaseTemplateLeftOutType   = "type"
	databaseTemplateLeftOutOption = "option"
	databaseTemplateLeftOutFile   = "file"
	databaseTemplateLeftOutPage   = "page"
)

type databaseTemplateProperty struct {
	ID     string `db:"id"`
	Type   string `db:"type"`
	Name   string `db:"name"`
	Config string `db:"config"`
}

func databaseTemplatePropertiesOf(app core.App, authority databaseToolbarConfigAuthority) ([]databaseTemplateProperty, error) {
	properties := []databaseTemplateProperty{}
	err := app.DB().NewQuery(`SELECT [[id]], [[type]], [[name]], [[config]] FROM {{leafen_database_properties}}
		WHERE [[owner]]={:owner} AND [[page_id]]={:pageId} AND [[data_source_id]]={:dataSourceId}
		ORDER BY [[position]], [[id]]`).Bind(dbx.Params{
		"owner": authority.OwnerID, "pageId": authority.PageID, "dataSourceId": authority.DataSourceID,
	}).All(&properties)
	return properties, err
}

// databaseTemplateValueTargets are the files and pages templates' values
// name, as they are there: the whole files, and each page's database.
type databaseTemplateValueTargets struct {
	files map[string]graphFileBlockContent
	pages map[string]string
}

func loadDatabaseTemplateValueTargets(
	app core.App, workspaceID string, properties []databaseTemplateProperty, templates ...map[string]json.RawMessage,
) (databaseTemplateValueTargets, error) {
	targets := databaseTemplateValueTargets{pages: map[string]string{}}
	files, pages := map[string]struct{}{}, map[string]struct{}{}
	for _, property := range properties {
		for _, values := range templates {
			switch property.Type {
			case graphValueTypeFiles:
				for _, id := range databaseTemplateFileIDs(values[property.ID]) {
					files[id] = struct{}{}
				}
			case graphValueTypeRelation:
				for _, id := range graphRelationRowIDs(values[property.ID]) {
					pages[id] = struct{}{}
				}
			}
		}
	}
	if len(files) > 0 {
		whole, err := availableGraphFileRecords(app, workspaceID, slices.Sorted(maps.Keys(files)))
		if err != nil {
			return targets, err
		}
		targets.files = whole
	}
	if len(pages) > 0 {
		encoded, err := json.Marshal(slices.Sorted(maps.Keys(pages)))
		if err != nil {
			return targets, err
		}
		rows := []struct {
			ID           string `db:"id"`
			DataSourceID string `db:"data_source_id"`
		}{}
		if err := app.DB().NewQuery(`SELECT [[id]], [[data_source_id]] FROM {{leafen_database_rows}}
			WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))`).Bind(dbx.Params{"ids": string(encoded)}).All(&rows); err != nil {
			return targets, err
		}
		for _, row := range rows {
			targets.pages[row.ID] = row.DataSourceID
		}
	}
	return targets, nil
}

func databaseTemplateFileIDs(raw json.RawMessage) []string {
	items := []struct {
		FileID string `json:"fileId"`
	}{}
	if len(raw) == 0 || json.Unmarshal(raw, &items) != nil {
		return nil
	}
	ids := make([]string, 0, len(items))
	for _, item := range items {
		if id := strings.TrimSpace(item.FileID); id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

// databaseTemplateValueMisfit is what of a value its property doesn't take:
// why, in the request's words, and what of it the property does (nil, none).
type databaseTemplateValueMisfit struct {
	kind   string
	reason string
	rest   json.RawMessage
}

// misfit is what of a property's value a row of the template's database
// doesn't take, nil when it takes all of it.
func (targets databaseTemplateValueTargets) misfit(property databaseTemplateProperty, raw json.RawMessage) *databaseTemplateValueMisfit {
	value, err := normalizeGraphRowValue(property.ID, property.Type, raw, nil)
	if err != nil {
		return &databaseTemplateValueMisfit{kind: databaseTemplateLeftOutType, reason: databaseTemplateValueRefusal(err)}
	}
	if graphRowValueIsCleared(value) {
		return nil
	}
	switch property.Type {
	case graphValueTypeSelect, graphValueTypeStatus, graphValueTypeMultiSelect:
		unknown := databaseUnknownOptionIDs(databaseOptionIDs(property.Config), property.Type, value)
		if len(unknown) == 0 {
			return nil
		}
		found := &databaseTemplateValueMisfit{kind: databaseTemplateLeftOutOption,
			reason: "the property has no option with the id " + databaseTemplateQuotedIDs(unknown) + ": give one of its options' ids"}
		if property.Type == graphValueTypeMultiSelect {
			ids := []json.RawMessage{}
			_ = json.Unmarshal(value, &ids)
			found.rest = databaseTemplateValueWithout(ids, func(item json.RawMessage) bool {
				id := ""
				return json.Unmarshal(item, &id) == nil && slices.Contains(unknown, strings.TrimSpace(id))
			})
		}
		return found
	case graphValueTypeFiles:
		missing := []string{}
		for _, id := range databaseTemplateFileIDs(value) {
			if _, whole := targets.files[id]; !whole {
				missing = append(missing, id)
			}
		}
		if len(missing) == 0 {
			return nil
		}
		items := []json.RawMessage{}
		_ = json.Unmarshal(value, &items)
		return &databaseTemplateValueMisfit{kind: databaseTemplateLeftOutFile,
			reason: "file " + databaseTemplateQuotedIDs(missing) + " isn't one uploaded whole into this workspace",
			rest: databaseTemplateValueWithout(items, func(item json.RawMessage) bool {
				ids := databaseTemplateFileIDs(append(append(json.RawMessage("["), item...), ']'))
				return len(ids) > 0 && slices.Contains(missing, ids[0])
			})}
	case graphValueTypeRelation:
		target := graphRelationTarget(property.Type, json.RawMessage(property.Config))
		elsewhere := []string{}
		for _, id := range graphRelationRowIDs(value) {
			if targets.pages[id] != target {
				elsewhere = append(elsewhere, id)
			}
		}
		if len(elsewhere) == 0 {
			return nil
		}
		ids := []json.RawMessage{}
		_ = json.Unmarshal(value, &ids)
		return &databaseTemplateValueMisfit{kind: databaseTemplateLeftOutPage,
			reason: databaseTemplateQuotedIDs(elsewhere) + " isn't a page of the database the relation names",
			rest: databaseTemplateValueWithout(ids, func(item json.RawMessage) bool {
				id := ""
				return json.Unmarshal(item, &id) == nil && slices.Contains(elsewhere, id)
			})}
	}
	return nil
}

func databaseTemplateValueRefusal(err error) string {
	if reason := refusalReason(err); reason != "" {
		return reason
	}
	var refusal *graphRequestError
	if errors.As(err, &refusal) {
		return strings.TrimSuffix(refusal.message, ".")
	}
	return "the property doesn't take this value"
}

func databaseTemplateValueWithout(items []json.RawMessage, left func(json.RawMessage) bool) json.RawMessage {
	kept := slices.DeleteFunc(slices.Clone(items), left)
	if len(kept) == 0 {
		return nil
	}
	encoded, err := json.Marshal(kept)
	if err != nil {
		return nil
	}
	return encoded
}

func databaseTemplateQuotedIDs(ids []string) string {
	quoted := make([]string, 0, len(ids))
	for _, id := range ids {
		quoted = append(quoted, strconvQuoteJS(id))
	}
	return strings.Join(quoted, ", ")
}

// refuseTemplateValuesRowsRefuse refuses a template change for the values it
// gives that a row wouldn't take, all of them, each with its property. A
// value the template held as given is no part of the change: an editor sends
// them together.
func refuseTemplateValuesRowsRefuse(
	app core.App, authority databaseToolbarConfigAuthority, giver databaseTemplateValueGiver, actorID, held string, given json.RawMessage,
) error {
	if giver == databaseTemplateValuesOfServer || len(given) == 0 {
		return nil
	}
	changed, holding := templateValuesByProperty(given), templateValuesByProperty([]byte(held))
	maps.DeleteFunc(changed, func(propertyID string, value json.RawMessage) bool {
		kept, found := holding[propertyID]
		return bytes.Equal(bytes.TrimSpace(value), []byte("null")) || found && sameJSON(kept, value)
	})
	if len(changed) == 0 {
		return nil
	}
	properties, err := databaseTemplatePropertiesOf(app, authority)
	if err != nil {
		return err
	}
	use, err := newDatabaseTemplateUse(app, actorID, "")
	if err != nil {
		return err
	}
	byID := make(map[string]databaseTemplateProperty, len(properties))
	for _, property := range properties {
		byID[property.ID] = property
		if value, gives := changed[property.ID]; gives {
			changed[property.ID] = use.resolveValue(property.Type, value)
		}
	}
	targets, err := loadDatabaseTemplateValueTargets(app, authority.WorkspaceID, properties, changed)
	if err != nil {
		return err
	}
	refused := []apiErrorField{}
	for _, propertyID := range slices.Sorted(maps.Keys(changed)) {
		field := "properties." + propertyID
		property, found := byID[propertyID]
		reason, ofKey := "", false
		switch {
		case !found:
			reason, ofKey = "names no property of this database", true
		case property.Type == graphValueTypeTitle:
			reason, ofKey = fmt.Sprintf("is the title property %s: give a template's title as title", strconvQuoteJS(property.Name)), true
		case !databaseToolbarTemplateWritableProperty(property.Type):
			reason, ofKey = fmt.Sprintf("is of property %s, a %s property, whose value is worked out and never set", strconvQuoteJS(property.Name), property.Type), true
		default:
			if misfit := targets.misfit(property, changed[propertyID]); misfit != nil {
				reason = fmt.Sprintf("isn't a value property %s takes: %s", strconvQuoteJS(property.Name), misfit.reason)
				ofKey = misfit.kind != databaseTemplateLeftOutType
			}
		}
		if reason == "" || ofKey && giver != databaseTemplateValuesOfKey {
			continue
		}
		refused = append(refused, apiErrorField{Name: field, Problem: field + " " + reason})
	}
	if len(refused) == 0 {
		return nil
	}
	return refuseFields(errDatabaseToolbarConfigInvalid, refused...)
}

// leaveOutTemplateMisfits takes out of a row's values from a template those
// its properties don't take, whole or in part, and says which.
func leaveOutTemplateMisfits(
	app core.App, authority databaseToolbarConfigAuthority, properties []databaseTemplateProperty, values map[string]graphRowValue,
) ([]databaseToolbarTemplateLeftOutWire, error) {
	raw := make(map[string]json.RawMessage, len(values))
	for propertyID, value := range values {
		raw[propertyID] = value.Value
	}
	targets, err := loadDatabaseTemplateValueTargets(app, authority.WorkspaceID, properties, raw)
	if err != nil {
		return nil, err
	}
	leftOut := []databaseToolbarTemplateLeftOutWire{}
	for _, property := range properties {
		value, given := values[property.ID]
		if !given || property.Type == graphValueTypeTitle || len(value.Spans) > 0 {
			continue
		}
		misfit := targets.misfit(property, value.Value)
		if misfit == nil {
			continue
		}
		leftOut = append(leftOut, databaseToolbarTemplateLeftOutWire{
			PropertyID: property.ID, Name: property.Name, Kind: misfit.kind, Reason: misfit.reason,
		})
		if misfit.rest == nil {
			delete(values, property.ID)
			continue
		}
		value.Value = misfit.rest
		values[property.ID] = value
	}
	return leftOut, nil
}

// databaseTemplatesLeftOut are what rows made from each of a database's
// templates are made without, by template, of the values given — those the
// reader sees (showTemplatePresets).
func databaseTemplatesLeftOut(
	app core.App, authority databaseToolbarConfigAuthority, readerID string, templates []storedDatabaseToolbarTemplate,
) (map[string][]databaseToolbarTemplateLeftOutWire, error) {
	held := make([]map[string]json.RawMessage, len(templates))
	holds := false
	for index, template := range templates {
		held[index] = templateValuesByProperty([]byte(template.Properties))
		holds = holds || len(held[index]) > 0
	}
	if !holds {
		return nil, nil
	}
	properties, err := databaseTemplatePropertiesOf(app, authority)
	if err != nil {
		return nil, err
	}
	use, err := newDatabaseTemplateUse(app, readerID, "")
	if err != nil {
		return nil, err
	}
	for _, values := range held {
		for _, property := range properties {
			if value, found := values[property.ID]; found {
				values[property.ID] = use.resolveValue(property.Type, value)
			}
		}
	}
	targets, err := loadDatabaseTemplateValueTargets(app, authority.WorkspaceID, properties, held...)
	if err != nil {
		return nil, err
	}
	leftOut := map[string][]databaseToolbarTemplateLeftOutWire{}
	for index, template := range templates {
		spans := templateValuesByProperty([]byte(template.PropertySpans))
		for _, property := range properties {
			value, found := held[index][property.ID]
			if !found || property.Type == graphValueTypeTitle || !databaseToolbarTemplateWritableProperty(property.Type) {
				continue
			}
			if property.Type == graphValueTypeRichText && len(spans[property.ID]) > 0 {
				continue
			}
			if misfit := targets.misfit(property, value); misfit != nil {
				leftOut[template.ID] = append(leftOut[template.ID], databaseToolbarTemplateLeftOutWire{
					PropertyID: property.ID, Name: property.Name, Kind: misfit.kind, Reason: misfit.reason,
				})
			}
		}
	}
	return leftOut, nil
}

// databaseTemplateLeftOutFor is what a person's row made from one template
// is made without, for the ways of making one that answer with the page alone.
func databaseTemplateLeftOutFor(app core.App, readerID, templateID string) ([]databaseToolbarTemplateLeftOutWire, error) {
	var leftOut []databaseToolbarTemplateLeftOutWire
	err := runReadSnapshot(context.Background(), app, func(txApp core.App) error {
		authority := databaseToolbarConfigAuthority{}
		found, err := queryRow(txApp.DB().NewQuery(`SELECT [[owner]], [[workspace_id]], [[page_id]], [[data_source_id]]
			FROM {{leafen_database_templates}} WHERE [[id]]={:id}`).Bind(dbx.Params{"id": templateID}),
			&authority.OwnerID, &authority.WorkspaceID, &authority.PageID, &authority.DataSourceID)
		if err != nil || !found {
			return err
		}
		template, err := databaseToolbarTemplateForMutation(txApp, authority, templateID)
		if err != nil {
			return err
		}
		templates := []storedDatabaseToolbarTemplate{template}
		if err := showTemplatePresets(txApp, readerID, authority.DataSourceID, templates); err != nil {
			return err
		}
		all, err := databaseTemplatesLeftOut(txApp, authority, readerID, templates)
		leftOut = all[templateID]
		return err
	})
	return leftOut, err
}

// announceTemplateValuesTurned has the open screens read a database's
// settings again once a property its templates hold a value of is turned into
// another type: what they hold is turned with it, and a screen that read them
// before would make the next row with the value they had.
func announceTemplateValuesTurned(app core.App, pageID, dataSourceID, propertyID string) error {
	templates := []string{}
	if err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_database_templates}}
		WHERE [[data_source_id]]={:dataSourceId} AND instr([[properties_json]], {:propertyId}) > 0`).
		Bind(dbx.Params{"dataSourceId": dataSourceID, "propertyId": propertyID}).Column(&templates); err != nil || len(templates) == 0 {
		return err
	}
	announceDatabaseSettingsAfterCommit(app, pageID, dataSourceID, templates)
	return nil
}
