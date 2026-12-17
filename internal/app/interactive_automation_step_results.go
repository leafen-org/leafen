package app

import (
	"encoding/hex"
	"encoding/json"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
)

// A later step uses what an earlier step of the same run gave: its
// "페이지, 양식 또는 URL 열기" and
// "페이지 편집 위치" offer, under "이 자동화에서 검색", the page each earlier
// "페이지 추가 위치" step adds — "❶ 페이지 추가됨", its step's place — in a
// page's button, a database's button and a database's automation alike, and
// its formulas name that page ("페이지 추가 작업으로 생성된 페이지"), whose
// properties follow its ".". A step names it by the add step's ID, so a step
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
	plan.addedPages, plan.editedAdded = progress.AddedPages, map[string]bool{}
	if plan.formulas != nil {
		plan.formulas.addedPages, plan.formulas.rows = progress.AddedPages, plan.Rows
	}
	return progress.Variables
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
	if err := plan.setChanges(rowID, action.DatabaseID, action.Changes, properties, variables, triggerValues, executionTime); err != nil {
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
func (formulas *interactiveAutomationFormulas) bindAddedPages(scope databaseFormulaScope) {
	for step, rowID := range formulas.addedPages {
		reference := databaseFormulaReference{Kind: "page", ID: rowID}
		if row := formulas.rows[rowID]; row != nil {
			reference.DataSourceID = row.DatabaseID
			for _, cell := range row.Values {
				if cell.Type == graphValueTypeTitle {
					title, _ := databaseQueryRawValue(json.RawMessage(cell.Value)).(string)
					reference.Name = databaseFormulaTrim(title)
				}
			}
		}
		scope[automationAddedPageFormulaName(step)] = reference
	}
}

// addedPageField reads a property of a page the run adds, for .prop() on it:
// its values as the run sets them, made by whoever runs it, now; any other
// page as next reads it.
func (formulas *interactiveAutomationFormulas) addedPageField(
	next func(databaseFormulaReference, string) (any, error), actor any,
) func(databaseFormulaReference, string) (any, error) {
	return func(reference databaseFormulaReference, name string) (any, error) {
		row := formulas.rows[reference.ID]
		if row == nil || !row.Insert {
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
		for _, property := range names {
			if property.Name == name {
				if cell, set := row.Values[property.ID]; set {
					return databaseFormulaInput(databaseQueryRawValue(json.RawMessage(cell.Value))), nil
				}
			}
		}
		return "", nil
	}
}
