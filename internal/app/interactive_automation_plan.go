package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

type interactiveAutomationSource struct {
	Kind                string
	ID                  string
	Document            json.RawMessage
	Position            string
	ParentID            string
	TriggerDatabaseID   string
	TriggerRowID        string
	TriggerSnapshotJSON string
	// Label is a database button's name as its cells show it now, where its
	// document's own may be the one it had as its steps were saved.
	Label string
	// ActorID is who set off a database automation; it runs with another's
	// rights (databaseAutomationEvaluationCandidate.RunnerID).
	ActorID string
}

type interactiveAutomationProperty struct {
	ID         string `db:"id"`
	DatabaseID string `db:"data_source_id"`
	Type       string `db:"type"`
	// PageID is the page holding the property's database, which may be
	// another page than the button's (an add or edit target).
	PageID string `db:"page_id"`
	// Trashed is a property in its database's Deleted properties, which a
	// step leaves as it is (automationStepProperty).
	Trashed bool `db:"trashed"`
	// Config is the settings of a property that holds options, and of no other.
	Config string `db:"config"`
}

type interactiveAutomationRowValue struct {
	PropertyID string          `db:"property_id"`
	Type       string          `db:"type"`
	Value      string          `db:"value"`
	Spans      []graphTextSpan `db:"-"`
}

type plannedInteractiveAutomationBlock struct {
	ID           string
	ParentID     string
	AfterID      string
	Position     string
	Type         string
	Content      string
	Text         string
	TextSpans    []graphTextSpan
	Start        bool
	SourceTextID string
}

type plannedInteractiveAutomationRow struct {
	ID         string
	DatabaseID string
	// PageID is the page holding the row's database.
	PageID   string
	Position string
	Insert   bool
	Values   map[string]interactiveAutomationRowValue
}

type interactiveAutomationPlan struct {
	// SystemAuthored is a database automation's run, whose changes read as Leafen's.
	SystemAuthored bool
	// formulas computes the run's formula values against its trigger.
	progress     interactiveAutomationProgress
	formulas     *interactiveAutomationFormulas
	Confirmation *interactiveAutomationConfirmation
	Blocks       []plannedInteractiveAutomationBlock
	Rows         map[string]*plannedInteractiveAutomationRow
	Effects      interactiveAutomationEffects
	Outcomes     []interactiveAutomationOutcome
	Deliveries   []interactiveAutomationAction
	// TemplateRows are the rows it adds from a template, filled once they exist.
	TemplateRows []interactiveAutomationTemplateRow
	// The rows it archives and whose page icon it sets (interactive_automation_page_icon.go).
	interactiveAutomationRowPageWrites
	// What its steps gave for those after them (interactive_automation_step_results.go).
	interactiveAutomationStepResults
	// The pages its relation values name (interactive_automation_relations.go).
	interactiveAutomationRelationTargets
	// The options its values name (interactive_automation_options.go), and
	// whether one named none, which left its page's property as it was.
	options  interactiveAutomationOptions
	leftAsIs bool
	// pageID is the page the run belongs to, and databasePages the page
	// holding each database its actions read or write.
	pageID        string
	databasePages map[string]string
}

