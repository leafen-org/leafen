package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
)

// A person property's value an action sets:
// people picked by name, and among them who runs it ("실행한 모든 사람", a
// button's "클릭한 모든 사람") or made the page ("페이지 작성자") as
// {"source": kind}; put in place of what the property holds ("다음으로
// 교체…"), or added to it ("추가…"), taken from it ("제거…") or toggled in it
// ("토글…") by the value's mode. A multi-select's options are put by the
// same modes ("태그 속성에서 빨강 및 파랑 토글"),
// and a relation's pages, among them the page the run starts from ("관계
// 속성을 가 및 페이지 실행 값으로 바꾸기").
// Nothing picked clears it whatever the mode, as its card says ("담당자
// 지우기").
const (
	// interactiveAutomationValueTriggerPage names, among a relation value's
	// pages, the page the run starts from.
	interactiveAutomationValueTriggerPage = "trigger_page"
	interactiveAutomationPeopleAdd        = "add"
	interactiveAutomationPeopleRemove     = "remove"
	interactiveAutomationPeopleToggle     = "toggle"
)

// normalizeInteractiveAutomationPeopleMode checks a value's mode: none, or
// one of the three on people or options written out.
func normalizeInteractiveAutomationPeopleMode(value *interactiveAutomationValueExpression) error {
	value.Mode = strings.TrimSpace(value.Mode)
	switch value.Mode {
	case "":
		return nil
	case interactiveAutomationPeopleAdd, interactiveAutomationPeopleRemove, interactiveAutomationPeopleToggle:
		if value.Kind == "literal" {
			return nil
		}
		return automationRefused("mode goes only with kind literal: people or options written out")
	}
	return automationRefused("mode is left out, or add, remove or toggle, not %q", value.Mode)
}

// cellFor is the cell an action's value sets on a row's property: the value
// as this run makes it, a person's people found and put by its mode, options
// found by what names them and a multi-select's put by its mode, kept as the
// property's type keeps it. sets is false where the value names no option of a
// property that holds options, or no person of one that holds people, which
// then stays as it is (interactive_automation_options.go).
func (plan *interactiveAutomationPlan) cellFor(
	property interactiveAutomationProperty,
	expression interactiveAutomationValueExpression,
	row *plannedInteractiveAutomationRow,
	variables map[string]json.RawMessage,
	triggerValues map[string]json.RawMessage,
	executionTime time.Time,
) (cell interactiveAutomationRowValue, sets bool, err error) {
	if err := plan.variablesAsOf(row, property.ID); err != nil { // interactive_automation_variables.go
		return cell, false, err
	}
	evaluated, err := evaluateInteractiveAutomationValue(expression, variables, triggerValues, executionTime, plan.formulas)
	if err != nil {
		return cell, false, automationValueRefused(err)
	}
	held, named := plan.options.optionsHeld(property, expression, evaluated)
	if named {
		held, named, err = plan.workedOutPeople(property, expression, row, triggerValues, held) // interactive_automation_people_here.go
	}
	if err != nil {
		return cell, false, err
	}
	if !named {
		return cell, false, plan.leaveValue(property, row, evaluated)
	}
	evaluated = held
	if property.Type == graphValueTypePerson && expression.Kind == "literal" {
		people, err := plan.people(evaluated)
		if err != nil {
			return cell, false, err
		}
		if people, err = plan.byMode(expression.Mode, row, property, people); err != nil {
			return cell, false, err
		}
		evaluated, _ = json.Marshal(people)
	} else if property.Type == graphValueTypeRelation && expression.Kind == "literal" {
		pages, err := plan.relationPages(evaluated)
		if err != nil {
			return cell, false, err
		}
		if pages, err = plan.byMode(expression.Mode, row, property, pages); err != nil {
			return cell, false, err
		}
		evaluated, _ = json.Marshal(pages)
	} else if property.Type == graphValueTypeMultiSelect && expression.Kind == "literal" && expression.Mode != "" {
		options, err := plan.byMode(expression.Mode, row, property, interactiveAutomationOptionIDs(evaluated))
		if err != nil {
			return cell, false, err
		}
		evaluated, _ = json.Marshal(options)
	} else if held, holds := interactiveAutomationReferencesHeld(property.Type, evaluated); !holds {
		return cell, false, automationValueFitRefused(expression, property.Type)
	} else if evaluated = held; property.Type == graphValueTypePerson {
		evaluated = peopleValueByLeafenID(evaluated)
	}
	cell, valid := interactiveAutomationCellForType(property, evaluated)
	if !valid {
		return cell, false, automationValueFitRefused(expression, property.Type)
	}
	if err := plan.writtenPeopleRefusal(property, expression, row, cell); err != nil { // interactive_automation_people_here.go
		return cell, false, err
	}
	if err := plan.noteRead(property, expression, row); err != nil { // interactive_automation_write_again.go
		return cell, false, err
	}
	return cell, true, plan.relationTargetsRefusal(property, expression, row, cell) // interactive_automation_relations.go
}

