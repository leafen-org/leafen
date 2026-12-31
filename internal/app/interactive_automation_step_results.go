package app

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
)

// A later step uses what an earlier step of the same run gave: its
// "페이지, 양식 또는 URL 열기" and
// "페이지 편집 위치" offer, under "이 자동화에서 검색", the page each earlier
// "페이지 추가 위치" step adds — "❶ 페이지 추가됨", its step's place — in a
// page's button, a database's button and a database's automation alike, and
// its formulas name that page ("페이지 추가 작업으로 생성된 페이지"), whose
// properties follow its ".", and a relation's pages in a value offer it
// first among them. A step names it by the add step's ID, so a step
// moved keeps it while it stays after its add. The run keeps each add step's
// page (interactiveAutomationProgress.AddedPages), so a step after a
// confirmation or a filter's turns reads it too. A step naming one that is no
// earlier add of the same automation stops the run before it does anything,
// as a run that can't go on, not as steps to fix: a button whose open names
// an add step moved after it fails so ("버튼 실행에 실패했습니다.") with no way
// to its settings, and a database's automation naming one isn't saved.

const interactiveAutomationTargetAddedPage = "added_page"

// interactiveAutomationAddedPageTarget is a step's target naming the page an
// earlier add step makes: an open's, an edit's (with that page's database).
type interactiveAutomationAddedPageTarget struct {
	Type       string `json:"type"`
	ActionID   string `json:"actionId"`
	DatabaseID string `json:"databaseId,omitempty"`
}

// interactiveAutomationStepResults are what a run's steps gave for those after them.
type interactiveAutomationStepResults struct {
	// addedPages is the page each add step made, by its step's ID — the run's
	// progress's own map, so what one phase adds the next reads.
	addedPages map[string]string
	// editedAdded are the pages the run added that a later step of it edited,
	// which its notice counts as edited too ("1개의 페이지가 생성되었습니다. 및
	// 1개의 페이지가 편집되었습니다.").
	editedAdded map[string]bool
}

// addedPageStepOf is the add step a step's target names, if it names one.
func addedPageStepOf(raw json.RawMessage) (string, bool) {
	var target interactiveAutomationAddedPageTarget
	if len(raw) == 0 || raw[0] != '{' || json.Unmarshal(raw, &target) != nil || target.Type != interactiveAutomationTargetAddedPage {
		return "", false
	}
	return target.ActionID, true
}

// normalizeInteractiveAutomationAddedPageTarget checks a target naming an
// earlier add step's page and keeps it in one form, with that step's
// database for an edit, whose changes are that database's properties.
// added is each earlier add step's database, by its ID.
func normalizeInteractiveAutomationAddedPageTarget(action *interactiveAutomationAction, step string, added map[string]string) error {
	databaseID, found := added[step]
	if !found {
		return automationRunRefused("target.actionId %q is no add_page step before this one: a step opens or edits the page an earlier step adds", step)
	}
	target := interactiveAutomationAddedPageTarget{Type: interactiveAutomationTargetAddedPage, ActionID: step}
	switch action.Type {
	case interactiveAutomationActionOpenPage:
		if action.PageID != "" {
			return automationRefused("pageId and target aren't both named: target added_page opens the page its step adds")
		}
	case interactiveAutomationActionEditPages:
		if databaseID == "" {
			databaseID = action.DatabaseID // The step that adds it came in shut, and tells no database yet (held_things_write.go).
		}
		target.DatabaseID, action.DatabaseID = databaseID, databaseID
	default:
		return automationRefused("target added_page goes with open_page and edit_pages")
	}
	action.Target, _ = json.Marshal(target)
	return nil
}

// seed readies a phase's progress: its variables, and the pages the run's
// add steps made, which the plan and its formulas read and add to.
func (progress *interactiveAutomationProgress) seed(plan *interactiveAutomationPlan) map[string]json.RawMessage {
	if progress.Variables == nil {
		progress.Variables = map[string]json.RawMessage{}
	}
	if progress.AddedPages == nil {
		progress.AddedPages = map[string]string{}
	}
	if progress.VariableCells == nil {
		progress.VariableCells = map[string]interactiveAutomationVariableCells{}
	}
	if progress.UnreadVariables == nil {
		progress.UnreadVariables = map[string]bool{}
	}
	plan.variableCells = progress.VariableCells
	plan.addedPages, plan.editedAdded = progress.AddedPages, map[string]bool{}
	if plan.formulas != nil {
		plan.formulas.addedPages, plan.formulas.rows = progress.AddedPages, plan.Rows
		plan.formulas.sight.unreadVariables = progress.UnreadVariables
	}
	return progress.Variables
}

// kept is the progress with what the run keeps for its later steps apart, to
// plan its steps from again.
func (progress interactiveAutomationProgress) kept() interactiveAutomationProgress {
	progress.Variables, progress.AddedPages = maps.Clone(progress.Variables), maps.Clone(progress.AddedPages)
	progress.VariableCells, progress.UnreadVariables = maps.Clone(progress.VariableCells), maps.Clone(progress.UnreadVariables)
	return progress
}