func loadInteractiveAutomationSource(
	app core.App,
	authorization pageAuthorization,
	locator interactiveAutomationSourceLocator,
) (interactiveAutomationSource, error) {
	ownerID := authorization.Workspace.OwnerID
	if locator.Kind == interactiveAutomationSourcePageButton {
		var row struct {
			ID       string `db:"id"`
			Position string `db:"position"`
			ParentID string `db:"parent_id"`
			Content  string `db:"content"`
		}
		err := app.DB().NewQuery(`
			SELECT [[id]], [[position]], [[parent_id]], [[content]] FROM {{leafen_blocks}}
			WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId}
				AND [[id]] = {:blockId} AND [[type]] = 'button'
		`).Bind(dbx.Params{
			"owner": ownerID, "pageId": locator.PageID, "blockId": locator.BlockID,
		}).One(&row)
		if errors.Is(err, sql.ErrNoRows) {
			return interactiveAutomationSource{}, errInteractiveAutomationNotFound
		}
		if err != nil {
			return interactiveAutomationSource{}, err
		}
		var content struct {
			Document json.RawMessage `json:"buttonActionDocument"`
		}
		if json.Unmarshal([]byte(row.Content), &content) != nil || len(content.Document) == 0 {
			return interactiveAutomationSource{}, automationRefused("the button has no steps yet: give it buttonActionDocument first")
		}
		return interactiveAutomationSource{
			Kind: locator.Kind, ID: locator.sourceID(), Document: content.Document, Position: row.Position,
			ParentID: row.ParentID,
		}, nil
	}
	if locator.Kind == interactiveAutomationSourceLegacyTemplate {
		var row struct {
			ID       string `db:"id"`
			Position string `db:"position"`
			ParentID string `db:"parent_id"`
		}
		err := app.DB().NewQuery(`
			SELECT [[id]], [[position]], [[parent_id]] FROM {{leafen_blocks}}
			WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId}
				AND [[id]] = {:blockId} AND [[type]] = 'template'
		`).Bind(dbx.Params{
			"owner": ownerID, "pageId": locator.PageID, "blockId": locator.BlockID,
		}).One(&row)
		if errors.Is(err, sql.ErrNoRows) {
			return interactiveAutomationSource{}, errInteractiveAutomationNotFound
		}
		if err != nil {
			return interactiveAutomationSource{}, err
		}
		return interactiveAutomationSource{
			Kind: locator.Kind, ID: locator.sourceID(), Position: row.Position,
			ParentID: row.ParentID,
		}, nil
	}

	var row struct {
		ID     string `db:"id"`
		Name   string `db:"name"`
		Config string `db:"config"`
	}
	err := app.DB().NewQuery(`
		SELECT [[property]].[[id]], [[property]].[[name]], [[property]].[[config]]
		FROM {{leafen_database_properties}} [[property]]
		JOIN {{leafen_database_rows}} [[row]]
			ON [[row]].[[id]] = {:rowId}
			AND [[row]].[[data_source_id]] = [[property]].[[data_source_id]]
		WHERE [[property]].[[owner]] = {:owner} AND [[property]].[[page_id]] = {:pageId}
			AND [[property]].[[id]] = {:propertyId} AND [[property]].[[type]] = 'button'
			AND [[property]].[[data_source_id]] = {:databaseId}
			AND [[row]].[[owner]] = {:owner} AND [[row]].[[page_id]] = {:pageId}
			AND ` + databaseSourceNotTrashedSQL("[[property]].[[data_source_id]]") + `
			AND ` + databaseRowNotTrashedSQL("[[row]].[[id]]") + `
	`).Bind(dbx.Params{
		"owner": ownerID, "pageId": locator.PageID, "databaseId": locator.DatabaseID,
		"rowId": locator.RowID, "propertyId": locator.PropertyID,
	}).One(&row)
	if errors.Is(err, sql.ErrNoRows) {
		return interactiveAutomationSource{}, errInteractiveAutomationNotFound
	}
	if err != nil {
		return interactiveAutomationSource{}, err
	}
	var config struct {
		Document json.RawMessage `json:"button"`
	}
	if json.Unmarshal([]byte(row.Config), &config) != nil || len(config.Document) == 0 {
		return interactiveAutomationSource{}, automationRefused("the button property has no steps yet: give it a button document first")
	}
	settings := map[string]any{}
	if err := json.Unmarshal([]byte(row.Config), &settings); err != nil {
		return interactiveAutomationSource{}, err
	}
	return interactiveAutomationSource{
		Kind: locator.Kind, ID: locator.sourceID(), Document: config.Document, Label: databaseButtonShownLabel(row.Name, settings),
		TriggerDatabaseID: locator.DatabaseID, TriggerRowID: locator.RowID,
	}, nil
}

