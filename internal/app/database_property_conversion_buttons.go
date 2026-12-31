package app

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// Where the steps that set a property stand: an automation of any database of
// the workspace, a button property of one, and a button on any page. An
// automation's are converted with the property's type (convertAutomationSteps).
// A button's are its page's to keep, so each page is changed on its own right
// after, before the property's cells (convertButtonsTurn), and a button
// pressed before its page's turn is run by what that turn will make of it
// (stepsAsTypesNow).
//
// None of it is anyone's edit: the pages keep when and by whom they were last
// edited, no one is notified, no webhook or automation hears of it, and an
// automation keeps who saved it last, whose access it runs with.

// How far a conversion's buttons are (leafen_database_property_conversions.buttons).
const (
	// One made by a server that left the steps as they were.
	conversionButtonsLeft = 0
	conversionButtonsWait = 1
	conversionButtonsDone = 2
)

// stepConversion converts the values steps set the property of a conversion
// to. making is the type's own change, which makes the options they name; when
// settled the conversion was made before now; done are those this conversion
// converted already. turned is of a button whose page had its turn, and
// untoldUntil when the last change was made whose record is no longer kept,
// for the rules alone that are from before one (convertRulesUntold).
type stepConversion struct {
	history     databasePropertyConversionHistory
	reader      *databasePropertyConversionReader
	making      bool
	settled     bool
	done        map[string]bool
	turned      bool
	untoldUntil int64
}

// convert converts the values the steps in a document set and the rules it
// compares the property by, as carrier keeps it, and gives the document after
// and what to keep of them: none where nothing changed.
func (steps stepConversion) convert(app core.App, raw string, carrier stepCarrier) (string, []convertedPropertyValue, error) {
	document, decoded := stepDocument(raw)
	if !decoded {
		return "", nil, nil
	}
	conversion := steps.history.conversion
	held, byCell := []heldPropertyValue{}, map[string]stepPropertyValue{}
	for _, value := range stepPropertyValues(document, carrier.name, conversion.PropertyID, conversion.FromType) {
		if !steps.done[value.Cell] && steps.untoldUntil == 0 {
			held = append(held, value.heldPropertyValue)
			byCell[value.Cell] = value
		}
	}
	converted, err := []convertedPropertyValue{}, error(nil)
	if len(held) > 0 {
		if converted, err = convertHeldPropertyValues(app, steps.history, steps.reader, held, steps.settled); err != nil {
			return "", nil, err
		}
	}
	changed := converted[:0]
	for _, one := range converted {
		if !steps.making && one.Value != nil && !steps.reader.settingsName(one.Value) {
			one.Value = nil
		}
		if value := byCell[one.Cell]; value.put(conversion.ToType, &one) {
			changed = append(changed, one)
		}
	}
	rules, err := steps.convertRules(app, document, carrier)
	if converted = append(changed, rules...); err != nil || len(converted) == 0 {
		return "", nil, err
	}
	var encoded strings.Builder
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(document); err != nil {
		return "", nil, err
	}
	return strings.TrimSuffix(encoded.String(), "\n"), converted, nil
}

// convertAutomationSteps converts the values the workspace's automations set
// the property to, and what they wait for of it.
func (steps stepConversion) convertAutomationSteps(app core.App) error {
	conversion := steps.history.conversion
	automations := []struct {
		ID      string `db:"id"`
		Trigger string `db:"trigger_json"`
		Action  string `db:"action_json"`
		Created int64  `db:"created"`
		Updated int64  `db:"updated"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[id]], [[trigger_json]], [[action_json]], [[created]], [[updated]] FROM {{leafen_database_automation_definitions}}
		WHERE [[workspace_id]]={:workspaceId} AND [[status]]!='deleted' AND instr([[trigger_json]] || [[action_json]], {:propertyId}) > 0 ORDER BY [[id]]`).
		Bind(dbx.Params{"workspaceId": conversion.WorkspaceID, "propertyId": conversion.PropertyID}).All(&automations); err != nil {
		return err
	}
	for _, automation := range automations {
		carrier := stepCarrier{name: "automation:" + automation.ID, created: automation.Created, written: automation.Updated}
		document, converted, err := steps.convert(app, automation.Action, carrier)
		if err != nil {
			return err
		}
		carrier.name = "trigger:" + automation.ID
		trigger, waited, err := steps.convert(app, automation.Trigger, carrier)
		if err != nil {
			return err
		}
		if len(converted)+len(waited) == 0 {
			continue
		}
		document, trigger = cmp.Or(document, automation.Action), cmp.Or(trigger, automation.Trigger)
		if err := inWorkspaceImportSavepoint(app, func() error {
			if _, err := app.DB().NewQuery(`UPDATE {{leafen_database_automation_definitions}}
				SET [[trigger_json]]={:trigger}, [[action_json]]={:action}, [[revision]]=[[revision]]+1, [[updated]]={:updated} WHERE [[id]]={:id}`).
				Bind(dbx.Params{"trigger": trigger, "action": document, "updated": time.Now().UTC().UnixMilli(), "id": automation.ID}).Execute(); err != nil {
				return err
			}
			return steps.keep(app, append(converted, waited...))
		}); err != nil {
			return err
		}
	}
	return nil
}

