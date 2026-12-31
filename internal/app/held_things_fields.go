package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
	"leafen.org/leafen/internal/bringin"
)

// What was put away of a field that can't name a held thing by its ID: a
// page's icon and cover, a callout's icon, the picture of a link's card, a
// row's file, a view's cover, a template's repeat. The field came in empty,
// and what was in it is a set of fields (heldThing.Value), which goes back as
// the thing is opened where the one it is named by is empty still. One that
// someone here gave something else keeps theirs.
//
// heldThing.Field says where: what it is of, the way within that, and last
// the field that must be empty. Of a text it is "text.<field>", and goes to
// each link of the block to the same place; of a row it is "row.<property>",
// and what goes back is the cell's value.

// heldFieldPlace is a field a thing goes back to.
type heldFieldPlace struct {
	// Of is what has it: "page", "source", "block", "text", "view", "row" or "template".
	Of     string
	Within []string
	Last   string
}

func heldFieldPlaceOf(field string) heldFieldPlace {
	parts := strings.Split(field, ".")
	place := heldFieldPlace{Of: parts[0]}
	switch {
	case place.Of == "row":
		place.Within, place.Last = parts[1:], "value"
	case len(parts) > 1:
		place.Within, place.Last = parts[1:len(parts)-1], parts[len(parts)-1]
	}
	return place
}

// errHeldFieldGone is a field whose page, block or row isn't there any more.
var errHeldFieldGone = errors.New(errorCodeBringInNotFound)

// putHeldFieldBack puts what was put away back where it was, if that is
// empty still.
func putHeldFieldBack(ctx context.Context, app core.App, by pageAccessSubject, thing heldThing) error {
	return turnHeldField(ctx, app, by, thing, func(at map[string]any, last string, taken map[string]any) bool {
		if left := heldFilesLeft(taken[last]); !graphValueHoldsNothing(at[last]) && (len(left) == 0 || !graphViewValuesEqual(at[last], left)) {
			return false
		}
		maps.Copy(at, taken)
		return true
	})
}

// takeHeldFieldOut takes it out again, if it is as it was put back.
func takeHeldFieldOut(ctx context.Context, app core.App, by pageAccessSubject, thing heldThing) error {
	place := heldFieldPlaceOf(thing.Field)
	return turnHeldField(ctx, app, by, thing, func(at map[string]any, last string, taken map[string]any) bool {
		if !graphViewValuesEqual(at[last], taken[last]) {
			return false
		}
		for field, was := range taken {
			// Empty, as it came in: a card with no picture named is read again for one.
			if _, words := was.(string); !words {
				delete(at, field)
			} else if at[field] = ""; field != place.Last && strings.HasSuffix(field, "Type") {
				at[field] = graphDataSourceIconNone
			}
		}
		if left := heldFilesLeft(taken[last]); len(left) > 0 {
			at[last] = left
		}
		return true
	})
}

// heldFilesLeft are, of the files a cell had, those that came with the import:
// they stay in it while what stands elsewhere is put away.
func heldFilesLeft(was any) []any {
	files, _ := was.([]any)
	left := []any{}
	for _, file := range files {
		away := false
		bringin.Shut(file, nil, func([]string, string) any { away = true; return "" })
		if !away {
			left = append(left, file)
		}
	}
	return left
}

// turnHeldField hands turn the fields a thing's stands among, and keeps what
// turn makes of them. One gone from its page is left.
func turnHeldField(ctx context.Context, app core.App, by pageAccessSubject, thing heldThing, turn func(at map[string]any, last string, taken map[string]any) bool) error {
	taken := map[string]any{}
	if err := json.Unmarshal(thing.Value, &taken); err != nil {
		return err
	}
	place := heldFieldPlaceOf(thing.Field)
	var err error
	switch place.Of {
	case "page":
		err = turnHeldPageField(app, by, thing.PageID, func(at map[string]any) bool { return turn(at, place.Last, taken) })
	case "template":
		repeat, readErr := heldRepeat(thing.Value)
		if readErr != nil {
			return readErr
		}
		if repeat != nil {
			if taken["repeat"], readErr = heldAsRead(repeat.databaseToolbarTemplateRepeatWire); readErr != nil {
				return readErr
			}
		}
		err = turnHeldTemplateField(app, by, thing, repeat, func(at map[string]any) bool { return turn(at, place.Last, taken) })
	default:
		turning := func(at map[string]any) bool { return turn(at, place.Last, taken) }
		template, readErr := false, error(nil)
		if place.Of == "row" {
			if template, readErr = isDatabaseTemplatePageID(app, thing.PageID); readErr != nil {
				return readErr
			}
		}
		if template {
			err = turnHeldTemplateCell(app, thing.PageID, heldCellProperty(place), turning)
		} else {
			err = turnHeldGraphField(ctx, app, by, thing, place, turning)
		}
	}
	if errors.Is(err, errHeldFieldGone) {
		return nil
	}
	return err
}

