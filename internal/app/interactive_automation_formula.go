package app

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A formula value in an automation or button is computed when its action
// runs. prop() reads the page that triggered it as it is then, its formulas
// and rollups among it (interactiveAutomationTriggerRowValues). The automation's variables
// are names the formula can use, and so is each page its earlier add steps
// made (bindAddedPages). A page button has no triggering page, so
// prop() finds nothing there; a People automation's reads the person's row,
// their Email from their account (peopleAutomationSnapshotEmails).

type interactiveAutomationFormulas struct {
	app           core.App
	authorization pageAuthorization
	source        interactiveAutomationSource
	now           time.Time
	// sight is which values the run reads (interactive_automation_closed_values.go).
	sight *interactiveAutomationSight

	loaded   bool
	err      error
	resolver *databaseComputedResolver
	row      storedDatabaseQueryRow
	// past are the formulas whose reading past the pages the row's relations
	// hold is read (readPast).
	past []string
	// addedPages and rows are the pages the run's add steps made and the rows
	// it writes, which its formulas name (interactive_automation_step_results.go).
	addedPages map[string]string
	rows       map[string]*plannedInteractiveAutomationRow
	// writtenPages are those an earlier turn of the run added, as read once.
	writtenPages map[string]*plannedInteractiveAutomationRow
	// mentions and addedTo are how whoever it runs as reads the words it was
	// set up with and the databases it adds pages to (interactive_automation_words_as_read.go).
	mentions *databaseQueryMentionReading
	addedTo  map[string]databaseQueryContext
}

func newInteractiveAutomationFormulas(
	app core.App, authorization pageAuthorization, source interactiveAutomationSource, now time.Time,
) *interactiveAutomationFormulas {
	return &interactiveAutomationFormulas{app: app, authorization: authorization, source: source, now: now,
		sight: newInteractiveAutomationSight(app, authorization, source)}
}

// clock is the run's clock: the person's whose authority it runs on
// (personLocation), whose day its execution date, today() and the days of
// its formulas are — not UTC's, which in Seoul is yesterday until 09:00.
func (formulas *interactiveAutomationFormulas) clock() *time.Location {
	return personLocation(formulas.app, formulas.authorization.Workspace.PrincipalID)
}

// normalizeInteractiveAutomationFormula checks a formula's text reads as a
// formula.
func normalizeInteractiveAutomationFormula(value *interactiveAutomationValueExpression) error {
	value.Expression = strings.TrimSpace(value.Expression)
	if value.Expression == "" || len([]rune(value.Expression)) > maxDatabaseFormulaExpressionRunes {
		return automationRefused("expression is a formula of 1–%d characters", maxDatabaseFormulaExpressionRunes)
	}
	if _, err := parseDatabaseFormula(value.Expression); err != nil {
		var syntax databaseFormulaSyntaxError
		if errors.As(err, &syntax) {
			return automationFormulaRefused(err)
		}
		return automationRefused("expression doesn't read as a formula")
	}
	return nil
}

// automationVariableFormulaName is a variable's name in a formula: its own
// where formulas take it as a name (letters, digits and _), else one made
// from its bytes, as the editor writes it (automationFormulaNames.ts), which
// shows the variable's own name on its chip.
func automationVariableFormulaName(name string) string {
	plain := name != ""
	for index, character := range name {
		if !(databaseFormulaIdentifierStart(character) || (index > 0 && databaseFormulaASCIIDigit(character))) {
			plain = false
			break
		}
	}
	if plain {
		return name
	}
	return "var_" + hex.EncodeToString([]byte(name))
}

// load reads the triggering row and what its formulas and rollups need, once.
func (formulas *interactiveAutomationFormulas) load() error {
	if formulas.loaded {
		return formulas.err
	}
	formulas.loaded = true
	if formulas.source.TriggerRowID == "" {
		return nil
	}
	owner, pageID := formulas.authorization.Workspace.OwnerID, formulas.authorization.Page.Id
	context, err := formulas.readContext()
	if err != nil {
		formulas.err = err
		return err
	}
	rows, err := loadDatabaseQueryRowsByID(formulas.app, owner, []string{pageID}, []string{formulas.source.TriggerRowID})
	if err != nil {
		formulas.err = err
		return err
	}
	row, found := rows[formulas.source.TriggerRowID]
	if !found {
		formulas.err = errAutomationTriggerPageGone
		return formulas.err
	}
	if row.Values, err = interactiveAutomationTriggerRowValues(formulas.app, formulas.authorization, formulas.source); err != nil {
		formulas.err = err
		return err
	}
	// Its formulas read every page the row's relations hold and the rows its
	// own formulas and rollups read, however many, as its page reads them
	// (loadDatabaseRowFormulaDependencyClosure): read up to a hundred, a
	// formula over a relation of more read none of them and wrote 0.
	dependencies, err := loadDatabaseRowFormulaDependencyClosure(formulas.app, owner, pageID, row, context)
	if err != nil {
		formulas.err = err
		return err
	}
	formulas.resolve(row, context, dependencies)
	return nil
}