// keep keeps what the conversion made of the steps with its record.
func (steps stepConversion) keep(app core.App, converted []convertedPropertyValue) error {
	if steps.untoldUntil > 0 {
		return nil
	}
	for _, value := range converted {
		if err := keepDatabasePropertyConversionCells(app, value.turn); err != nil {
			return err
		}
	}
	return nil
}

// stepButton is a button that keeps steps: a block of a page or a property
// of a database.
type stepButton struct {
	ID         string         `db:"id"`
	PageID     string         `db:"page_id"`
	ParentID   sql.NullString `db:"parent_id"`
	SourceID   string         `db:"source_id"`
	Name       string         `db:"name"`
	Position   string         `db:"position"`
	Content    string         `db:"content"`
	OnDatabase bool           `db:"on_database"`
	Created    int64          `db:"created"`
	Updated    int64          `db:"updated"`
}

func (button stepButton) carrier() stepCarrier {
	carrier := stepCarrier{name: "button:" + button.ID, created: button.Created, written: button.Updated, pageID: button.PageID}
	if !button.OnDatabase {
		carrier.blockID = button.ID
	}
	return carrier
}

// loadStepButtons are the workspace's buttons that name the property, on one
// page alone where pageID is given.
func loadStepButtons(app core.App, workspaceID, propertyID, pageID string) ([]stepButton, error) {
	buttons, among := []stepButton{}, ` AND [[workspace_id]]={:workspaceId}`
	if pageID != "" {
		among += ` AND [[page_id]]={:pageId}`
	}
	err := app.DB().NewQuery(stepButtonsSQL(among, `{:propertyId}`) + ` ORDER BY [[page_id]], [[id]]`).
		Bind(dbx.Params{"workspaceId": workspaceID, "propertyId": propertyID, "pageId": pageID}).All(&buttons)
	return buttons, err
}

// stepButtonsSQL reads buttons, those alone whose steps name what naming says
// where it is given.
func stepButtonsSQL(among, naming string) string {
	named := func(column string) string {
		if naming == "" {
			return among
		}
		return among + ` AND instr(` + column + `, ` + naming + `) > 0`
	}
	return `SELECT [[id]], [[page_id]], [[parent_id]], '' AS [[source_id]], '' AS [[name]], [[position]], [[content]], FALSE AS [[on_database]], [[created]], [[updated]]
		FROM {{leafen_blocks}} WHERE [[type]]='button'` + named("[[content]]") + `
		UNION ALL
		SELECT [[id]], [[page_id]], NULL, [[data_source_id]], [[name]], [[position]], [[config]], TRUE, [[created]], [[updated]]
		FROM {{leafen_database_properties}} WHERE [[type]]='button'` + named("[[config]]")
}

// convertStepsWithType converts the automations' steps with the property's
// type, and makes the options the buttons' steps name, which their pages'
// turns then find.
func convertStepsWithType(app core.App, history databasePropertyConversionHistory, reader *databasePropertyConversionReader) error {
	steps := stepConversion{history: history, reader: reader, making: true}
	if err := steps.convertAutomationSteps(app); err != nil {
		return err
	}
	if history.conversion.ListedOptions || !databasePropertyConversionListsOptions(history.conversion.ToType) {
		return nil
	}
	buttons, err := loadStepButtons(app, history.conversion.WorkspaceID, history.conversion.PropertyID, "")
	if err != nil {
		return err
	}
	for _, button := range buttons {
		if _, _, err := steps.convert(app, button.Content, button.carrier()); err != nil {
			return err
		}
	}
	return nil
}

