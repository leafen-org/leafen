package app

import (
	"encoding/json"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// interactiveAutomationStepsRun is what a run's steps are planned with: what
// set it off and its database's properties and values, the variables its
// steps set for those after them, and how many blocks and pages it has made.
type interactiveAutomationStepsRun struct {
	app                   core.App
	authorization         pageAuthorization
	source                interactiveAutomationSource
	properties            map[string]interactiveAutomationProperty
	variables             map[string]json.RawMessage
	triggerValues         map[string]json.RawMessage
	executionID           string
	executionTime         time.Time
	blockIndex, pageIndex int
	// begin is the step of the run the turn begins at.
	begin int
}

// planStep plans one step of a run. What it refuses names the step's field
// at fault, as the step's document writes it (value, changes[1].propertyId …),
// and why; planInteractiveAutomationActions says which step it is.
func (plan *interactiveAutomationPlan) planStep(run *interactiveAutomationStepsRun, action interactiveAutomationAction) error {
	app, authorization, source := run.app, run.authorization, run.source
	switch action.Type {
	case interactiveAutomationActionDefineVariables:
		for index, variable := range action.Variables {
			if err := run.setVariable(plan, variable); err != nil {
				return automationFieldAt(err, fmt.Sprintf("variables[%d].value.", index))
			}
		}
	case interactiveAutomationActionEditProperty:
		if source.TriggerRowID == "" {
			return errAutomationNoTriggerRow
		}
		property, live, err := automationStepProperty(run.properties, action.PropertyID, source.TriggerDatabaseID)
		if err != nil || !live {
			return err
		}
		if edits, err := plan.editsRow(source.TriggerDatabaseID, source.TriggerRowID); err != nil || !edits {
			return err
		}
		row := plan.row(source.TriggerRowID, source.TriggerDatabaseID, "", false)
		cell, sets, err := plan.cellFor(property, action.Value, row, run.variables, run.triggerValues, run.executionTime)
		if err != nil {
			return automationFieldAt(err, "value.")
		}
		if sets {
			row.Values[property.ID] = cell
		}
		plan.unplanned(row)
	case interactiveAutomationActionInsertBlocks:
		if action.SourceBlockID != "" {
			return automationUnsupported("sourceBlockId copies a button's own blocks, which only a press of that button does")
		}
		if source.Kind != interactiveAutomationSourcePageButton {
			return automationRefused("type insert_blocks runs only from a button on a page, which has a place for the blocks")
		}
		place, err := interactiveAutomationBlockPlacement(app, authorization, source, action.Placement)
		if err != nil {
			return err
		}
		for index, block := range action.Blocks {
			run.blockIndex++
			if place.AfterID, err = plan.addBlock(block, place.ParentID, place.AfterID, source.Position, run.executionID, action.ID, &run.blockIndex); err != nil {
				return automationFieldAt(err, fmt.Sprintf("blocks[%d].", index))
			}
		}
	case interactiveAutomationActionAddPage:
		run.pageIndex++
		// One naming no template adds its page from the database's default
		// template, as a new row there starts, and blank where it has none:
		// a later change of that default is followed.
		if action.TemplateID == "" {
			template, err := databaseDefaultTemplateID(app, action.DatabaseID)
			if err != nil {
				return err
			}
			action.TemplateID = template
		}
		// Its row is filled from the template after it is made: a template that
		// can't be applied there is refused before anything is written.
		if action.TemplateID != "" {
			if applies, err := databaseTemplateApplies(app, action.DatabaseID, action.TemplateID); err != nil {
				return err
			} else if !applies {
				return automationNotFound("templateId %s", automationTemplateGoneWords)
			}
		}
		return plan.addPage(action, run.properties, run.variables, run.triggerValues, run.executionTime, run.executionID, run.pageIndex)
	case interactiveAutomationActionEditPages, interactiveAutomationActionArchivePages, interactiveAutomationActionSetPageIcon:
		return plan.aimAtPages(app, authorization, source, action, run.properties, run.variables, run.triggerValues, run.executionTime)
	case interactiveAutomationActionShowConfirmation:
		if plan.Confirmation != nil {
			return automationRefused("type show_confirmation comes once in a run")
		}
		resolved, err := plan.formulas.resolveMessage(action, run.variables)
		if err != nil {
			return err
		}
		title := ""
		_ = json.Unmarshal(resolved.Title, &title)
		plan.Confirmation = &interactiveAutomationConfirmation{
			Title: title, Message: resolved.Message, MessageSpans: resolved.MessageSpans,
			ConfirmLabel: resolved.ConfirmLabel, CancelLabel: resolved.CancelLabel,
		}
	case interactiveAutomationActionOpenPage:
		outcome, found := plan.openPageOutcome(app, authorization, source, action)
		if !found {
			return automationNotFound("the page it opens isn't there, or isn't one you can open")
		}
		plan.Outcomes = append(plan.Outcomes, outcome)
	case interactiveAutomationActionOpenForm:
		pageID, containerID, found := interactiveAutomationFormTarget(app, authorization, action.DatabaseID, action.ViewID)
		if !found {
			return automationNotFound("the form it opens isn't there, or isn't one you can open")
		}
		plan.Outcomes = append(plan.Outcomes, interactiveAutomationOutcome{Type: "openForm", DatabaseID: action.DatabaseID, ViewID: action.ViewID,
			PageID: pageID, ContainerID: containerID, OpenIn: action.OpenIn})
	case interactiveAutomationActionOpenUrl:
		plan.Outcomes = append(plan.Outcomes, interactiveAutomationOutcome{Type: "openUrl", URL: action.URL})
	case interactiveAutomationActionSendNotification:
		resolved, err := plan.formulas.resolveNotificationRecipients(action, run.variables)
		if err == nil {
			// Its words from their formula (interactive_automation_message.go).
			resolved, err = plan.formulas.resolveMessage(resolved, run.variables)
		}
		if err != nil {
			return err
		}
		plan.Deliveries = append(plan.Deliveries, resolved)
	case interactiveAutomationActionSendEmail,
		interactiveAutomationActionSendWebhook, interactiveAutomationActionSendSlack, interactiveAutomationActionRunAppAction:
		// Database automation delivery actions — and an app's action — are
		// durably admitted after local mutations are planned and applied.
		resolved, err := plan.formulas.resolveMessage(action, run.variables)
		if err != nil {
			return err
		}
		plan.Deliveries = append(plan.Deliveries, resolved)
	default:
		return automationUnsupported("type %q isn't a step a run makes", action.Type)
	}
	return nil
}

// automationStepProperty is the property of a step's database a step names,
// or why the step can't name it. One in the database's Deleted properties is
// no fault: the step leaves it as it is and the run goes on with the rest
// (live false), and restored, the step sets it again — the step's card says
// it is deleted (AutomationGoneProperty).
func automationStepProperty(properties map[string]interactiveAutomationProperty, propertyID, databaseID string) (interactiveAutomationProperty, bool, error) {
	property, ok := properties[propertyID]
	switch {
	case !ok || property.DatabaseID != databaseID || property.Type == graphValueTypeButton:
		return property, false, errAutomationPropertyGone
	case property.Trashed:
		return property, false, nil
	}
	return property, true, nil
}