// automationValueAddedPages are the add steps whose pages a value written out
// names among its own.
func automationValueAddedPages(value interactiveAutomationValueExpression) []string {
	steps := []string{}
	if value.Kind != "literal" || !strings.Contains(string(value.Value), interactiveAutomationTargetAddedPage) {
		return steps
	}
	// dropped read: a value that isn't a list of pages names none, and is refused as one where it is set
	_, _ = interactiveAutomationPicked(value.Value, errAutomationPages, func(given interactiveAutomationPickedSource) (string, error) {
		if given.Source == interactiveAutomationTargetAddedPage {
			steps = append(steps, given.ActionID)
		}
		return "", nil
	})
	return steps
}

// automationStepValues are the values a step sets properties to, each with
// the field it is in.
func automationStepValues(action interactiveAutomationAction) map[string]interactiveAutomationValueExpression {
	values := map[string]interactiveAutomationValueExpression{}
	switch action.Type {
	case interactiveAutomationActionEditProperty:
		values["value."] = action.Value
	case interactiveAutomationActionAddPage:
		for place, change := range action.Properties {
			values[fmt.Sprintf("properties[%d].value.", place)] = change.Value
		}
	case interactiveAutomationActionEditPages:
		for place, change := range action.Changes {
			values[fmt.Sprintf("changes[%d].value.", place)] = change.Value
		}
	}
	return values
}

// automationAddedPageValuesRefusal is why a step can't set a relation to the
// pages its values name by the steps that add them, or nil: each is an
// earlier one's.
func automationAddedPageValuesRefusal(action interactiveAutomationAction, added map[string]string) error {
	values := automationStepValues(action)
	for _, at := range slices.Sorted(maps.Keys(values)) {
		for _, step := range automationValueAddedPages(values[at]) {
			if _, found := added[step]; !found {
				return refusalAt(automationRunRefused("value names step %q, which is no add_page step before this one: a step relates to the page an earlier step adds", step), at)
			}
		}
	}
	return nil
}

// automationNamesAddedPage says whether a later step names the page an
// earlier one adds, in a formula or among a relation's pages, which the step
// may have to wait for.
func automationNamesAddedPage(document interactiveAutomationDocument) bool {
	names := []string{}
	for _, action := range document.Actions {
		for _, value := range automationStepValues(action) {
			if len(automationValueAddedPages(value)) > 0 {
				return true
			}
		}
		if len(names) > 0 {
			encoded, err := json.Marshal(action)
			if err != nil || slices.ContainsFunc(names, func(name string) bool { return strings.Contains(string(encoded), name) }) {
				return true
			}
		}
		if action.Type == interactiveAutomationActionAddPage {
			names = append(names, automationAddedPageFormulaName(action.ID))
		}
	}
	return false
}

// noteAddedPage keeps the page an add step made for the steps after it.
func (plan *interactiveAutomationPlan) noteAddedPage(step, rowID string) {
	if plan.addedPages == nil {
		plan.addedPages = map[string]string{}
	}
	plan.addedPages[step] = rowID
}

// editAddedPage sets an edit's changes on the page an earlier add step made.
func (plan *interactiveAutomationPlan) editAddedPage(
	step string, action interactiveAutomationAction, properties map[string]interactiveAutomationProperty,
	variables map[string]json.RawMessage, triggerValues map[string]json.RawMessage, executionTime time.Time,
) error {
	rowID := plan.addedPages[step]
	if rowID == "" {
		return automationNotFound("target names the page an earlier step adds, which this run didn't add")
	}
	if set, err := plan.setChanges(rowID, action.DatabaseID, action.Changes, properties, variables, triggerValues, executionTime); err != nil || !set {
		return err
	}
	if plan.editedAdded == nil {
		plan.editedAdded = map[string]bool{}
	}
	plan.editedAdded[rowID] = true
	return nil
}

// editedAddedRows are the pages the run added and a later step edited, for its notice.
func (plan *interactiveAutomationPlan) editedAddedRows() []interactiveAutomationEffectPage {
	pages := []interactiveAutomationEffectPage{}
	for rowID := range plan.editedAdded {
		if row := plan.Rows[rowID]; row != nil && row.Insert {
			pages = append(pages, interactiveAutomationEffectPage{ID: rowID})
		}
	}
	return pages
}

// automationAddedPageFormulaName is an add step's page's name in a formula,
// made from its step's ID as the editor writes it (automationFormulaNames.ts),
// its chip saying "❶ 페이지 추가됨" by the step's place.
func automationAddedPageFormulaName(step string) string {
	return "addedPage_" + hex.EncodeToString([]byte(step))
}

