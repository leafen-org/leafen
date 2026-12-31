package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An automation that is on sends on what its database is given: a page an
// agent adds there, or a value it changes, sets it off a moment later, and its
// webhook, its email or its app's action takes what the page holds outside, or
// a step writes it in another database that people elsewhere read.
// The agent sends nothing itself, so no place that sends asked about it. A
// change of rows an agent makes after it read what came from outside is
// therefore looked at as the automations will look at it, before it is kept:
// one question tells those it sets off, by their names, and every place each
// sends to, and nothing is written before the yes to it. What a job is to
// write is asked about as its call comes in (outside_imports.go).
//
// The run looks once more, for what wasn't known then or was written with
// nobody to ask (outside_automations_kept.go).

var outsideSaysSetsOff = mcpWords{"이대로 쓰면 켜 둔 자동화(%s)가 돕니다. %s", "Writing this sets off an automation that is on (%s). %s"}

// automationAhead is an automation that is on and sends outside, or may: a
// notification may go to a guest, and a database it writes in may be open.
type automationAhead struct {
	candidate databaseAutomationEvaluationCandidate
	document  interactiveAutomationDocument
	// told says its places are told, and are the same whatever sets it off.
	told bool
	// copies says a step of it names people by a formula where a rule opens the
	// row to them (outside_ruled_rows.go): the row says whom.
	copies bool
}

// automationStepByRow says whether where a step sends is the row's to say: a
// person named in it, or what an app's action is given.
func automationStepByRow(action interactiveAutomationAction) bool {
	return len(action.RecipientSources) > 0 || action.Type == interactiveAutomationActionRunAppAction
}

func automationStepSends(action interactiveAutomationAction) bool {
	_, delivery := databaseAutomationDeliveryChannel(action)
	return delivery || action.Type == interactiveAutomationActionRunAppAction
}

// automationStepWrites says whether a step writes where people elsewhere may
// read: in a database, or a name in a row, which a rule may open to whom it names.
func automationStepWrites(action interactiveAutomationAction) bool {
	return automationStepWritesIn(action) != "" || len(peopleStepNames(action)) > 0
}

// automationsAhead are the automations on some databases that send, and the
// places those a change sets off send to, each with the automations that do.
type automationsAhead struct {
	app     core.App
	state   *databaseAutomationEvaluationState
	sending []*automationAhead
	goings  []outsideGoing
	by      map[string][]string
}

// automationsSending reads the automations on these databases that are on,
// wait for a change of a row, and have a step that sends or writes in a database.
func automationsSending(app core.App, databaseIDs ...string) (*automationsAhead, error) {
	ahead := &automationsAhead{app: app, state: newDatabaseAutomationEvaluationState(&databaseAutomationGraphChange{}), by: map[string][]string{}}
	encoded, err := json.Marshal(databaseIDs)
	if err != nil || len(databaseIDs) == 0 {
		return ahead, err
	}
	rows := []databaseAutomationEvaluationCandidate{}
	if err := queryAll(app.DB().NewQuery(`
		SELECT [[definition]].[[owner]], [[definition]].[[workspace_id]], [[definition]].[[page_id]], [[definition]].[[database_id]],
			[[definition]].[[updated_by]] AS [[runner_id]], [[definition]].[[id]] AS [[definition_id]], [[definition]].[[name]] AS [[definition_name]],
			[[definition]].[[revision]] AS [[definition_revision]], [[definition]].[[updated_frontier]],
			[[definition]].[[status]] AS [[definition_status]], [[definition]].[[trigger_type]], [[definition]].[[scope_type]],
			[[definition]].[[view_id]], [[definition]].[[trigger_json]], [[definition]].[[action_json]]
		FROM {{leafen_data_sources}} [[source]]
		JOIN {{leafen_database_automation_definitions}} [[definition]] ON [[definition]].[[owner]] = [[source]].[[owner]]
			AND [[definition]].[[page_id]] = [[source]].[[page_id]] AND [[definition]].[[database_id]] = [[source]].[[id]]
		WHERE [[source]].[[id]] IN (SELECT [[value]] FROM json_each({:databases})) AND [[definition]].[[status]] <> 'deleted'
			AND [[definition]].[[status]] = 'active' AND [[definition]].[[trigger_type]] = 'events'
		ORDER BY [[definition]].[[id]]
	`).Bind(dbx.Params{"databases": string(encoded)}), &rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		// One with a step that came in shut runs none of them (held_things_read.go), nor does one whose steps don't read.
		steps, waiting, err := stepsToRun(app, row.WorkspaceID, json.RawMessage(row.ActionJSON))
		if err != nil {
			return nil, err
		}
		normalized, refused := normalizeDatabaseAutomationDocument(steps)
		if len(waiting) > 0 || refused != nil {
			continue
		}
		copies, err := stepsNameByFormula(app, row.WorkspaceID, normalized.Document.Actions)
		if err != nil {
			return nil, err
		}
		if !copies && !slices.ContainsFunc(normalized.Document.Actions, func(action interactiveAutomationAction) bool {
			return automationStepSends(action) || automationStepWrites(action)
		}) {
			continue
		}
		row.ActionJSON = string(steps)
		ahead.sending = append(ahead.sending, &automationAhead{candidate: row, document: normalized.Document, copies: copies})
	}
	return ahead, nil
}

