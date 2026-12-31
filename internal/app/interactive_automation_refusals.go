package app

import (
	"errors"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a refused button, template or automation run says to fix
// (request_refusal.go): the step and field of its actions as the document
// names them (actions[2].url …) and why, after "Check what to run.", and a
// run in a state it can't go on from says that state instead of "This ID or
// checksum was used for a different run." Status and code stay the route's.

// automationRefused refuses an automation document or run for the reason
// given.
func automationRefused(format string, args ...any) error {
	return refuse(errInteractiveAutomationInvalid, format, args...)
}

// automationRunRefused refuses a run for the state given.
func automationRunRefused(format string, args ...any) error {
	return refuse(errInteractiveAutomationConflict, format, args...)
}

// automationNotFound refuses a step whose target isn't there for whoever runs
// it: the words are the same for one that is gone and one they may not see.
func automationNotFound(format string, args ...any) error {
	return refuse(errInteractiveAutomationNotFound, format, args...)
}

// automationUnsupported refuses a step this run can't make.
func automationUnsupported(format string, args ...any) error {
	return refuse(errInteractiveAutomationUnsupported, format, args...)
}

// automationBlockRefused refuses a block no step adds to a page.
func automationBlockRefused(blockType string) error {
	return automationUnsupported("type %q isn't a block a step adds", blockType)
}

// automationWholeStep is whether a refusal is about its step, or the page it
// acts on, as a whole: its reason names no field ("the page …").
func automationWholeStep(err error) bool { return strings.HasPrefix(refusalReason(err), "the ") }

// automationFieldAt places a refusal under a field of its step ("value.",
// "changes[1].value."), one about the whole step staying the step's.
func automationFieldAt(err error, at string) error {
	if automationWholeStep(err) {
		return err
	}
	return refusalAt(err, at)
}

// automationFieldSaidAs is a refusal of a formula or of words as the step's
// own field holding them names it.
func automationFieldSaidAs(err error, field, said string) error {
	var refusal *requestRefusal
	if !errors.As(err, &refusal) || !strings.HasPrefix(refusal.reason, field) {
		return err
	}
	return &requestRefusal{kind: refusal.kind, reason: said + strings.TrimPrefix(refusal.reason, field)}
}

// automationActionAt places a step's refusal at its place in the actions: at
// the field it names (actions[2].url …), or at the step when its reason is
// about the step, or the page it acts on, as a whole (actions[2]: the page …).
func automationActionAt(err error, index int) error {
	if automationWholeStep(err) {
		return refusalAt(err, fmt.Sprintf("actions[%d]: ", index))
	}
	return refusalAt(err, fmt.Sprintf("actions[%d].", index))
}

// automationFormulaRefused refuses a formula that gave no value on the run,
// with what its reading says of it where it says something.
func automationFormulaRefused(err error) error {
	var syntax databaseFormulaSyntaxError
	if errors.As(err, &syntax) {
		return automationRefused("expression doesn't read as a formula: %s", strings.TrimSuffix(syntax.description, "."))
	}
	return automationRefused("expression gives no value: a name or function in it isn't one this run has, or takes other values")
}

// automationReasonAfter is a reason another reader gave, after what a step's
// refusal says, or nothing.
func automationReasonAfter(reason string) string {
	if reason == "" {
		return ""
	}
	return ": " + reason
}

// automationValueRefused is why a step's value couldn't be worked out, as a
// value the step can't set, whatever kept it from being; one closed to whoever
// the run runs as stays that.
func automationValueRefused(err error) error {
	if errors.Is(err, errInteractiveAutomationPropertyHidden) {
		return err
	}
	return automationRefused("%s", firstNonempty(refusalReason(err), "value can't be worked out"))
}

// automationValueFitRefused refuses a value its property's type doesn't hold,
// at the field the value comes from.
func automationValueFitRefused(expression interactiveAutomationValueExpression, propertyType string) error {
	return automationRefused("%s gives a value a %s property doesn't hold", automationValueField(expression), propertyType)
}

// automationValueField is the field a step's value comes from, as the step names it.
func automationValueField(expression interactiveAutomationValueExpression) string {
	field := map[string]string{"variable": "name", "trigger_property": "propertyId", "formula": "expression", "literal": "value"}[expression.Kind]
	return firstNonempty(field, "kind")
}

// automationDatabaseGone refuses the first of a turn's steps that names a
// database the run can't write to, at its place among all of the run's
// steps, the turn beginning at first; or the run whose own database it is.
// words say why (automationDatabaseClosedWords).
func automationDatabaseGone(actions []interactiveAutomationAction, first int, databaseID, words string) error {
	for index, action := range actions {
		field := ""
		if interactiveAutomationAimsAtPages(action) && automationTargetDatabaseID(action) == databaseID {
			field = "target.databaseId"
		} else if action.DatabaseID == databaseID && action.Type != interactiveAutomationActionOpenForm {
			field = "databaseId"
		}
		if field != "" {
			return automationActionAt(automationNotFound("%s %s", field, words), first+index)
		}
	}
	return automationNotFound("the database the button is in isn't there")
}

const automationDatabaseGoneWords = "names a database that isn't there, or that you can't edit"

const automationDatabaseHeldWords = "names a database whose page takes no changes for now, as a move or another operation holds it; " +
	"run it, or turn it on, again once that ends"

// automationDatabaseClosedWords is why a run can't write to a database on the
// page pageID: an operation holds the page for a while, or it is gone.
func automationDatabaseClosedWords(app core.App, principalID, pageID string) string {
	if pageHeldForMember(app, principalID, pageID) != "" {
		return automationDatabaseHeldWords
	}
	return automationDatabaseGoneWords
}

// automationTemplateGoneWords is what a step naming a template its database
// can't add a page from is told.
const automationTemplateGoneWords = "names a template its database doesn't have, or a database no page shows"

const automationNotFoundWords = "Button, template or target content not found."

// interactiveAutomationRefusalMessage is a refused run's words.
func interactiveAutomationRefusalMessage(base string, err error) string {
	return refusalMessage(base, refusalReason(err))
}

// interactiveAutomationConflictMessage is a run refused for its state.
func interactiveAutomationConflictMessage(err error) string {
	if reason := refusalReason(err); reason != "" {
		return refusalMessage("This run can't go on this way.", reason)
	}
	return "This ID or checksum was used for a different run."
}

// interactiveAutomationRunInputRefusal is why a run's own fields can't be
// used, or nil.
func interactiveAutomationRunInputRefusal(input interactiveAutomationExecuteInput) error {
	switch {
	case !boundedAutomationString(input.ExecutionID, interactiveAutomationMaxIdentifierRunes):
		return automationRefused("executionId is a new id of yours for the run, 1–%d characters", interactiveAutomationMaxIdentifierRunes)
	case len(input.ConfirmationToken) > 1024 || len(input.ContinuationToken) > 1024:
		return automationRefused("confirmationToken and continuationToken are the tokens a run gave back, at most 1024 characters")
	case input.ContinuationToken != "" && (input.ConfirmationToken != "" || input.Cancel || input.Undo || input.Redo):
		return automationRefused("continuationToken goes alone: not with confirmationToken, cancel, undo or redo")
	case (input.Undo || input.Redo) && (input.Cancel || input.ConfirmationToken != "") || input.Undo && input.Redo:
		return automationRefused("undo and redo go alone: not together, nor with cancel or confirmationToken")
	case input.KeepBlocks && !input.Undo:
		return automationRefused("keepBlocks goes with undo: the blocks the run added stay, for you to remove")
	}
	return nil
}

// errAutomationConfirmationToken is a confirmation that isn't the one the
// run is waiting on.
var errAutomationConfirmationToken = automationRunRefused("confirmationToken isn't the one the run gave for the step it waits on")

// Why a run can't go on, or be undone, as it is now: each says what changed,
// not the run's ID (interactiveAutomationConflictMessage).
var (
	errAutomationContinuationToken = automationRunRefused("continuationToken isn't the one the run gave to go on")
	errAutomationCopyFailed        = automationRunRefused("the copy of its blocks failed; run it again")
	errAutomationUndoBlockGone     = automationRunRefused("a block it added isn't on the page any more")
	errAutomationUndoBlockChanged  = automationRunRefused("a block it added was edited, moved or given blocks of its own since it ran")
	errAutomationNotUndone         = automationRunRefused("it wasn't undone: redo does again what an undo took back")
	errAutomationRedoBlocks        = automationRunRefused("undoing it removed blocks it had added, which redo doesn't bring back: run the button again with a new executionId")
	errAutomationTurnPages         = automationRunRefused("a page it changed is one you can't change now, and undo and redo take the whole run or nothing")
)

// Refusals more than one step says.
var (
	errAutomationNoTriggerRow     = automationRefused("the step acts on the triggering page, which a button on a page has none of: it runs from a database's button property")
	errAutomationTargetNotTrigger = automationRefused("target is trigger_page: the step acts on the page whose button was pressed")
	errAutomationPropertyGone     = automationNotFound("propertyId names a property the step's database doesn't have, or a button")
	errAutomationTriggerPageGone  = automationNotFound("the page that set off the run isn't there any more")
	errAutomationAddedPageMissing = automationNotFound("value names the page an earlier step adds, which this run didn't add")
	errAutomationAddedPageAwaited = automationNotFound("the page an earlier step adds isn't written yet")
	errAutomationTriggerValues    = automationRefused("the values the page that set off the run had then can't be read")
	errAutomationPeople           = automationRefused("value is a list of people, each an id of 1–%d characters, {\"id\"} or {\"source\": \"%s\" or \"%s\"}",
		interactiveAutomationMaxIdentifierRunes, interactiveAutomationRecipientExecutionActor, interactiveAutomationRecipientPageCreator)
	errAutomationPages = automationRefused("value is a list of pages, each an id of 1–%d characters, {\"id\"}, {\"source\": \"%s\"} or "+
		"{\"source\": \"%s\", \"actionId\": an earlier add_page step's id}",
		interactiveAutomationMaxIdentifierRunes, interactiveAutomationValueTriggerPage, interactiveAutomationTargetAddedPage)
	errAutomationRecipientPeople = automationRefused("expression gives something other than a person or a flat list of people")
	errAutomationOpenIn          = automationRefused("openIn is left out, or side_peek, center_peek or full_page")
	errAutomationMessage         = automationRefused("message is at most %d characters, its messageSpans spell it, or messageFormula is one formula", interactiveAutomationMaxMessageRunes)
)