// people is a person value's people by ID, each once in the order written:
// who a source names on this run in its place — nobody where none is, as a
// schedule's runner.
func (plan *interactiveAutomationPlan) people(value json.RawMessage) ([]string, error) {
	picked, err := interactiveAutomationPicked(value, errAutomationPeople, func(given interactiveAutomationPickedSource) (string, error) {
		return plan.formulas.contextPerson(given.Source)
	})
	return peopleByLeafenID(picked), err
}

// relationPages is a relation value's pages by ID, each once in the order
// picked: the page the run starts from ({"source": "trigger_page"},
// "페이지 실행") in its place — none where the run has no page, as a
// schedule's or a page's button — and the page an earlier step adds
// ({"source": "added_page", "actionId"}, "❶ 페이지 추가됨") in its.
func (plan *interactiveAutomationPlan) relationPages(value json.RawMessage) ([]string, error) {
	return interactiveAutomationPicked(value, errAutomationPages, func(given interactiveAutomationPickedSource) (string, error) {
		switch given.Source {
		case interactiveAutomationValueTriggerPage:
			return plan.formulas.source.TriggerRowID, nil
		case interactiveAutomationTargetAddedPage:
			if page := plan.addedPages[given.ActionID]; page != "" {
				return page, nil
			}
			return "", errAutomationAddedPageMissing
		}
		return "", errAutomationPages
	})
}

// interactiveAutomationPickedSource is one of a value's people or pages named
// by what it is on each run, not by its ID: {"source", "actionId"}, the step
// that adds it for an added page.
type interactiveAutomationPickedSource struct{ Source, ActionID string }

// interactiveAutomationPicked is the IDs a value written out picks, each once
// in the order written, one it names by its source as named gives it; none
// for null or no words. Anything but a list of them is refused.
func interactiveAutomationPicked(value json.RawMessage, refusal error, named func(interactiveAutomationPickedSource) (string, error)) ([]string, error) {
	var items []any
	if json.Unmarshal(value, &items) != nil {
		var none any
		if json.Unmarshal(value, &none) == nil && (none == nil || none == "") {
			return []string{}, nil
		}
		return nil, refusal
	}
	picked, seen := make([]string, 0, len(items)), map[string]bool{}
	for _, item := range items {
		id := ""
		switch typed := item.(type) {
		case string:
			id = strings.TrimSpace(typed)
		case map[string]any:
			if source, given := typed["source"].(string); given {
				step, _ := typed["actionId"].(string)
				found, err := named(interactiveAutomationPickedSource{Source: source, ActionID: step})
				if err != nil {
					return nil, err
				}
				id = found
			} else {
				id, _ = typed["id"].(string)
			}
		default:
			return nil, refusal
		}
		if id == "" || seen[id] {
			continue
		}
		if !boundedAutomationString(id, interactiveAutomationMaxIdentifierRunes) {
			return nil, refusal
		}
		seen[id] = true
		picked = append(picked, id)
	}
	return picked, nil
}

