package app

import (
	"fmt"
	"maps"
	"strings"
)

// A variable a run's step sets is a value kept for the steps after it, which
// may be written in a later turn of the run: a step that finds its pages by a
// filter begins a turn of its own, and so does one after a confirmation or a
// webhook. "left = Stock − Sold", then Stock set to left, would put back the
// stock a person changed between the two. So a variable keeps which cells it
// was worked out from, and what they held; set to one of those, changed since
// by anyone but the run itself, it is worked out again from the pages as they
// are. Any other variable stays what it was when its step set it.

// interactiveAutomationVariableMostCells is how many cells a variable keeps:
// past them — a rollup over a long relation — it is what it was.
const interactiveAutomationVariableMostCells = 200

// interactiveAutomationVariableCells are the cells a variable was worked out
// from, by a digest of the page and its property, each with one of what it held.
type interactiveAutomationVariableCells map[string]string

func interactiveAutomationCellKey(rowID, propertyID string) string {
	return automationDigest(rowID, propertyID)[:16]
}

func interactiveAutomationCellDigest(value string) string { return automationDigest(value)[:16] }

// noted gives a row back whose property a run reads, keeping what it holds
// there for the variables worked out from it.
func (sight *interactiveAutomationSight) noted(row storedDatabaseQueryRow, property storedDatabaseQueryProperty) storedDatabaseQueryRow {
	if sight != nil {
		sight.note(row.ID, property.ID, string(row.Values[property.ID].Value))
	}
	return row
}

func (sight *interactiveAutomationSight) note(rowID, propertyID, value string) {
	if sight.cells == nil {
		sight.cells = interactiveAutomationVariableCells{}
	}
	if len(sight.cells) < interactiveAutomationVariableMostCells {
		sight.cells[interactiveAutomationCellKey(rowID, propertyID)] = interactiveAutomationCellDigest(value)
	}
}

// setVariable works a variable out for the steps after it, with the cells it
// was worked out from: those the turn read so far, and those of the variables
// it names. One that read a value closed to whoever runs it is noted, and so
// is one of such a variable (interactive_automation_closed_values.go).
func (run *interactiveAutomationStepsRun) setVariable(plan *interactiveAutomationPlan, variable interactiveAutomationVariable) error {
	sight := plan.formulas.sight
	unread := sight.unread
	value, err := evaluateInteractiveAutomationValue(variable.Value, run.variables, run.triggerValues, run.executionTime, plan.formulas)
	if err != nil {
		return err
	}
	if delete(sight.unreadVariables, variable.Name); sight.unread != unread {
		sight.unreadVariables[variable.Name] = true
	}
	cells := interactiveAutomationVariableCells{}
	maps.Copy(cells, sight.cells)
	for name, read := range plan.variableCells {
		if interactiveAutomationValueNames(variable.Value, name) {
			maps.Copy(cells, read)
		}
	}
	run.variables[variable.Name], plan.variableCells[variable.Name] = value, cells
	return nil
}

// interactiveAutomationValueNames says whether a value is a variable, or a
// formula or words that name it.
func interactiveAutomationValueNames(value interactiveAutomationValueExpression, name string) bool {
	if value.Kind == "variable" {
		return value.Name == name
	}
	written := value.Expression
	for _, span := range value.Spans {
		written += "\n" + span.Automation
	}
	return written != "" && (strings.Contains(written, name) || strings.Contains(written, automationVariableFormulaName(name)))
}

// variablesAsOf works out again the variables that earlier turns of the run
// set from a cell which is about to be written and has changed since.
func (plan *interactiveAutomationPlan) variablesAsOf(row *plannedInteractiveAutomationRow, propertyID string) error {
	run := plan.run
	if _, written := row.Values[propertyID]; written || row.Insert || run == nil || len(plan.variableCells) == 0 {
		return nil
	}
	key := interactiveAutomationCellKey(row.ID, propertyID)
	held, stale := "", map[string]bool{}
	for name, cells := range plan.variableCells {
		was, read := cells[key]
		if !read {
			continue
		}
		if held == "" {
			now, err := loadInteractiveAutomationRowCells(run.app, run.authorization.Workspace.OwnerID, row.PageID, row.ID)
			if err != nil {
				return err
			}
			held = interactiveAutomationCellDigest(now[propertyID].Value)
		}
		if was != held {
			stale[name] = true
		}
	}
	if len(stale) == 0 {
		return nil
	}
	normalized, err := normalizeInteractiveAutomationDocument(run.source.Document)
	if err != nil {
		return err
	}
	for at, action := range normalized.Document.Actions {
		if at >= run.begin {
			break
		}
		for index, variable := range action.Variables {
			again := stale[variable.Name]
			for name := range stale {
				again = again || interactiveAutomationValueNames(variable.Value, name)
			}
			if !again {
				continue
			}
			stale[variable.Name] = true
			if err := run.setVariable(plan, variable); err != nil {
				return automationActionAt(automationFieldAt(err, fmt.Sprintf("variables[%d].value.", index)), at)
			}
		}
	}
	return nil
}

// noteWritten has the variables take what the run itself writes as what their
// cells hold: only another's change has one worked out again.
func (plan *interactiveAutomationPlan) noteWritten() {
	for name, cells := range plan.variableCells {
		var own interactiveAutomationVariableCells
		for _, row := range plan.Rows {
			for propertyID, value := range row.Values {
				key := interactiveAutomationCellKey(row.ID, propertyID)
				if _, read := cells[key]; !read {
					continue
				}
				if own == nil {
					own = maps.Clone(cells)
				}
				own[key] = interactiveAutomationCellDigest(value.Value)
			}
		}
		if own != nil {
			plan.variableCells[name] = own
		}
	}
}