// readContext is the triggering row's data source, and those its values and
// the formulas read past its relations reach, as the run reads them.
func (formulas *interactiveAutomationFormulas) readContext() (databaseQueryContext, error) {
	context, err := loadDatabaseQueryContext(formulas.app, storedDatabaseQueryJob{
		PrincipalID: formulas.authorization.Workspace.PrincipalID, WorkspaceID: formulas.authorization.Workspace.WorkspaceID,
		ContentOwnerID: formulas.authorization.Workspace.OwnerID, PageID: formulas.authorization.Page.Id,
		DataSourceID: formulas.source.TriggerDatabaseID, formulas: formulas.past,
	})
	context.FormulaTime.Location = formulas.clock()
	return context, err
}

// resolve works the run's formulas out on row from related. They read the
// row and its related rows as the person running it reads them, so what it
// writes names no page they can't open (database_query_reader_mentions.go).
func (formulas *interactiveAutomationFormulas) resolve(
	row storedDatabaseQueryRow, context databaseQueryContext, related map[string]storedDatabaseQueryRow,
) {
	formulas.row = context.rowAsRead(row)
	related[row.ID] = formulas.row
	formulas.resolver = &databaseComputedResolver{
		context: context, rows: map[string]storedDatabaseQueryRow{}, base: related,
		computed: map[string]map[string]databaseComputedValue{},
		visiting: map[string]bool{}, cyclic: map[string]bool{}, now: formulas.now, sight: formulas.sight, keepsMentions: true,
	}
}

// readPast reads what expression reads past the pages the row's relations
// hold: the computed values of those pages, and the pages of their own
// relations, however many over (databaseFormulaNamings). Unread, a sum of the
// payments of the row's contracts wrote 0.
func (formulas *interactiveAutomationFormulas) readPast(expression string) error {
	if formulas.resolver == nil || slices.Contains(formulas.past, expression) {
		return nil
	}
	context := formulas.resolver.context
	namings := newDatabaseFormulaNamings(context)
	past := slices.ContainsFunc(namings.own(context.DataSourceID, namings.naming(databaseFormulaNames(expression), nil)),
		func(step databaseRowDependencyStep) bool { return step.naming != nil && len(namings.over(step)) > 0 })
	if !past {
		return nil
	}
	formulas.past = append(formulas.past, expression)
	context, err := formulas.readContext()
	if err != nil {
		return err
	}
	related, err := loadDatabaseRowNamedDependencyClosure(
		formulas.app, formulas.authorization.Workspace.OwnerID, formulas.authorization.Page.Id,
		formulas.row, context, expression, formulas.resolver.base,
	)
	if err != nil {
		return err
	}
	formulas.resolve(formulas.row, context, related)
	return nil
}

// evaluate computes a formula value with the run's variables.
func (formulas *interactiveAutomationFormulas) evaluate(
	expression string,
	variables map[string]json.RawMessage,
) (json.RawMessage, error) {
	result, err := formulas.evaluateValue(expression, variables)
	if err != nil {
		return nil, err
	}
	// Rich text stays rich: its mentions stay mentions in a title or text
	// cell, a variable and a message.
	return json.Marshal(databaseFormulaOutput(result, true))
}

// Recipient formulas consume typed people before serialization, never names or IDs as text.
func (formulas *interactiveAutomationFormulas) evaluateValue(
	expression string, variables map[string]json.RawMessage,
) (any, error) {
	if formulas == nil {
		return nil, automationUnsupported("the run works out no formula")
	}
	if err := formulas.load(); err != nil {
		return nil, err
	}
	if err := formulas.readPast(expression); err != nil {
		return nil, err
	}
	environment := &databaseFormulaEnvironment{
		now: formulas.now, location: formulas.clock(), property: func(string) (any, error) { return "", nil },
		related:  formulas.buttonPageField,
		workdays: newWorkspaceWorkdays(formulas.app, formulas.authorization.Workspace.WorkspaceID),
	}
	if formulas.resolver != nil {
		environment = formulas.resolver.formulaEnvironment(
			formulas.row, storedDatabaseQueryProperty{DataSourceID: formulas.source.TriggerDatabaseID},
		)
	}
	scope, err := formulas.contextScope()
	if err != nil {
		return nil, err
	}
	for name, value := range variables {
		scope[name] = formulas.wordsAsRead(databaseFormulaInput(databaseQueryRawValue(value)))
		scope[automationVariableFormulaName(name)] = scope[name]
	}
	if err := formulas.bindAddedPages(scope); err != nil {
		return nil, err
	}
	environment.related = formulas.addedPageField(environment.related, scope[interactiveAutomationFormulaExecutionActorName])
	unread := formulas.sight.unread
	formulas.sight.variablesRead(expression)
	result, err := evaluateDatabaseFormulaInScope(expression, environment, scope)
	if formulas.sight.refused != nil {
		return nil, formulas.sight.refused
	}
	if formulas.sight.unread != unread {
		return "", nil // It read a value closed to whoever runs it (interactive_automation_closed_values.go).
	}
	if err != nil {
		return nil, automationFormulaRefused(err)
	}
	return result, nil
}