// tell adds the places an automation sends to with these steps.
func (ahead *automationsAhead) tell(automation *automationAhead, actions []interactiveAutomationAction) error {
	goings, err := automationGoesTo(ahead.app, automation.candidate.WorkspaceID, actions)
	if err != nil {
		return err
	}
	ahead.add(automation, goings)
	return nil
}

func (ahead *automationsAhead) add(automation *automationAhead, goings []outsideGoing) {
	for _, going := range goings {
		name := going.name("")
		if len(ahead.by[name]) == 0 {
			ahead.goings = append(ahead.goings, going)
		}
		if !slices.Contains(ahead.by[name], automation.candidate.DefinitionID) {
			ahead.by[name] = append(ahead.by[name], automation.candidate.DefinitionID)
		}
	}
}

// said are the places told, each in words with the names of the automations
// that send there.
func (ahead *automationsAhead) said() []outsideGoing {
	names := map[string]mcpWords{}
	for _, automation := range ahead.sending {
		names[automation.candidate.DefinitionID] = automationCalled(ahead.app, automation.candidate)
	}
	goings := slices.Clone(ahead.goings)
	for index := range goings {
		for language := range goings[index].Says {
			called := []string{}
			for _, id := range ahead.by[goings[index].name("")] {
				called = append(called, names[id][language])
			}
			goings[index].Says[language] = fmt.Sprintf(outsideSaysSetsOff[language], strings.Join(called, ", "), goings[index].Says[language])
		}
	}
	return goings
}

// automationCalled is what an automation reads as where its notices name it,
// in Korean and English.
func automationCalled(app core.App, candidate databaseAutomationEvaluationCandidate) mcpWords {
	name, maker := appOneLine(candidate.DefinitionName, mcpHeldNameMost), ""
	if name == "" {
		// dropped read: whose it is in the words only; unread, it is someone's
		_, _ = queryRow(app.DB().NewQuery(`SELECT [[person]].[[name]] FROM {{leafen_database_automation_definitions}} [[definition]]
			JOIN {{users}} [[person]] ON [[person]].[[id]] = [[definition]].[[created_by]] WHERE [[definition]].[[id]] = {:id}`).
			Bind(dbx.Params{"id": candidate.DefinitionID}), &maker)
		maker = appOneLine(maker, mcpHeldNameMost)
	}
	return mcpWords{"“" + automationSenderName(accountLanguageKo, name, firstNonempty(maker, koreanUnnamedActor)) + "”",
		"“" + automationSenderName(accountLanguageEn, name, firstNonempty(maker, "Someone")) + "”"}
}