// byMode is what a property holds once a value's items meet what it holds
// by the value's mode: the items alone with no mode or none picked.
func (plan *interactiveAutomationPlan) byMode(mode string, row *plannedInteractiveAutomationRow, property interactiveAutomationProperty, items []string) ([]string, error) {
	if mode == "" || len(items) == 0 {
		return items, nil
	}
	held, err := plan.heldItems(row, property.ID)
	if err != nil {
		return nil, err
	}
	if property.Type == graphValueTypePerson {
		held = peopleByLeafenID(held)
	}
	return interactiveAutomationItemsByMode(mode, held, items), nil
}

// interactiveAutomationOptionIDs is a multi-select value's options, each once
// in the order written; anything but a list of them is none.
func interactiveAutomationOptionIDs(value json.RawMessage) []string {
	var items []any
	_ = json.Unmarshal(value, &items)
	options, seen := make([]string, 0, len(items)), map[string]bool{}
	for _, item := range items {
		id, _ := item.(string)
		if id = strings.TrimSpace(id); id != "" && !seen[id] {
			seen[id] = true
			options = append(options, id)
		}
	}
	return options
}

// contextPerson is who a person source names on this run, as a formula's
// executionActor and pageCreator name them (contextScope).
func (formulas *interactiveAutomationFormulas) contextPerson(source string) (string, error) {
	name := ""
	switch source {
	case interactiveAutomationRecipientExecutionActor:
		name = interactiveAutomationFormulaExecutionActorName
	case interactiveAutomationRecipientPageCreator:
		name = interactiveAutomationFormulaPageCreatorName
	default:
		return "", errAutomationPeople
	}
	if err := formulas.load(); err != nil {
		return "", err
	}
	scope, err := formulas.contextScope()
	if err != nil {
		return "", err
	}
	if reference, ok := scope[name].(databaseFormulaReference); ok && reference.Kind == "person" {
		return reference.ID, nil
	}
	return "", nil
}

// heldItems is what a row's person, relation or multi-select property holds now: what
// this run set there already, else what is kept; a page this run adds holds
// nothing.
func (plan *interactiveAutomationPlan) heldItems(row *plannedInteractiveAutomationRow, propertyID string) ([]string, error) {
	raw := ""
	if cell, set := row.Values[propertyID]; set {
		raw = cell.Value
	} else if !row.Insert {
		err := plan.formulas.app.DB().NewQuery(`SELECT [[value]] FROM {{leafen_database_row_values}}
			WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId} AND [[row_id]] = {:rowId} AND [[property_id]] = {:propertyId}`).Bind(dbx.Params{
			"owner": plan.formulas.authorization.Workspace.OwnerID, "pageId": row.PageID, "rowId": row.ID, "propertyId": propertyID,
		}).Row(&raw)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
	}
	return storedItemIDs(raw), nil
}

// interactiveAutomationItemsByMode is what a person or multi-select property
// holds once a value's items are added to what it holds, taken from it, or
// toggled in it — each taken out where it is, put at the end where it is not.
func interactiveAutomationItemsByMode(mode string, held []string, people []string) []string {
	picked := map[string]bool{}
	for _, id := range people {
		picked[id] = true
	}
	result, kept := []string{}, map[string]bool{}
	for _, id := range held {
		if kept[id] || picked[id] && mode != interactiveAutomationPeopleAdd {
			continue
		}
		kept[id] = true
		result = append(result, id)
	}
	if mode == interactiveAutomationPeopleRemove {
		return result
	}
	wasHeld := map[string]bool{}
	for _, id := range held {
		wasHeld[id] = true
	}
	for _, id := range people {
		if kept[id] || mode == interactiveAutomationPeopleToggle && wasHeld[id] {
			continue
		}
		kept[id] = true
		result = append(result, id)
	}
	return result
}