func planInteractiveAutomationActions(
	app core.App,
	authorization pageAuthorization,
	source interactiveAutomationSource,
	document interactiveAutomationDocument,
	executionID string,
	executionTime time.Time,
	seeds ...interactiveAutomationProgress,
) (interactiveAutomationPlan, error) {
	progress := interactiveAutomationProgress{Variables: map[string]json.RawMessage{}}
	if len(seeds) == 1 {
		progress = seeds[0]
	}
	properties, err := loadInteractiveAutomationProperties(app, authorization, source, document, progress.NextAction)
	if err != nil {
		return interactiveAutomationPlan{}, err
	}
	triggerValues, err := loadInteractiveAutomationTriggerValues(app, authorization, source)
	if err != nil {
		return interactiveAutomationPlan{}, err
	}
	plan := interactiveAutomationPlan{
		Rows: map[string]*plannedInteractiveAutomationRow{},
		Effects: interactiveAutomationEffects{
			Blocks: []interactiveAutomationEffectBlock{}, Pages: []interactiveAutomationEffectPage{},
		},
		Outcomes: []interactiveAutomationOutcome{},
		formulas: newInteractiveAutomationFormulas(app, authorization, source, executionTime),
		options:  interactiveAutomationOptions{properties: properties},
		pageID:   authorization.Page.Id, databasePages: map[string]string{},
	}
	for _, property := range properties {
		plan.databasePages[property.DatabaseID] = property.PageID
	}
	variables := progress.seed(&plan)
	run := interactiveAutomationStepsRun{
		app: app, authorization: authorization, source: source, properties: properties, variables: variables,
		triggerValues: triggerValues, executionID: executionID, executionTime: executionTime,
		blockIndex: progress.BlockIndex, pageIndex: progress.PageIndex,
	}
	for index, action := range document.Actions {
		// A turn plans the steps from the run's next one (planInteractiveAutomationActionTurn).
		plan.step = index + 1
		if err := plan.planStep(&run, action); err != nil {
			return interactiveAutomationPlan{}, automationActionAt(err, progress.NextAction+index)
		}
	}
	progress.BlockIndex, progress.PageIndex = run.blockIndex, run.pageIndex
	plan.progress = progress
	return plan, nil
}

// loadInteractiveAutomationProperties reads the properties of the databases a
// turn's steps name, the turn beginning at the run's step first.
func loadInteractiveAutomationProperties(
	app core.App, authorization pageAuthorization, source interactiveAutomationSource, document interactiveAutomationDocument, first int,
) (map[string]interactiveAutomationProperty, error) {
	databaseIDs := map[string]struct{}{}
	if source.TriggerDatabaseID != "" {
		databaseIDs[source.TriggerDatabaseID] = struct{}{}
	}
	for _, action := range document.Actions {
		// A form it opens is opened, not written: whoever may answer it may
		// open it (interactiveAutomationFormTarget).
		if action.DatabaseID != "" && action.Type != interactiveAutomationActionOpenForm {
			databaseIDs[action.DatabaseID] = struct{}{}
		}
		if interactiveAutomationAimsAtPages(action) {
			databaseIDs[automationTargetDatabaseID(action)] = struct{}{}
		}
	}
	if len(databaseIDs) == 0 {
		return map[string]interactiveAutomationProperty{}, nil
	}
	ordered := make([]string, 0, len(databaseIDs))
	for id := range databaseIDs {
		ordered = append(ordered, id)
	}
	sort.Strings(ordered)
	params := dbx.Params{"owner": authorization.Workspace.OwnerID}
	bindings := make([]string, len(ordered))
	for index, id := range ordered {
		key := fmt.Sprintf("database%d", index)
		params[key] = id
		bindings[index] = "{:" + key + "}"
	}
	// A database on another page of the workspace is one the person running
	// may write to there, a button adding to and editing any database one can
	// edit; the trigger's own is the run's page's.
	sources := []struct {
		ID     string `db:"id"`
		PageID string `db:"page_id"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[source]].[[id]], [[source]].[[page_id]] FROM {{leafen_data_sources}} AS [[source]]
		WHERE [[source]].[[owner]] = {:owner} AND [[source]].[[id]] IN (` + strings.Join(bindings, ",") + `)
			AND ` + databaseSourceNotTrashedSQL("[[source]].[[id]]")).Bind(params).All(&sources); err != nil {
		return nil, err
	}
	if len(sources) != len(ordered) {
		there := map[string]bool{}
		for _, found := range sources {
			there[found.ID] = true
		}
		for _, id := range ordered {
			if !there[id] {
				return nil, automationDatabaseGone(document.Actions, first, id, automationDatabaseGoneWords)
			}
		}
	}
	for _, found := range sources {
		if found.PageID == authorization.Page.Id {
			continue
		}
		if found.ID == source.TriggerDatabaseID {
			return nil, automationNotFound("the database the button is in isn't on its page")
		}
		if err := authorizeInteractiveAutomationTargetPage(app, authorization, found.PageID); errors.Is(err, errInteractiveAutomationNotFound) {
			words := automationDatabaseClosedWords(app, authorization.Workspace.PrincipalID, found.PageID)
			return nil, refusalKeepingHold(err, refusalOnPage(automationDatabaseGone(document.Actions, first, found.ID, words), found.PageID))
		} else if err != nil {
			return nil, err
		}
	}
	return interactiveAutomationPropertiesOf(app, authorization.Workspace.OwnerID, ordered)
}

