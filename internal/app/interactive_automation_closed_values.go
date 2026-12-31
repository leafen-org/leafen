package app

import (
	"encoding/json"
	"errors"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a button's or an automation's run reads of a database page it reads as
// the person it runs as sees it under the properties' access rules now
// (database_property_access.go): whoever pressed the button, or whoever last
// saved or turned on the automation. Every value its steps, its formulas and
// its messages take from a page is read here.
//
// A button pressed by someone a property is closed to doesn't run, and says
// whom to ask; a property that shows them its name alone reads as empty, as
// its cell reads to them, and a formula that reads one gives nothing, as a
// formula property that does is empty to them: worked out from the empty value
// it wrote another number than there is. An automation, which no one watches run, doesn't
// go on without a value its steps were made to read: it stops and tells whoever
// it runs as why (databaseAutomationPausedReasonProperty), and one can't be
// saved or turned on by someone who doesn't see what it reads
// (database_automation_closed_values.go).

var errInteractiveAutomationPropertyHidden = errors.New(errorCodeInteractiveAutomationPropertyHidden)

// errAutomationValueClosed is a run's step reading a value closed to whoever
// it runs as: it names no property, which may be closed to them too.
var errAutomationValueClosed = refuse(errInteractiveAutomationPropertyHidden,
	"the step reads a property this account can't see: someone with full access to the database can open the property to it")

// interactiveAutomationSight tells which values a run reads.
type interactiveAutomationSight struct {
	app      core.App
	readerID string
	// unattended is an automation's run, which reads no value as empty.
	unattended bool
	readers    map[string]*databasePropertyAccessReader
	values     *databaseValueSight
	// refused is what stopped the run's reading, which a formula that goes on
	// past a value it can't read gives no way around.
	refused error
	// cells are those the turn read, for the variables worked out from them (noted).
	cells interactiveAutomationVariableCells
	// unread counts the values read as empty though closed to the reader, and
	// unreadVariables names the variables a step set from one, the run's own
	// (interactiveAutomationProgress).
	unread          int
	unreadVariables map[string]bool
}

func newInteractiveAutomationSight(app core.App, authorization pageAuthorization, source interactiveAutomationSource) *interactiveAutomationSight {
	return &interactiveAutomationSight{app: app, readerID: authorization.Workspace.PrincipalID, readers: map[string]*databasePropertyAccessReader{},
		unattended: source.Kind == interactiveAutomationSourceEvent || source.Kind == interactiveAutomationSourceSchedule}
}

// reads is whether the run reads a value of a database page; false reads it
// as empty, and a value closed to it is an error. page tells who made the page
// and whom it names, for a rule that says so.
func (sight *interactiveAutomationSight) reads(dataSourceID, propertyID string, page func() (*databasePropertyAccessRow, error)) (bool, error) {
	if sight == nil || dataSourceID == "" {
		return true, nil
	}
	reader, read := sight.readers[dataSourceID]
	if !read {
		var err error
		if reader, err = newDatabasePropertyAccessReader(sight.app, sight.readerID, []string{dataSourceID}); err != nil {
			return false, err
		}
		sight.readers[dataSourceID] = reader
	}
	if !reader.restricted(dataSourceID, propertyID) {
		return true, nil
	}
	row, err := page()
	if err != nil {
		return false, err
	}
	level, err := reader.level(dataSourceID, propertyID, row)
	if err != nil || propertyAccessShowsValues(level) {
		return err == nil, err
	}
	named, err := reader.propertyShown(dataSourceID, propertyID)
	if err != nil {
		return false, err
	}
	if sight.unattended || !named {
		sight.refused = errAutomationValueClosed
		return false, errAutomationValueClosed
	}
	sight.unread++
	return false, nil
}

// names is whether a name the run reads a database page by, which names no
// property of it, may be told to name none: where some property there is closed
// to whoever it runs as, it stops as reading that one does.
func (sight *interactiveAutomationSight) names(dataSourceID string) error {
	if sight == nil || dataSourceID == "" {
		return nil
	}
	if sight.values == nil {
		sight.values = newDatabaseValueSight(sight.app, sight.readerID)
	}
	if hides, err := sight.values.hidesProperty(dataSourceID); err != nil || !hides {
		return err
	}
	sight.refused = errAutomationValueClosed
	return errAutomationValueClosed
}

// variableRead counts a variable a step reads that was set from a value closed
// to the reader.
func (sight *interactiveAutomationSight) variableRead(name string) {
	if sight != nil && sight.unreadVariables[name] {
		sight.unread++
	}
}

// variablesRead does so for those a formula names.
func (sight *interactiveAutomationSight) variablesRead(expression string) {
	if len(sight.unreadVariables) == 0 {
		return
	}
	root, err := parseDatabaseFormula(expression)
	if err != nil {
		return // Its evaluation says so.
	}
	named := map[string]bool{}
	for stack := []*databaseFormulaNode{root}; len(stack) > 0; {
		node := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if node == nil {
			continue
		}
		if node.kind == databaseFormulaNodeIdentifier {
			named[node.text] = true
		}
		stack = append(stack, node.children...)
	}
	for name := range sight.unreadVariables {
		if named[name] || named[automationVariableFormulaName(name)] {
			sight.unread++
		}
	}
}

// readsOf is reads for a page a run's formulas read.
func (sight *interactiveAutomationSight) readsOf(row storedDatabaseQueryRow, property storedDatabaseQueryProperty) (bool, error) {
	row = sight.noted(row, property)
	return sight.reads(property.DataSourceID, property.ID, func() (*databasePropertyAccessRow, error) {
		return &databasePropertyAccessRow{ID: row.ID, CreatedBy: row.CreatedBy, People: func(propertyID string) []string {
			return peopleInValue(row.Values[propertyID].Value)
		}}, nil
	})
}

// triggerPropertyValue is a value of the page that set off the run, as a step
// takes it by its property alone.
func (formulas *interactiveAutomationFormulas) triggerPropertyValue(propertyID string, values map[string]json.RawMessage) (json.RawMessage, error) {
	if formulas != nil {
		rowID := formulas.source.TriggerRowID
		reads, err := formulas.sight.reads(formulas.source.TriggerDatabaseID, propertyID, func() (*databasePropertyAccessRow, error) {
			return storedPropertyAccessRow(formulas.app, rowID)
		})
		if err != nil {
			return nil, err
		}
		if !reads {
			return slices.Clone(graphRowValueCleared), nil
		}
	}
	value, ok := values[propertyID]
	if formulas != nil {
		formulas.sight.note(formulas.source.TriggerRowID, propertyID, string(value))
	}
	if !ok {
		return nil, automationNotFound("propertyId names a property the page that set off the run has no value of")
	}
	return append(json.RawMessage(nil), value...), nil
}

// refuseUnattendedClosedFilter refuses, for an automation's run, a step that
// finds its pages by a property whose values whoever it runs as doesn't see.
// A button's reads them as empty, as their own filter does.
func refuseUnattendedClosedFilter(
	app core.App, authorization pageAuthorization, source interactiveAutomationSource, action interactiveAutomationAction,
) error {
	if !newInteractiveAutomationSight(app, authorization, source).unattended {
		return nil
	}
	sight, err := settingsSightFor(app, authorization.Workspace.PrincipalID)
	if err != nil || sight == nil {
		return err
	}
	target, err := settingObject(action.Target)
	if err != nil {
		return err
	}
	closed, err := sight.closed(target, source.TriggerDatabaseID, unseen)
	if err == nil && closed {
		return errAutomationValueClosed
	}
	return err
}