// turnHeldPageField changes a page's icon and cover.
func turnHeldPageField(app core.App, by pageAccessSubject, pageID string, turn func(at map[string]any) bool) error {
	return app.RunInTransaction(func(txApp core.App) error {
		page, err := txApp.FindRecordById(pagesCollection, pageID)
		if storageFailure(err) {
			return err
		}
		if err != nil {
			return errHeldFieldGone
		}
		at := map[string]any{"icon": page.GetString("icon"), "iconType": page.GetString("icon_type"), "cover": page.GetString("cover")}
		if at["icon"] == "" {
			delete(at, "iconType")
		}
		if !turn(at) {
			return nil
		}
		icon, iconType, cover := mapString(at, "icon"), mapString(at, "iconType"), mapString(at, "cover")
		if iconType == "" {
			iconType = "none"
		}
		if isDatabaseRowPageRecord(page) {
			container := ""
			if _, err := queryRow(txApp.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_database_rows}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": pageID}), &container); err != nil {
				return err
			}
			if err := updateDatabaseRowPagePresentation(txApp, pageID, page.GetString("workspace"), container, by.actorID(), icon, iconType); err != nil {
				return err
			}
			if cover != page.GetString("cover") {
				if _, err := setRowPageRecordCover(txApp, pageID, page.GetString("workspace"), by.actorID(), cover, nil); err != nil {
					return err
				}
				if err := replaceProductFilePageReferences(txApp, page.GetString("workspace"), pageID, "", "none", cover); err != nil {
					return err
				}
			}
			return announceDatabaseRowPageChange(txApp, pageID)
		}
		// Its name, its place and whether it is in the trash are as they stand: this changes neither.
		input, err := pageMetadataInputKeepingUnsent(txApp, pageID, pageMetadataInput{Icon: &icon, IconType: &iconType, Cover: &cover, KeepLastEdit: true,
			MutationID: "held-field:" + newDiagnosticReference(), BaseCursor: page.GetInt("cursor")}, pageMetadataSentFields{})
		if err != nil {
			return err
		}
		_, status, err := applyPageMetadataTransactionWithLock(txApp, by, pageID, input, automationDigest(input.MutationID), pageLockIgnored)
		if err == nil && status != pageMetadataApplied {
			err = fmt.Errorf("a page's look put away can't be turned now: %v", status)
		}
		return err
	})
}

// heldRepeat is the schedule a thing is of, as it is kept here; nil for one of
// anything else.
func heldRepeat(value json.RawMessage) (*archiveTemplateRepeat, error) {
	was := struct {
		Repeat *archiveTemplateRepeat `json:"repeat"`
	}{}
	if err := json.Unmarshal(value, &was); err != nil || was.Repeat == nil {
		return nil, err
	}
	var err error
	was.Repeat.databaseToolbarTemplateRepeatWire, _, err = normalizedDatabaseTemplateRepeat(was.Repeat.databaseToolbarTemplateRepeatWire)
	return was.Repeat, err
}

// heldAsRead is a value as it is read back from where it is kept.
func heldAsRead(value any) (any, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var read any
	err = json.Unmarshal(encoded, &read)
	return read, err
}

