package app

import (
	"context"
	"encoding/json"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// What a run works out from a page's values goes over nothing changed since it
// read them: "Stock − Sold" is of the stock there is as it is written.
//
// The run reads the page that set it off as it is while its steps are worked
// out, not as the edit that set it off left it, and writes its own page in the
// same transaction, so nothing comes between. A person who set the stock just
// after the edit had it set back by a run that counted from the stock before,
// with no word of it (2026-12-30).
//
// Rows of another page's database are written in that page's own transaction,
// after. There each value that was worked out from what pages hold — a
// formula's, a variable's, one added to what the cell holds — is compared with
// what the run found in the cell. Held as it was, it is written as worked out;
// changed since, by a person or by another run, the step is worked out again
// from the pages as they are now, in that transaction, so once is enough. The
// page that set off the run is then read as the run had read it: its own steps
// may have changed that page meanwhile. A value written out in the step goes
// over whatever is there, as it says to.
//
// Where a step can't be worked out any more — a formula's database gone, the
// run's page closed to whoever it runs as — nothing is written over the value
// changed since: an automation's write is tried again and then given up, as one
// refused is, and a button's press says why.

// interactiveAutomationWriteAgain is what works a run's values for another
// page out again as they are written.
type interactiveAutomationWriteAgain struct {
	PageID      string                        `json:"pageId"`
	Source      interactiveAutomationSource   `json:"source"`
	Document    interactiveAutomationDocument `json:"document"`
	ExecutionID string                        `json:"executionId"`
	At          time.Time                     `json:"at"`
	Progress    interactiveAutomationProgress `json:"progress"`
	// Read is what each cell whose value was worked out held then, by its row
	// and property; one that held nothing has no type.
	Read map[string]map[string]interactiveAutomationCell `json:"read"`
}

// interactiveAutomationReadCells is what a run read of the cells it writes on
// other pages (noteRead), and what works them out again.
type interactiveAutomationReadCells struct {
	readCells map[string]map[string]interactiveAutomationCell
	again     *interactiveAutomationWriteAgain
}

// phaseOfRun is the part of a run one plan is of.
type phaseOfRun struct {
	document    interactiveAutomationDocument
	executionID string
	at          time.Time
	begun       interactiveAutomationProgress
}

// interactiveAutomationTriggerRowValues are the values of the page that set
// off a run, as they are now — or as the run read them, for what it works out
// again. A person's Email in People is their account's.
func interactiveAutomationTriggerRowValues(
	app core.App, authorization pageAuthorization, source interactiveAutomationSource,
) (map[string]graphRowValue, error) {
	values := map[string]graphRowValue{}
	if source.TriggerRowID == "" {
		return values, nil
	}
	if source.TriggerSnapshotJSON != "" {
		if json.Unmarshal([]byte(source.TriggerSnapshotJSON), &values) != nil {
			return nil, errAutomationTriggerValues
		}
		return values, nil
	}
	rows, err := loadDatabaseQueryValues(app, authorization.Workspace.OwnerID, []string{authorization.Page.Id}, []string{source.TriggerRowID})
	if err == nil && source.Kind == interactiveAutomationSourceEvent {
		err = peopleAutomationSnapshotEmails(app, rows)
	}
	return rows[source.TriggerRowID], err
}

// interactiveAutomationTriggerCells are those values alone, by property.
func interactiveAutomationTriggerCells(values map[string]graphRowValue) map[string]json.RawMessage {
	cells := make(map[string]json.RawMessage, len(values))
	for propertyID, value := range values {
		cells[propertyID] = append(json.RawMessage(nil), value.Value...)
	}
	return cells
}

// interactiveAutomationValueReads says a step's value is worked out from what
// pages hold, the cell it goes into among it: a formula, a variable, which may
// be one's, or items put into the cell's own by a mode.
func interactiveAutomationValueReads(expression interactiveAutomationValueExpression) bool {
	return expression.Kind == "formula" || expression.Kind == "variable" || expression.Mode != ""
}

// noteRead keeps what a cell on another page holds as the value for it is
// worked out.
func (plan *interactiveAutomationPlan) noteRead(
	property interactiveAutomationProperty, expression interactiveAutomationValueExpression, row *plannedInteractiveAutomationRow,
) error {
	if row.Insert || row.PageID == plan.pageID || plan.formulas == nil || !interactiveAutomationValueReads(expression) {
		return nil
	}
	if _, read := plan.readCells[row.ID][property.ID]; read {
		return nil
	}
	cells, err := loadInteractiveAutomationRowCells(plan.formulas.app, plan.formulas.authorization.Workspace.OwnerID, row.PageID, row.ID)
	if err != nil {
		return err
	}
	if plan.readCells == nil {
		plan.readCells = map[string]map[string]interactiveAutomationCell{}
	}
	if plan.readCells[row.ID] == nil {
		plan.readCells[row.ID] = map[string]interactiveAutomationCell{}
	}
	plan.readCells[row.ID][property.ID] = cells[property.ID]
	return nil
}

// keepForWriting keeps what works the plan's values for other pages out again,
// where any was worked out from what pages hold: the steps that give or set
// them, and the page that set off the run as it was read.
func (plan *interactiveAutomationPlan) keepForWriting(
	source interactiveAutomationSource, trigger map[string]graphRowValue, phase phaseOfRun,
) error {
	if len(plan.readCells) == 0 {
		return nil
	}
	snapshot, err := json.Marshal(trigger)
	if err != nil {
		return err
	}
	source.TriggerSnapshotJSON = string(snapshot)
	again := &interactiveAutomationWriteAgain{PageID: plan.pageID, Source: source, Document: phase.document,
		ExecutionID: phase.executionID, At: phase.at, Read: plan.readCells,
		Progress: interactiveAutomationProgress{Variables: phase.begun.Variables, AddedPages: phase.begun.AddedPages,
			VariableCells: phase.begun.VariableCells, UnreadVariables: phase.begun.UnreadVariables, NextAction: phase.begun.NextAction,
			BlockIndex: phase.begun.BlockIndex, PageIndex: phase.begun.PageIndex}}
	again.Document.Actions = nil
	for _, action := range phase.document.Actions {
		switch action.Type {
		case interactiveAutomationActionDefineVariables, interactiveAutomationActionAddPage, interactiveAutomationActionEditPages:
			again.Document.Actions = append(again.Document.Actions, action)
		}
	}
	plan.again = again
	return nil
}

// forPage is what works out again the values of the rows a page's write
// names, nil where none was worked out from what pages hold.
func (again *interactiveAutomationWriteAgain) forPage(operations []graphOperation) *interactiveAutomationWriteAgain {
	if again == nil {
		return nil
	}
	own := *again
	own.Read = map[string]map[string]interactiveAutomationCell{}
	for _, operation := range operations {
		if operation.Row != nil && len(again.Read[operation.Row.ID]) > 0 {
			own.Read[operation.Row.ID] = again.Read[operation.Row.ID]
		}
	}
	if len(own.Read) == 0 {
		return nil
	}
	return &own
}

// interactiveAutomationWrittenAgain is a cell whose value was worked out again
// as it was written: what it held then, and the value.
type interactiveAutomationWrittenAgain struct {
	rowID, propertyID string
	held, wrote       interactiveAutomationCell
}

// changedSince are the cells that hold something else than the run read there,
// with what they hold.
func (again *interactiveAutomationWriteAgain) changedSince(app core.App, ownerID, pageID string) ([]interactiveAutomationWrittenAgain, error) {
	changed := []interactiveAutomationWrittenAgain{}
	for rowID, read := range again.Read {
		cells, err := loadInteractiveAutomationRowCells(app, ownerID, pageID, rowID)
		if err != nil {
			return nil, err
		}
		for propertyID, was := range read {
			if held := cells[propertyID]; !interactiveAutomationCellsSame(held, was) {
				changed = append(changed, interactiveAutomationWrittenAgain{rowID: rowID, propertyID: propertyID, held: held})
			}
		}
	}
	return changed, nil
}

// workOut gives a page's write with the values of the cells changed since the
// run read them worked out again from the pages as they are, and says which.
func (write interactiveAutomationOtherPageWrite) workOut(
	app core.App, principalID string, page pageAuthorization,
) ([]graphOperation, []interactiveAutomationWrittenAgain, error) {
	again := write.Again
	changed, err := again.changedSince(app, page.Workspace.OwnerID, page.Page.Id)
	if err != nil || len(changed) == 0 {
		return write.Operations, nil, err
	}
	authorization, err := authorizePageBody(app, principalID, again.PageID, permissionWorkspaceWrite)
	if err != nil {
		return nil, nil, err
	}
	plan, err := planInteractiveAutomationActions(app, authorization, again.Source, again.Document, again.ExecutionID, again.At, again.Progress.kept())
	if err != nil {
		return nil, nil, err
	}
	operations := make([]graphOperation, len(write.Operations))
	rows := map[string]*graphDatabaseRow{}
	for index, operation := range write.Operations {
		if operation.Row != nil {
			row := *operation.Row
			row.Values = make(map[string]graphRowValue, len(operation.Row.Values))
			for propertyID, value := range operation.Row.Values {
				row.Values[propertyID] = value
			}
			operation.Row, rows[row.ID] = &row, &row
		}
		operations[index] = operation
	}
	for index := range changed {
		cell := &changed[index]
		row := rows[cell.rowID]
		if row == nil {
			continue
		}
		planned, set := plan.Rows[cell.rowID]
		var value interactiveAutomationRowValue
		if set {
			value, set = planned.Values[cell.propertyID]
		}
		if !set {
			// It gives nothing for the cell now, an option the property hasn't: it stays as it is.
			delete(row.Values, cell.propertyID)
			cell.wrote = cell.held
			continue
		}
		row.Values[cell.propertyID] = graphRowValue{Type: value.Type, Value: json.RawMessage(value.Value), Spans: value.Spans}
		cell.wrote = interactiveAutomationCell{Type: value.Type, Value: value.Value, Spans: value.Spans}
	}
	return operations, changed, nil
}

// applyInteractiveAutomationWriteAgain writes a run's rows on another page
// whose values were worked out from what pages hold, those changed since
// worked out again; kept is told, in the write's transaction, which were.
func applyInteractiveAutomationWriteAgain(
	ctx context.Context, ygo *pocketBaseYgoPersistence, principalID string, write interactiveAutomationOtherPageWrite, automation bool,
	kept func(core.App, []interactiveAutomationWrittenAgain) error,
) error {
	written := []interactiveAutomationWrittenAgain(nil)
	requestHash := automationDigest("write-again", write.mutationID())
	ahead := newDatabaseClosureAhead()
	hooks := contentGraphMutationHooks{PersonChange: true, AutomationWrite: automation, StepsKeepGraph: true}
	hooks.ResolveRequestHash = func(core.App, pageAuthorization, *crdt.Doc) (string, error) { return requestHash, nil }
	hooks.PrepareInput = func(app core.App, page pageAuthorization, _ *crdt.Doc, input graphMutationInput) (graphMutationInput, error) {
		// A retry of one written already is answered as it was.
		if _, found, err := storedGraphMutationReplay(app, page.Workspace.OwnerID, page.Page.Id, input.MutationID, requestHash); err != nil || found {
			return input, err
		}
		closing := ahead.opening()
		operations, cells, err := write.workOut(app, principalID, page)
		closing()
		if ahead.asked() {
			return input, errDatabaseClosureAhead
		}
		input.Operations, written = operations, cells
		return input, err
	}
	hooks.AfterApply = func(app core.App, _ pageAuthorization, _ *crdt.Doc) error {
		if err := write.carryBroughtIn(app); err != nil || len(written) == 0 || kept == nil {
			return err
		}
		return kept(app, written)
	}
	apply := func() error {
		_, err := ygo.applyContentGraphMutationContext(withDatabaseClosureAhead(ctx, ahead), principalID, write.PageID,
			graphMutationInput{MutationID: write.mutationID(), Operations: write.Operations}, hooks)
		return err
	}
	err := apply()
	// Related rows a formula of it reads whole are read outside the write
	// connection, and the write made again with them (database_row_closure_ahead.go).
	for err != nil && ahead.asked() {
		if err = ahead.read(ctx, ygo.app); err == nil {
			err = apply()
		}
	}
	return err
}

// noteWrittenAgain keeps, for a button's "실행 취소", what the cells its run
// worked out again held and hold.
func (run *interactiveAutomationButtonRun) noteWrittenAgain(app core.App, written []interactiveAutomationWrittenAgain) error {
	for _, cell := range written {
		entry, known := run.progress.UndoRows[cell.rowID]
		if !known || entry.Created {
			continue
		}
		if cell.held.Type == "" {
			delete(entry.Before, cell.propertyID)
		} else {
			entry.Before[cell.propertyID] = cell.held
		}
		entry.Wrote[cell.propertyID] = cell.wrote
	}
	return saveInteractiveAutomationResult(app, run.stored, true, run.response, run.progress)
}