// interactiveAutomationPropertiesOf reads the properties of databases, each
// with its type, by their IDs.
func interactiveAutomationPropertiesOf(app core.App, owner string, databaseIDs []string) (map[string]interactiveAutomationProperty, error) {
	result, params, bindings := map[string]interactiveAutomationProperty{}, dbx.Params{"owner": owner}, make([]string, len(databaseIDs))
	if len(databaseIDs) == 0 {
		return result, nil
	}
	for index, id := range databaseIDs {
		key := fmt.Sprintf("database%d", index)
		params[key], bindings[index] = id, "{:"+key+"}"
	}
	rows := []interactiveAutomationProperty{}
	if err := app.DB().NewQuery(`SELECT [[property]].[[id]], [[property]].[[data_source_id]], [[property]].[[type]], [[source]].[[page_id]],
			NOT ` + databasePropertyNotTrashedSQL("[[property]].[[id]]") + ` AS [[trashed]],
			CASE WHEN [[property]].[[type]] IN ('select', 'status', 'multi_select') THEN [[property]].[[config]] ELSE '' END AS [[config]]
		FROM {{leafen_database_properties}} AS [[property]]
		JOIN {{leafen_data_sources}} AS [[source]] ON [[source]].[[id]] = [[property]].[[data_source_id]]
			AND [[source]].[[owner]] = [[property]].[[owner]] AND [[source]].[[page_id]] = [[property]].[[page_id]]
		WHERE [[property]].[[owner]] = {:owner} AND [[property]].[[data_source_id]] IN (` + strings.Join(bindings, ",") + `)`).Bind(params).All(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.ID] = row
	}
	return result, nil
}

func loadInteractiveAutomationTriggerValues(
	app core.App, authorization pageAuthorization, source interactiveAutomationSource,
) (map[string]json.RawMessage, error) {
	result := map[string]json.RawMessage{}
	if source.TriggerRowID == "" {
		return result, nil
	}
	if source.TriggerSnapshotJSON != "" {
		values := map[string]graphRowValue{}
		if json.Unmarshal([]byte(source.TriggerSnapshotJSON), &values) != nil {
			return nil, errAutomationTriggerValues
		}
		for propertyID, value := range values {
			result[propertyID] = append(json.RawMessage(nil), value.Value...)
		}
		return result, nil
	}
	rows := []interactiveAutomationRowValue{}
	if err := app.DB().NewQuery(`SELECT [[property_id]], [[type]], [[value]] FROM {{leafen_database_row_values}}
		WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId} AND [[row_id]] = {:rowId}`).Bind(dbx.Params{
		"owner": authorization.Workspace.OwnerID, "pageId": authorization.Page.Id, "rowId": source.TriggerRowID,
	}).All(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.PropertyID] = json.RawMessage(row.Value)
	}
	return result, nil
}