// turnHeldTemplateField changes a template's icon or its repeat, which then
// makes pages as whoever turned it on.
func turnHeldTemplateField(app core.App, by pageAccessSubject, thing heldThing, was *archiveTemplateRepeat, turn func(at map[string]any) bool) error {
	return app.RunInTransaction(func(txApp core.App) error {
		template := struct {
			Icon   string `db:"icon"`
			Repeat string `db:"repeat_json"`
			Page   string `db:"page_id"`
			Source string `db:"data_source_id"`
		}{}
		found, err := queryOne(txApp.DB().NewQuery(`SELECT [[template]].[[icon]], [[template]].[[page_id]], [[template]].[[data_source_id]],
				COALESCE([[state]].[[repeat_json]], '') AS [[repeat_json]]
			FROM {{leafen_database_templates}} [[template]] LEFT JOIN {{leafen_database_toolbar_template_state}} [[state]] ON [[state]].[[template_id]] = [[template]].[[id]]
			WHERE [[template]].[[id]] = {:id}`).Bind(dbx.Params{"id": thing.BlockID}), &template)
		if err != nil {
			return err
		}
		if !found {
			return errHeldFieldGone
		}
		at := map[string]any{"icon": template.Icon}
		if template.Repeat != "" {
			var repeat any
			if json.Unmarshal([]byte(template.Repeat), &repeat) == nil {
				at["repeat"] = repeat
			}
		}
		repeated := at["repeat"] != nil
		if !turn(at) {
			return nil
		}
		now := time.Now().UTC()
		if _, err := txApp.DB().NewQuery(`UPDATE {{leafen_database_templates}} SET [[icon]] = {:icon}, [[updated_at]] = {:now} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"icon": mapString(at, "icon"), "now": now.Format(time.RFC3339Nano), "id": thing.BlockID}).Execute(); err != nil {
			return err
		}
		switch repeats := at["repeat"] != nil; {
		case repeats == repeated:
			return nil
		case !repeats:
			_, err := txApp.DB().NewQuery(`
				UPDATE {{leafen_database_toolbar_template_state}} SET [[authority_revision]] = [[authority_revision]] + 1,
					[[repeat_json]] = '', [[repeat_actor_id]] = '', [[repeat_next_run_at]] = 0, [[repeat_paused_reason]] = ''
				WHERE [[template_id]] = {:id}`).Bind(dbx.Params{"id": thing.BlockID}).Execute()
			return err
		}
		authorization, err := by.authorizeWorkspace(txApp, thing.WorkspaceID, permissionWorkspaceWrite)
		if err != nil {
			return err
		}
		was.MadeBy, was.NextRunAt = by.actorID(), 0
		refused, err := publishWorkspaceArchiveTemplateStatus(txApp, workspaceImportSettingsPlace{
			authorization: authorization, sourceID: template.Source, pageID: template.Page, now: now,
		}, workspaceImportStagedTemplateStatus{ID: thing.BlockID, Repeat: was})
		if err == nil && refused != "" {
			err = fmt.Errorf("a schedule put away can't be turned on: %s", refused)
		}
		return err
	})
}

// turnHeldGraphField changes what a page's graph keeps: a block's content or
// text, a view's settings, a database's look or a row's cell.
func turnHeldGraphField(ctx context.Context, app core.App, by pageAccessSubject, thing heldThing, place heldFieldPlace, turn func(at map[string]any) bool) error {
	ygo, ok := app.Store().Get(ygoPersistenceStoreKey).(*pocketBaseYgoPersistence)
	if !ok || ygo == nil {
		return errors.New(errorCodeBringInFailed)
	}
	pageID := thing.PageID
	if place.Of == "row" {
		// A row's cells are its database's page's.
		if found, err := queryRow(app.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_database_rows}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": thing.PageID}), &pageID); err != nil {
			return err
		} else if !found {
			return errHeldFieldGone
		}
	}
	unchanged := errors.New("held field stays")
	mutationID := "held-field:" + newDiagnosticReference()
	_, err := ygo.applyContentGraphMutationContext(ctx, by.actorID(), pageID, graphMutationInput{MutationID: mutationID}, contentGraphMutationHooks{
		// A card's icon goes back into words that are there, with what is suggested in them.
		ReplaceExistingText: true, KeepSuggestedText: true,
		Authorize: func(txApp core.App) (pageAuthorization, error) {
			return by.authorizePageBody(txApp, pageID, permissionWorkspaceWrite)
		},
		PrepareInput: func(txApp core.App, _ pageAuthorization, doc *crdt.Doc, input graphMutationInput) (graphMutationInput, error) {
			changed, err := heldFieldChange(txApp, doc, thing, place, &input, turn)
			if err == nil && !changed {
				err = unchanged
			}
			return input, err
		},
	})
	if errors.Is(err, unchanged) {
		return nil
	}
	return err
}

// heldFieldChange is the change of a page's graph that turns a thing's field.
func heldFieldChange(
	app core.App, doc *crdt.Doc, thing heldThing, place heldFieldPlace, input *graphMutationInput, turn func(at map[string]any) bool,
) (bool, error) {
	switch place.Of {
	case "block":
		block, err := heldBlockStanding(app, doc, thing.BlockID)
		if err != nil {
			return false, err
		}
		content := map[string]any{}
		if err := json.Unmarshal(block.Content, &content); err != nil {
			return false, err
		}
		at := withinHeldField(content, place.Within)
		if at == nil {
			return false, errHeldFieldGone
		}
		if !turn(at) {
			return false, nil
		}
		if block.Content, err = json.Marshal(content); err != nil {
			return false, err
		}
		input.Operations = []graphOperation{{Kind: graphOperationKindUpsertBlock, Block: block}}
		return true, nil
	case "text":
		taken := map[string]any{}
		if err := json.Unmarshal(thing.Value, &taken); err != nil {
			return false, err
		}
		// A page's words are in a document beside the one of its blocks.
		words, err := loadPageTextDocument(app, thing.PageID)
		if err != nil {
			return false, err
		}
		spans, _ := rowPageBlockTextAsItStands(words, thing.BlockID, false)
		changed := false
		for index, span := range spans {
			if span.Link == "" || span.Link != mapString(taken, "link") {
				continue
			}
			at := map[string]any{"link": span.Link, "iconUrl": span.IconURL, "imageUrl": span.ImageURL}
			if turn(at) {
				spans[index].IconURL, spans[index].ImageURL, changed = mapString(at, "iconUrl"), mapString(at, "imageUrl"), true
			}
		}
		if !changed {
			return false, nil
		}
		// A block's words go with the block, which stays as it stands.
		block, err := heldBlockStanding(app, doc, thing.BlockID)
		if err != nil {
			return false, err
		}
		input.Operations = []graphOperation{{Kind: graphOperationKindUpsertBlock, Block: block}}
		input.TextUpdates = []graphTextUpdate{{BlockID: thing.BlockID, Spans: spans}}
		return true, nil
	case "view":
		view := struct {
			ID        string `db:"id"`
			Source    string `db:"data_source_id"`
			Container string `db:"container_id"`
			Type      string `db:"type"`
			Name      string `db:"name"`
			Position  string `db:"position"`
			Config    string `db:"config"`
		}{}
		found, err := queryOne(app.DB().NewQuery(`SELECT [[id]], [[data_source_id]], [[container_id]], [[type]], [[name]], [[position]], [[config]]
			FROM {{leafen_database_views}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": thing.BlockID}), &view)
		if err != nil || !found {
			return false, cmpErr(err, errHeldFieldGone)
		}
		config := map[string]any{}
		if err := json.Unmarshal([]byte(view.Config), &config); err != nil {
			return false, err
		}
		at := withinHeldField(config, place.Within)
		if at == nil {
			return false, errHeldFieldGone
		}
		if !turn(at) {
			return false, nil
		}
		next, err := json.Marshal(config)
		if err != nil {
			return false, err
		}
		base := graphDatabaseView{ID: view.ID, DataSourceID: view.Source, ContainerID: view.Container, Type: view.Type, Name: view.Name,
			Position: view.Position, Config: json.RawMessage(view.Config)}
		written := base
		written.Config = next
		input.Operations = []graphOperation{{Kind: graphOperationKindUpdateView, ViewUpdate: &graphDatabaseViewUpdate{Base: base, View: written}}}
		return true, nil
	case "source":
		source := struct {
			Icon     string `db:"icon"`
			IconType string `db:"icon_type"`
			Cover    string `db:"cover"`
		}{}
		found, err := queryOne(app.DB().NewQuery(`SELECT [[icon]], [[icon_type]], [[cover]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": thing.BlockID}), &source)
		if err != nil || !found {
			return false, cmpErr(err, errHeldFieldGone)
		}
		at := map[string]any{"icon": source.Icon, "iconType": source.IconType, "cover": source.Cover}
		if !turn(at) {
			return false, nil
		}
		icon, iconType, cover := mapString(at, "icon"), mapString(at, "iconType"), mapString(at, "cover")
		if iconType == "" {
			iconType = "none"
		}
		input.Operations = []graphOperation{{Kind: graphOperationKindUpsertDataSource,
			DataSource: &graphDataSource{ID: thing.BlockID, TitleOmitted: true, Icon: &icon, IconType: &iconType, Cover: &cover}}}
		return true, nil
	case "row":
		propertyID, cell, source, kind := strings.Join(place.Within, "."), "", "", ""
		if found, err := queryRow(app.DB().NewQuery(`SELECT [[data_source_id]], [[type]] FROM {{leafen_database_properties}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": propertyID}), &source, &kind); err != nil || !found {
			return false, cmpErr(err, errHeldFieldGone)
		}
		if _, err := queryRow(app.DB().NewQuery(`SELECT [[value]] FROM {{leafen_database_row_values}} WHERE [[row_id]] = {:row} AND [[property_id]] = {:property}`).
			Bind(dbx.Params{"row": thing.PageID, "property": propertyID}), &cell); err != nil {
			return false, err
		}
		at := map[string]any{}
		if cell != "" {
			var value any
			if err := json.Unmarshal([]byte(cell), &value); err != nil {
				return false, err
			}
			at["value"] = value
		}
		if !turn(at) {
			return false, nil
		}
		value, err := json.Marshal(at["value"])
		if err != nil {
			return false, err
		}
		input.Operations = []graphOperation{{Kind: graphOperationKindUpsertRow, Row: &graphDatabaseRow{ID: thing.PageID, DataSourceID: source, KeepsPlace: true, Existing: true,
			Values: map[string]graphRowValue{propertyID: {Type: kind, Value: value}}}}}
		return true, nil
	}
	return false, errHeldFieldGone
}

// heldBlockStanding is a block of a page as it stands, to be written back with
// a part of it turned.
func heldBlockStanding(app core.App, doc *crdt.Doc, blockID string) (*graphBlock, error) {
	metadata, err := structuralMetadata(doc)
	if err != nil {
		return nil, err
	}
	entry, exists := metadata[blockID]
	if !exists {
		return nil, errHeldFieldGone
	}
	content, err := json.Marshal(entry.Content)
	if err != nil {
		return nil, err
	}
	block := &graphBlock{ID: blockID, Type: entry.Type, Content: content, BaseContent: content}
	if found, err := queryRow(app.DB().NewQuery(`SELECT [[position]] FROM {{leafen_blocks}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": blockID}), &block.Position); err != nil || !found {
		return nil, cmpErr(err, errHeldFieldGone)
	}
	if entry.ParentID != "" {
		block.ParentID = &entry.ParentID
	}
	return block, nil
}

// withinHeldField is the object a way within a value leads to; nil for none.
func withinHeldField(value map[string]any, way []string) map[string]any {
	var at any = value
	for _, step := range way {
		switch typed := at.(type) {
		case map[string]any:
			at = typed[step]
		case []any:
			index, err := strconv.Atoi(step)
			if err != nil || index < 0 || index >= len(typed) {
				return nil
			}
			at = typed[index]
		default:
			return nil
		}
	}
	object, _ := at.(map[string]any)
	return object
}

func cmpErr(err, otherwise error) error {
	if err != nil {
		return err
	}
	return otherwise
}

// shutHeldAutomation turns an automation off, or a template's repeat.
func shutHeldAutomation(ctx context.Context, app core.App, by pageAccessSubject, thing heldThing) error {
	if thing.Field != "" {
		return takeHeldFieldOut(ctx, app, by, thing)
	}
	row := struct {
		Page    string `db:"page_id"`
		Source  string `db:"database_id"`
		Status  string `db:"status"`
		Trigger string `db:"trigger_type"`
		Owner   string `db:"owner"`
	}{}
	return app.RunInTransaction(func(txApp core.App) error {
		found, err := queryOne(txApp.DB().NewQuery(`SELECT [[page_id]], [[database_id]], [[status]], [[trigger_type]], [[owner]]
			FROM {{leafen_database_automation_definitions}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": thing.BlockID}), &row)
		if err != nil || !found || !slices.Contains([]string{databaseAutomationStatusActive, databaseAutomationStatusPaused}, row.Status) {
			return err
		}
		left := 0
		if row.Status == databaseAutomationStatusActive && row.Trigger == databaseAutomationTriggerEvents {
			left = -1
		}
		frontier, err := advanceDatabaseAutomationFrontierOf(txApp, row.Owner, thing.WorkspaceID, row.Page, row.Source, left)
		if err != nil {
			return err
		}
		_, err = txApp.DB().NewQuery(`UPDATE {{leafen_database_automation_definitions}} SET [[status]] = 'disabled', [[next_run_at]] = 0,
			[[revision]] = [[revision]] + 1, [[updated_frontier]] = {:frontier}, [[paused_reason]] = '', [[paused_detail]] = '', [[updated]] = {:now}
			WHERE [[id]] = {:id}`).Bind(dbx.Params{"frontier": frontier, "now": time.Now().UTC().UnixMilli(), "id": thing.BlockID}).Execute()
		return err
	})
}
