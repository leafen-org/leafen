package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Static IDs remain the version-one representation. Sources are resolved in
// action order in the mutation transaction, then only fixed IDs enter the outbox.
func normalizeInteractiveAutomationRecipientSources(sources []interactiveAutomationRecipientSource) error {
	seen := map[string]bool{}
	for index := range sources {
		source := &sources[index]
		source.Kind = strings.TrimSpace(source.Kind)
		source.PropertyID = strings.TrimSpace(source.PropertyID)
		source.Expression = strings.TrimSpace(source.Expression)
		switch source.Kind {
		case interactiveAutomationRecipientExecutionActor, interactiveAutomationRecipientPageCreator:
			if source.PropertyID != "" || source.Expression != "" {
				return automationRefused("[%d]: propertyId and expression don't go with kind %s", index, source.Kind)
			}
		case interactiveAutomationRecipientPersonProperty:
			if !boundedAutomationString(source.PropertyID, interactiveAutomationMaxIdentifierRunes) || source.Expression != "" {
				return automationRefused("[%d].propertyId names the person property, 1–%d characters, with no expression", index, interactiveAutomationMaxIdentifierRunes)
			}
		case interactiveAutomationRecipientFormula:
			value := interactiveAutomationValueExpression{Kind: "formula", Expression: source.Expression}
			if source.PropertyID != "" {
				return automationRefused("[%d].propertyId doesn't go with kind formula", index)
			}
			if err := normalizeInteractiveAutomationFormula(&value); err != nil {
				return refusalAt(err, fmt.Sprintf("[%d].", index))
			}
		default:
			return automationRefused("[%d].kind is %s, %s, %s or %s, not %q", index, interactiveAutomationRecipientExecutionActor,
				interactiveAutomationRecipientPageCreator, interactiveAutomationRecipientPersonProperty, interactiveAutomationRecipientFormula, source.Kind)
		}
		key := source.Kind + "\x00" + source.PropertyID + "\x00" + source.Expression
		if seen[key] {
			return automationRefused("[%d] names the same recipients as one before it", index)
		}
		seen[key] = true
	}
	return nil
}

// A schedule has no clicking person or triggering row. Its execution principal
// authorizes it; that principal is not impersonated as a notification recipient.
func (formulas *interactiveAutomationFormulas) contextScope() (databaseFormulaScope, error) {
	people, language := newDatabaseFormulaPeople(formulas.app, nil), ""
	if formulas.resolver != nil {
		people, language = formulas.resolver.context.People, formulas.resolver.context.FormulaTime.Language
	}
	person := func(id string) any {
		if id == "" {
			return nil
		}
		return people.personReference(id, "", language)
	}
	actor := formulas.authorization.Workspace.PrincipalID
	creator := ""
	if formulas.source.Kind == interactiveAutomationSourceEvent {
		actor = formulas.source.ActorID
	}
	if formulas.source.Kind == interactiveAutomationSourceSchedule {
		actor = ""
	} else if formulas.source.TriggerRowID != "" {
		creator = formulas.row.CreatedBy
	} else if formulas.authorization.Page != nil {
		creator = formulas.authorization.Page.GetString("created_by")
	}
	scope := databaseFormulaScope{
		interactiveAutomationFormulaExecutionActorName: person(actor), interactiveAutomationFormulaPageCreatorName: person(creator),
		interactiveAutomationFormulaExecutionTimeName: databaseFormulaInstant(formulas.now.UnixMilli()),
		interactiveAutomationFormulaExecutionDateName: formulas.executionDate(),
		interactiveAutomationFormulaTriggerPageName:   "",
	}
	if formulas.resolver != nil {
		scope[interactiveAutomationFormulaTriggerPageName] = formulas.triggerPage()
	} else if page, ok := formulas.buttonPage(); ok {
		scope[interactiveAutomationFormulaTriggerPageName] = page
	}
	return scope, nil
}

// executionDate is the day the run began, as the person whose authority it
// runs on keeps their days (their time zone, else the server's): "자동
// 실행된 날짜", a date without a time.
func (formulas *interactiveAutomationFormulas) executionDate() any {
	return databaseFormulaDate{Text: formulas.executionDay()}
}

// executionDay is that day as a date property keeps one: "2006-01-02", on
// the run's clock.
func (formulas *interactiveAutomationFormulas) executionDay() string {
	return formulas.now.In(formulas.clock()).Format("2006-01-02")
}