// stepConversionOf prepares the conversion of steps for a recorded
// conversion, nil where its property changed since.
func stepConversionOf(app core.App, conversion storedDatabasePropertyConversion, settled bool) (*stepConversion, error) {
	ahead, err := databaseConversionReadAhead(app, conversion)
	if err != nil || ahead == nil {
		return nil, err
	}
	kept := []string{}
	if err := app.DB().NewQuery(`SELECT [[row_id]] FROM {{leafen_database_property_conversion_cells}}
		WHERE [[conversion_id]]={:id} AND [[row_id]]>='!step:' AND [[row_id]]<'!step;'`).Bind(dbx.Params{"id": conversion.ID}).Column(&kept); err != nil {
		return nil, err
	}
	steps := &stepConversion{history: ahead.history, reader: ahead.reader, settled: settled, done: map[string]bool{}}
	for _, cell := range kept {
		steps.done[cell] = true
	}
	return steps, nil
}

// convertButtons converts the steps of the buttons a conversion's property is
// set by, a page at a time, and the automations' of a conversion made before
// they were converted with it. A page that fails keeps the others from
// nothing; the conversion's turn comes again for it.
func (p *pocketBaseYgoPersistence) convertButtons(ctx context.Context, conversion storedDatabasePropertyConversion, state int) error {
	left := state == conversionButtonsLeft
	if left {
		if err := runGuardedTransaction(p.app, "automation steps left behind", func(txApp core.App) error {
			steps, err := stepConversionOf(txApp, conversion, true)
			if err != nil || steps == nil {
				return err
			}
			return steps.convertAutomationSteps(txApp)
		}); err != nil {
			return err
		}
		if err := p.nameOptionsLeft(ctx, conversion); err != nil {
			return err
		}
	}
	buttons, err := loadStepButtons(p.app, conversion.WorkspaceID, conversion.PropertyID, "")
	if err != nil {
		return err
	}
	pages, failed := []string{}, []error{}
	for _, button := range buttons {
		if len(pages) == 0 || pages[len(pages)-1] != button.PageID {
			pages = append(pages, button.PageID)
		}
	}
	for _, pageID := range pages {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := p.convertPageButtons(ctx, conversion, pageID, left); err != nil {
			failed = append(failed, fmt.Errorf("page %s: %w", pageID, err))
		}
	}
	if err := errors.Join(failed...); err != nil {
		return err
	}
	return setConversionButtons(p.app, conversion.ID, conversionButtonsDone)
}

// convertPageButtons is one page's turn.
func (p *pocketBaseYgoPersistence) convertPageButtons(ctx context.Context, conversion storedDatabasePropertyConversion, pageID string, left bool) error {
	if operations, _, err := pageButtonsConverted(p.app, conversion, pageID, left); err != nil || len(operations) == 0 {
		return err
	}
	converted := []convertedPropertyValue{}
	// Read again as the page stands: a button someone changed meanwhile is
	// theirs.
	return p.changeWithType(ctx, conversion, "property-conversion-buttons:"+conversion.ID+":"+pageID, pageID, func(txApp core.App) ([]graphOperation, error) {
		operations, values, err := pageButtonsConverted(txApp, conversion, pageID, left)
		converted = values
		return operations, err
	}, func(txApp core.App) error { return stepConversion{}.keep(txApp, converted) })
}

// changeWithType changes a page for a conversion, as no one's edit.
func (p *pocketBaseYgoPersistence) changeWithType(
	ctx context.Context, conversion storedDatabasePropertyConversion, mutationID, pageID string,
	changes func(core.App) ([]graphOperation, error), after func(core.App) error,
) error {
	workspace, err := p.app.FindRecordById(workspacesCollection, conversion.WorkspaceID)
	if err != nil {
		return err
	}
	_, err = p.applyContentGraphMutationContext(ctx, conversion.ActorID, pageID, graphMutationInput{MutationID: mutationID}, contentGraphMutationHooks{
		AllowTrashedPage: true, BesideHeldDatabase: true,
		KeepsEditTime: true, PreserveRowEditStamps: true, LeafenOwn: true,
		SuppressNotifications: true, SuppressAutomationEvents: true, SkipRelationPairSync: true, StepsKeepGraph: true,
		Authorize: systemPageBodyWrite(systemJobSubjectFor(workspace), pageID),
		Prepare: func(txApp core.App, _ pageAuthorization, _ *crdt.Doc) (contentGraphMutationPreparation, error) {
			operations, err := changes(txApp)
			return contentGraphMutationPreparation{Operations: operations}, err
		},
		AfterApply: func(txApp core.App, _ pageAuthorization, _ *crdt.Doc) error { return after(txApp) },
	})
	return err
}