// bindAddedPages names each page the run's add steps made in a formula's
// scope, as a page, its title as the run sets it.
func (formulas *interactiveAutomationFormulas) bindAddedPages(scope databaseFormulaScope) error {
	for step, rowID := range formulas.addedPages {
		reference := databaseFormulaReference{Kind: "page", ID: rowID}
		row, err := formulas.addedPage(rowID)
		if err != nil {
			return err
		}
		if row != nil {
			reference.DataSourceID = row.DatabaseID
			for _, cell := range row.Values {
				if cell.Type == graphValueTypeTitle {
					title, _ := databaseQueryRawValue(json.RawMessage(cell.Value)).(string)
					if _, words, hid := formulas.spansAsRead(cell.Spans); hid {
						title = words
					}
					reference.Name = databaseFormulaTrim(title)
				}
			}
		}
		scope[automationAddedPageFormulaName(step)] = reference
	}
	return nil
}

// addedPage is a page the run's add steps made, as it is so far: as this turn
// adds it, or as an earlier one wrote it with what this one has set there
// since; nil for one gone since.
func (formulas *interactiveAutomationFormulas) addedPage(rowID string) (*plannedInteractiveAutomationRow, error) {
	planned := formulas.rows[rowID]
	if planned != nil && planned.Insert {
		return planned, nil
	}
	written, read := formulas.writtenPages[rowID]
	if !read {
		var err error
		if written, err = formulas.writtenPage(rowID); err != nil {
			return nil, err
		}
		if formulas.writtenPages == nil {
			formulas.writtenPages = map[string]*plannedInteractiveAutomationRow{}
		}
		formulas.writtenPages[rowID] = written
	}
	if written == nil || planned == nil {
		return written, nil
	}
	now := *written
	now.Values = maps.Clone(written.Values)
	maps.Copy(now.Values, planned.Values)
	return &now, nil
}

// writtenPage is a row as it is kept, or nil where it isn't there.
func (formulas *interactiveAutomationFormulas) writtenPage(rowID string) (*plannedInteractiveAutomationRow, error) {
	row := &plannedInteractiveAutomationRow{ID: rowID, Values: map[string]interactiveAutomationRowValue{}}
	owner := formulas.authorization.Workspace.OwnerID
	found, err := queryRow(formulas.app.DB().NewQuery(`SELECT [[data_source_id]], [[page_id]] FROM {{leafen_database_rows}}
		WHERE [[owner]] = {:owner} AND [[id]] = {:id} AND `+databaseRowNotTrashedSQL("[[id]]")).
		Bind(dbx.Params{"owner": owner, "id": rowID}), &row.DatabaseID, &row.PageID)
	if err != nil || !found {
		return nil, err
	}
	cells, err := loadInteractiveAutomationRowCells(formulas.app, owner, row.PageID, rowID)
	for propertyID, cell := range cells {
		row.Values[propertyID] = interactiveAutomationRowValue{PropertyID: propertyID, Type: cell.Type, Value: cell.Value, Spans: cell.Spans}
	}
	return row, err
}

// addedPageField reads a property of a page the run adds, for .prop() on it:
// its values as the run sets them, made by whoever runs it, now; any other
// page as next reads it.
func (formulas *interactiveAutomationFormulas) addedPageField(
	next func(databaseFormulaReference, string) (any, error), actor any,
) func(databaseFormulaReference, string) (any, error) {
	return func(reference databaseFormulaReference, name string) (any, error) {
		var row *plannedInteractiveAutomationRow
		rowID := reference.ID
		if slices.Contains(slices.Collect(maps.Values(formulas.addedPages)), reference.ID) {
			var err error
			if row, err = formulas.addedPage(reference.ID); err != nil {
				return nil, err
			}
		}
		if row == nil {
			if next == nil {
				return "", nil
			}
			return next(reference, name)
		}
		switch name {
		case "Created By", "Last Edited By":
			return actor, nil
		case "Created Time", "Last Edited Time":
			return databaseFormulaInstant(formulas.now.UnixMilli()), nil
		}
		names := []struct {
			ID   string `db:"id"`
			Name string `db:"name"`
		}{}
		// dropped read: unread, the property reads as empty this time; run again, it reads again
		_ = formulas.app.DB().NewQuery(`SELECT [[id]], [[name]] FROM {{leafen_database_properties}}
			WHERE [[owner]] = {:owner} AND [[data_source_id]] = {:databaseId}`).Bind(dbx.Params{
			"owner": formulas.authorization.Workspace.OwnerID, "databaseId": row.DatabaseID,
		}).All(&names)
		named := false
		for _, property := range names {
			if property.Name == name {
				named = true
				// A page an earlier turn wrote holds its template's values too.
				reads, err := formulas.sight.reads(row.DatabaseID, property.ID, func() (*databasePropertyAccessRow, error) {
					return storedPropertyAccessRow(formulas.app, rowID)
				})
				if err != nil {
					return nil, err
				}
				if _, set := row.Values[property.ID]; set && reads {
					values, err := formulas.addedPageAsRead(row)
					if value, held := values[property.ID]; err == nil && held {
						return databaseFormulaInput(databaseQueryRawValue(value.Value)), nil
					}
					return "", err
				}
			}
		}
		if named {
			return "", nil
		}
		return "", formulas.sight.names(row.DatabaseID)
	}
}