// see has a page's change set off an automation, or not: judged as its run
// judges it (evaluateDatabaseAutomationCandidate), one that would stop there
// sending nothing. written says the page is there as the change left it.
func (ahead *automationsAhead) see(automation *automationAhead, candidate databaseAutomationEvaluationCandidate, written bool) error {
	if automation.told {
		return nil
	}
	trigger := databaseAutomationTrigger{}
	if json.Unmarshal([]byte(candidate.TriggerJSON), &trigger) != nil {
		return nil
	}
	databaseAutomationStatusGroupsAsOptions(ahead.app, ahead.state, candidate, &trigger)
	if !databaseAutomationTriggerMatches(trigger, candidate.EventType, candidate.ChangedPropertyIDs, candidate.Values) {
		return nil
	}
	authorization, err := ahead.state.authorize(ahead.app, candidate)
	if err != nil {
		return nil //nolint:nilerr // It stops there, for whoever it runs as.
	}
	if written || candidate.EventType != databaseAutomationTriggerRowAdded {
		if closed, err := ahead.state.triggerClosed(ahead.app, candidate, trigger); err != nil || closed {
			return err
		}
		if closed, err := interactiveAutomationRowClosed(ahead.app, candidate.RunnerID, candidate.RowID); err != nil || closed {
			return err
		}
		if matches, err := databaseAutomationViewMatches(ahead.app, ahead.state, authorization, candidate); err != nil || !matches {
			return nil //nolint:nilerr // A view it can't read by stops it too.
		}
	}
	actions := automation.document.Actions
	automation.told = !written || !automation.copies && !slices.ContainsFunc(actions, automationStepByRow)
	if !automation.told {
		if plan, ok := automationStepsPlanned(ahead.app, authorization, automation, candidate); ok {
			opened, err := planOpensTo(ahead.app, candidate.WorkspaceID, plan)
			if err != nil {
				return err
			}
			ahead.add(automation, opened)
			planned := plan.Deliveries
			for _, action := range actions {
				if automationStepWrites(action) {
					planned = append(planned, action)
				}
			}
			actions = planned
		}
	}
	return ahead.tell(automation, actions)
}

// automationStepsPlanned is a run's plan of the steps that send, with whom and
// what the row gives them, and of the others where one copies names; false
// where that can't be told before the run.
func automationStepsPlanned(
	app core.App, authorization pageAuthorization, automation *automationAhead, candidate databaseAutomationEvaluationCandidate,
) (interactiveAutomationPlan, bool) {
	document := automation.document
	if !automation.copies {
		document.Actions = slices.DeleteFunc(slices.Clone(document.Actions), func(action interactiveAutomationAction) bool {
			return !automationStepSends(action) && action.Type != interactiveAutomationActionDefineVariables
		})
	}
	plan, err := planInteractiveAutomationActions(app, authorization, interactiveAutomationSource{
		Kind: interactiveAutomationSourceEvent, ID: candidate.DefinitionID, Document: json.RawMessage(candidate.ActionJSON),
		TriggerDatabaseID: candidate.DatabaseID, TriggerRowID: candidate.RowID, ActorID: candidate.ActorID,
	}, document, automationStableID("hao", candidate.EventID, candidate.DefinitionID), time.UnixMilli(candidate.EventCreated).UTC())
	return plan, err == nil
}

// eventsSetOffOutside are the places outside the automations send to that a
// change's events set off, with what waits already for the same pages.
func eventsSetOffOutside(app core.App, actorID string, facts databaseAutomationMutationFacts) ([]outsideGoing, error) {
	databases := []string{}
	for _, event := range facts.Events {
		databases = append(databases, event.DatabaseID)
	}
	ahead, err := automationsSending(app, slices.Compact(slices.Sorted(slices.Values(databases)))...)
	if err != nil || len(ahead.sending) == 0 {
		return nil, err
	}
	for _, jobID := range []string{facts.JobID, facts.AddedJobID} {
		candidates, automations := []databaseAutomationEvaluationCandidate{}, []*automationAhead{}
		for _, event := range facts.Events {
			for _, automation := range ahead.sending {
				if event.JobID != jobID || event.DatabaseID != automation.candidate.DatabaseID || automation.candidate.UpdatedFrontier > event.CapturedFrontier {
					continue
				}
				candidate := automation.candidate
				candidate.EventID, candidate.ActorID, candidate.RowID = event.ID, actorID, event.RowID
				candidate.EventType, candidate.ChangedPropertyIDs, candidate.CapturedFrontier = event.EventType, event.ChangedPropertyIDs, event.CapturedFrontier
				candidates, automations = append(candidates, candidate), append(automations, automation)
			}
		}
		if len(candidates) == 0 {
			continue
		}
		gone, err := ahead.state.gather(app, jobID, candidates)
		if err != nil {
			return nil, err
		}
		for index, candidate := range candidates {
			if gone[index] {
				continue
			}
			if err := ahead.see(automations[index], candidate, true); err != nil {
				return nil, err
			}
		}
	}
	return ahead.said(), nil
}