// pageButtonsConverted are the changes of a page's buttons, and what to keep
// of them.
func pageButtonsConverted(app core.App, conversion storedDatabasePropertyConversion, pageID string, left bool) ([]graphOperation, []convertedPropertyValue, error) {
	steps, err := stepConversionOf(app, conversion, left)
	if err != nil || steps == nil {
		return nil, nil, err
	}
	return steps.pageButtons(app, pageID)
}

func (steps stepConversion) pageButtons(app core.App, pageID string) ([]graphOperation, []convertedPropertyValue, error) {
	conversion := steps.history.conversion
	buttons, err := loadStepButtons(app, conversion.WorkspaceID, conversion.PropertyID, pageID)
	if err != nil {
		return nil, nil, err
	}
	operations, kept := []graphOperation{}, []convertedPropertyValue{}
	for _, button := range buttons {
		content, converted, err := steps.convert(app, button.Content, button.carrier())
		if err != nil {
			return nil, nil, err
		}
		if len(converted) == 0 {
			continue
		}
		kept = append(kept, converted...)
		if button.OnDatabase {
			operations = append(operations, graphOperation{Kind: graphOperationKindUpsertProperty, Property: &graphProperty{
				ID: button.ID, DataSourceID: button.SourceID, Type: graphValueTypeButton, Name: button.Name, Position: button.Position, Config: json.RawMessage(content),
			}})
			continue
		}
		block := &graphBlock{ID: button.ID, Position: button.Position, Type: graphBlockTypeButton, Content: json.RawMessage(content)}
		if button.ParentID.String != "" {
			block.ParentID = &button.ParentID.String
		}
		operations = append(operations, graphOperation{Kind: graphOperationKindUpsertBlock, Block: block})
	}
	return operations, kept, nil
}

func setConversionButtons(app core.App, id string, state int) error {
	_, err := app.DB().NewQuery(`UPDATE {{leafen_database_property_conversions}} SET [[buttons]]={:state} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"state": state, "id": id}).Execute()
	return err
}

// stepsAsTypesNow is a button's steps as they are run: the values they set by
// the types the properties have now, though the button's page hasn't had its
// turn, or its steps were written over after it by a screen that read them
// before. Steps that set no property whose type changed are given as they are.
func stepsAsTypesNow(app core.App, raw json.RawMessage, buttonID string) (json.RawMessage, error) {
	if len(raw) == 0 {
		return raw, nil
	}
	conversions := []storedDatabasePropertyConversion{}
	if err := app.DB().NewQuery(databasePropertyConversionSelect + ` AS [[conversion]]
		WHERE [[property_id]] IN (SELECT [[atom]] FROM json_tree({:steps}) WHERE [[key]]='propertyId')
			AND [[status]] IN ('pending','completed')
			AND NOT EXISTS (SELECT 1 FROM {{leafen_database_property_conversions}} AS [[later]]
				WHERE [[later]].[[property_id]]=[[conversion]].[[property_id]]
					AND ([[later]].[[created_at]],[[later]].[[id]]) > ([[conversion]].[[created_at]],[[conversion]].[[id]]))`).
		Bind(dbx.Params{"steps": string(raw)}).All(&conversions); err != nil {
		return nil, err
	}
	carrier := stepCarrier{name: stepButton{ID: buttonID}.carrier().name, written: math.MaxInt64}
	if len(conversions) > 0 {
		button := stepButton{}
		if found, err := queryOne(app.DB().NewQuery(stepButtonsSQL(` AND [[id]]={:id}`, "")).Bind(dbx.Params{"id": buttonID}), &button); err != nil {
			return nil, err
		} else if found {
			carrier = button.carrier()
		}
	}
	for _, conversion := range conversions {
		steps, err := stepConversionOf(app, conversion, true)
		if err != nil && !storageFailure(err) || steps == nil && err == nil {
			// What its record can't say is run as it is written.
			continue
		}
		if err != nil {
			return nil, err
		}
		steps.done, steps.turned = nil, conversion.Buttons == conversionButtonsDone
		document, converted, err := steps.convert(app, string(raw), carrier)
		if storageFailure(err) {
			return nil, err
		}
		if len(converted) > 0 {
			raw = json.RawMessage(document)
		}
	}
	return raw, nil
}