// triggerPage is the row that triggered the run, as a page: "페이지
// 실행", whose properties follow it — triggerPage.prop("Name") — as they
// were when it was triggered.
func (formulas *interactiveAutomationFormulas) triggerPage() any {
	title := ""
	for _, value := range formulas.row.Values {
		if value.Type == graphValueTypeTitle {
			title, _ = databaseQueryRawValue(value.Value).(string)
			break
		}
	}
	return databaseFormulaReference{Kind: "page", ID: formulas.row.ID, Name: databaseFormulaTrim(title), DataSourceID: formulas.source.TriggerDatabaseID}
}

func (formulas *interactiveAutomationFormulas) resolveNotificationRecipients(
	action interactiveAutomationAction, variables map[string]json.RawMessage,
) (interactiveAutomationAction, error) {
	named := action.RecipientIDs
	here, err := automationRecipientsHere(formulas.app, formulas.authorization.Workspace.WorkspaceID, named)
	if err != nil {
		return action, err
	}
	action.RecipientIDs = here
	if len(action.RecipientSources) == 0 {
		return formulas.recipientsReached(action, named)
	}
	if err := formulas.load(); err != nil {
		return action, err
	}
	context, err := formulas.contextScope()
	if err != nil {
		return action, err
	}
	ids := append([]string(nil), action.RecipientIDs...)
	seen := map[string]bool{}
	for _, id := range ids {
		seen[id] = true
	}
	for place, source := range action.RecipientSources {
		at := fmt.Sprintf("recipientSources[%d].", place)
		var value any
		switch source.Kind {
		case interactiveAutomationRecipientExecutionActor:
			value = context[interactiveAutomationFormulaExecutionActorName]
		case interactiveAutomationRecipientPageCreator:
			value = context[interactiveAutomationFormulaPageCreatorName]
		case interactiveAutomationRecipientPersonProperty:
			if formulas.resolver == nil {
				return action, errAutomationNoTriggerRow
			}
			property, found := formulas.resolver.context.PropertiesByID[source.PropertyID]
			if !found || property.Type != graphValueTypePerson || property.DataSourceID != formulas.source.TriggerDatabaseID {
				return action, automationRefused("%spropertyId names no people property of the page that set off the run", at)
			}
			value, err = formulas.resolver.formulaProperty(formulas.row, property)
		case interactiveAutomationRecipientFormula:
			unread := formulas.sight.unread
			if value, err = formulas.evaluateValue(source.Expression, variables); formulas.sight.unread != unread {
				value = nil // Reading a value closed to whoever runs it, it names no one.
			}
		default:
			return action, automationRefused("%skind %q isn't one that names people", at, source.Kind)
		}
		if err != nil {
			return action, automationFieldAt(err, at)
		}
		people, err := interactiveAutomationRecipientPeople(value)
		if err != nil {
			return action, automationFieldAt(err, at)
		}
		if people, err = automationRecipientsHere(formulas.app, formulas.authorization.Workspace.WorkspaceID, people); err != nil {
			return action, err
		}
		for _, id := range people {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	action.RecipientIDs, action.RecipientSources = ids, nil
	return formulas.recipientsReached(action, named)
}

// recipientsReached leaves out of a step's recipients those its notice
// reaches no more (automationNoticeRecipients). One the step names who is no
// one on this server is refused, as a step that writes such a person is
// (automationPeopleRefusal): it was never anyone.
func (formulas *interactiveAutomationFormulas) recipientsReached(action interactiveAutomationAction, named []string) (interactiveAutomationAction, error) {
	if len(action.RecipientIDs) == 0 {
		return action, nil
	}
	workspaceID := formulas.authorization.Workspace.WorkspaceID
	unknown, err := peopleNotHere(formulas.app, workspaceID, action.RecipientIDs)
	if err != nil {
		return action, err
	}
	for _, id := range unknown {
		if place := slices.Index(named, id); place >= 0 {
			return action, automationRefused("recipientIds[%d] names %q, who is no one on this server: name a person by the id the workspace's members or notion-get-users list", place, id)
		}
	}
	action.RecipientIDs, err = automationNoticeRecipients(formulas.app, workspaceID, "", action.RecipientIDs)
	return action, err
}

// A recipient value is one user, a flat person list, or an undefined value. Text,
// page references and mixed or nested lists are not notification addresses.
func interactiveAutomationRecipientPeople(value any) ([]string, error) {
	if value == nil {
		return nil, nil
	}
	items, list := value.([]any)
	if !list {
		items = []any{value}
	}
	ids := make([]string, 0, len(items))
	for _, item := range items {
		if item == nil {
			continue
		}
		reference, person := item.(databaseFormulaReference)
		if !person || reference.Kind != "person" || !boundedAutomationString(reference.ID, interactiveAutomationMaxIdentifierRunes) {
			return nil, errAutomationRecipientPeople
		}
		ids = append(ids, reference.ID)
	}
	return ids, nil
}