// rowsSetOffOutside are those places for changes yet to be made: each row
// as they will leave it.
func rowsSetOffOutside(app core.App, operations []graphOperation) ([]outsideGoing, error) {
	rows, databases, events := map[string]*graphDatabaseRow{}, []string{}, []plannedDatabaseAutomationEvent{}
	for _, operation := range operations {
		if operation.Kind == graphOperationKindUpsertRow && operation.Row != nil {
			rows[operation.Row.ID] = operation.Row
			databases = append(databases, operation.Row.DataSourceID)
			events = append(events, plannedDatabaseAutomationEvent{RowID: operation.Row.ID})
		}
	}
	ahead, err := automationsSending(app, slices.Compact(slices.Sorted(slices.Values(databases)))...)
	if err != nil || len(ahead.sending) == 0 {
		return nil, err
	}
	stored, err := loadDatabaseAutomationEventSnapshots(app, events)
	if err != nil {
		return nil, err
	}
	present, err := loadDatabaseAutomationLiveRows(app, events)
	if err != nil {
		return nil, err
	}
	for rowID, row := range rows {
		values, changed, eventType := stored[rowID], []string{}, databaseAutomationTriggerRowAdded
		if values == nil {
			values = map[string]graphRowValue{}
		}
		if _, found := present[rowID]; found {
			eventType = databaseAutomationTriggerPropertyEdited
		}
		for propertyID, value := range row.Values {
			if eventType == databaseAutomationTriggerRowAdded || !databaseRowNotificationSameValue(string(values[propertyID].Value), string(value.Value)) {
				changed = append(changed, propertyID)
			}
			values[propertyID] = value
		}
		if eventType == databaseAutomationTriggerPropertyEdited && len(changed) == 0 {
			continue
		}
		for _, automation := range ahead.sending {
			if automation.candidate.DatabaseID != row.DataSourceID {
				continue
			}
			candidate := automation.candidate
			candidate.RowID, candidate.EventType, candidate.ChangedPropertyIDs, candidate.Values = rowID, eventType, strings.Join(changed, "\x00"), values
			candidate.EventCreated = time.Now().UnixMilli()
			if err := ahead.see(automation, candidate, false); err != nil {
				return nil, err
			}
		}
	}
	return ahead.said(), nil
}

// databaseSetsOffOutside are the places the automations of a database send to
// whatever a row in it is given, for a job whose rows aren't known yet.
func databaseSetsOffOutside(app core.App, databaseID string) ([]outsideGoing, error) {
	if databaseID == "" {
		return nil, nil
	}
	ahead, err := automationsSending(app, databaseID)
	if err != nil {
		return nil, err
	}
	for _, automation := range ahead.sending {
		if err := ahead.tell(automation, automation.document.Actions); err != nil {
			return nil, err
		}
	}
	return ahead.said(), nil
}

// valueSetsOffOutside are the places the automations of a database send to
// that a change of one property's value sets off, on a row not known yet.
func valueSetsOffOutside(app core.App, databaseID, propertyID string) ([]outsideGoing, error) {
	ahead, err := automationsSending(app, databaseID)
	if err != nil {
		return nil, err
	}
	for _, automation := range ahead.sending {
		trigger := databaseAutomationTrigger{}
		if json.Unmarshal([]byte(automation.candidate.TriggerJSON), &trigger) != nil || !slices.ContainsFunc(trigger.Conditions, func(condition databaseAutomationTriggerCondition) bool {
			return condition.Type == databaseAutomationTriggerPropertyEdited && (condition.PropertyID == "" || condition.PropertyID == propertyID)
		}) {
			continue
		}
		if err := ahead.tell(automation, automation.document.Actions); err != nil {
			return nil, err
		}
	}
	return ahead.said(), nil
}
