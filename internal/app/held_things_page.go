package app

import (
	"cmp"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
)

// What of a page came in shut, as its screen asks for it (held_things_read.go):
// where each thing stands, where it goes, and, of an open one, what it was. A
// screen pressing one asks here to have it opened too, naming the page it was
// pressed on, as whoever may change that page may open what stands on it —
// where it was copied or moved to as well, and once whoever brought it in is
// gone (held_things_open.go).

// heldPlace is a held thing where a page has it.
type heldPlace struct {
	// Named is the ID the page names it by.
	Named  string
	Thing  heldThing
	PageID string
	// At is what of the page has it: a block, a property, an automation or a template.
	At, AtID, Name, DataSourceID string
	// Steps are the held steps of an automation, whose line says what they send.
	Steps []heldThing
}

const (
	heldAtBlock      = "block"
	heldAtProperty   = "property"
	heldAtAutomation = "automation"
	heldAtTemplate   = "template"
	heldAtPage       = "page"
)

// heldFieldHTML is the field of an HTML file, which is shut by its bytes.
const heldFieldHTML = "html"

// heldFieldRow begins the field of a row's file, before its property's ID.
const heldFieldRow = "row."

// pageHeldPlaces are the held things a page has, in the order they stand in
// what has them, each where it stands first.
func pageHeldPlaces(app core.App, workspaceID, pageID string) ([]heldPlace, error) {
	holders := []struct {
		At     string `db:"at"`
		ID     string `db:"id"`
		Name   string `db:"name"`
		Source string `db:"source"`
		Value  string `db:"value"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT 'block' AS [[at]], [[id]], COALESCE(json_extract([[content]], '$.label'), '') AS [[name]], '' AS [[source]], [[content]] AS [[value]], [[position]] AS [[place]]
			FROM {{leafen_blocks}} WHERE [[page_id]] = {:page} AND instr([[content]], '"held"') > 0
		UNION ALL SELECT 'property', [[id]], [[name]], [[data_source_id]], [[config]], [[position]]
			FROM {{leafen_database_properties}} WHERE [[page_id]] = {:page} AND [[type]] = 'button' AND instr([[config]], '"held"') > 0
		UNION ALL SELECT 'automation', [[id]], [[name]], [[database_id]], [[action_json]], ''
			FROM {{leafen_database_automation_definitions}} WHERE [[page_id]] = {:page} AND [[status]] <> 'deleted' AND instr([[action_json]], '"held"') > 0
		ORDER BY [[at]], [[place]], [[id]]
	`).Bind(dbx.Params{"page": pageID}).All(&holders); err != nil {
		return nil, err
	}
	named := map[string]struct{}{}
	values := make([]any, len(holders))
	for index, holder := range holders {
		if json.Unmarshal([]byte(holder.Value), &values[index]) == nil {
			heldIDsIn(values[index], named)
		}
	}
	ids := make([]string, 0, len(named))
	for id := range named {
		ids = append(ids, id)
	}
	things, err := heldThingsOf(app, workspaceID, ids)
	if err != nil {
		return nil, err
	}
	places, stood := []heldPlace{}, map[string]bool{}
	for index, holder := range holders {
		names := heldIDsInOrder(values[index])
		for _, id := range names {
			if stood[id] {
				continue
			}
			stood[id] = true
			thing, found := things[id]
			if !found {
				thing = heldThing{ID: id, WorkspaceID: workspaceID, What: bringin.HeldFrame, State: bringin.HeldGone}
				if holder.At != heldAtBlock {
					thing.What = bringin.HeldSends
				}
			}
			places = append(places, heldPlace{Named: id, Thing: thing, PageID: pageID, At: holder.At, AtID: holder.ID,
				Name: cmp.Or(holder.Name, thing.Name), DataSourceID: holder.Source})
		}
	}
	more, err := pageHeldRows(app, workspaceID, pageID)
	return append(places, more...), err
}

// heldIDsInOrder are the IDs a value names, in the order it is written.
func heldIDsInOrder(value any) []string {
	ids := []string{}
	var walk func(any)
	walk = func(value any) {
		switch typed := value.(type) {
		case []any:
			for _, item := range typed {
				walk(item)
			}
		case map[string]any:
			if id := heldIDIn(typed); id != "" && !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
			for _, key := range slices.Sorted(maps.Keys(typed)) {
				if key != heldKey {
					walk(typed[key])
				}
			}
		}
	}
	walk(value)
	return ids
}

// pageHeldRows are those no place of a page names: an automation as it was,
// what was put away of a field, and the HTML files the page shows.
func pageHeldRows(app core.App, workspaceID, pageID string) ([]heldPlace, error) {
	rows, err := heldThingRows(app, `[[workspace_id]] = {:workspace} AND [[page_id]] = {:page} AND [[field]] != {:html}
		AND ([[field]] != '' OR [[what]] = 'automation')`, dbx.Params{"workspace": workspaceID, "page": pageID, "html": heldFieldHTML}, nil)
	if err != nil {
		return nil, err
	}
	places := []heldPlace{}
	for _, thing := range rows {
		place := heldPlace{Named: thing.ID, Thing: thing, PageID: pageID, At: heldAtPage, AtID: thing.BlockID, Name: thing.Name}
		if thing.What == bringin.HeldAutomation {
			if place, err = heldAutomationPlace(app, place); err != nil {
				return nil, err
			}
		}
		places = append(places, place)
	}
	html, err := pageHeldHTML(app, workspaceID, pageID)
	return append(places, html...), err
}

// heldAutomationPlace is an automation, or a template's repeat, as it stands
// now: on is on, whoever turned it on.
func heldAutomationPlace(app core.App, place heldPlace) (heldPlace, error) {
	if place.Thing.Field != "" {
		template := struct {
			Name   string `db:"name"`
			Source string `db:"data_source_id"`
			Repeat string `db:"repeat_json"`
		}{}
		found, err := queryOne(app.DB().NewQuery(`SELECT [[template]].[[name]], [[template]].[[data_source_id]], COALESCE([[state]].[[repeat_json]], '') AS [[repeat_json]]
			FROM {{leafen_database_templates}} [[template]] LEFT JOIN {{leafen_database_toolbar_template_state}} [[state]] ON [[state]].[[template_id]] = [[template]].[[id]]
			WHERE [[template]].[[id]] = {:id} AND COALESCE([[state]].[[deleted_at]], '') = ''`).Bind(dbx.Params{"id": place.Thing.BlockID}), &template)
		if err != nil {
			return place, err
		}
		place.At, place.DataSourceID, place.Name = heldAtTemplate, template.Source, cmp.Or(template.Name, place.Name)
		if !found {
			place.Thing.State = bringin.HeldGone
		} else if template.Repeat != "" {
			place.Thing.State = bringin.HeldOpen
		}
		return place, nil
	}
	automation := struct {
		Name   string `db:"name"`
		Source string `db:"database_id"`
		Status string `db:"status"`
		Page   string `db:"page_id"`
		Steps  string `db:"action_json"`
	}{}
	found, err := queryOne(app.DB().NewQuery(`SELECT [[name]], [[database_id]], [[status]], [[page_id]], [[action_json]] FROM {{leafen_database_automation_definitions}}
		WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": place.Thing.BlockID}), &automation)
	if err != nil {
		return place, err
	}
	place.At, place.DataSourceID, place.Name = heldAtAutomation, automation.Source, cmp.Or(automation.Name, place.Name)
	switch {
	case !found || automation.Status == databaseAutomationStatusDeleted || automation.Page != place.PageID:
		place.Thing.State = bringin.HeldGone
	case automation.Status != databaseAutomationStatusDisabled:
		place.Thing.State = bringin.HeldOpen
	default:
		place.Thing.State = bringin.HeldShut
		_, waiting, err := stepsToRun(app, place.Thing.WorkspaceID, json.RawMessage(automation.Steps))
		if err != nil {
			return place, err
		}
		place.Steps = waiting
		if slices.ContainsFunc(waiting, func(thing heldThing) bool { return thing.State != bringin.HeldShut }) {
			place.Thing.State = bringin.HeldBlank
		}
	}
	return place, nil
}

// heldThingWire is a thing of a page as its screen is told it.
func (reader *heldReader) wire(place heldPlace) (heldOnPage, error) {
	changes, err := reader.changes(place)
	if err != nil {
		return heldOnPage{}, err
	}
	thing := place.Thing
	bringIn, _, _ := strings.Cut(thing.BringIn, ":")
	told := heldOnPage{Thing: heldTold(place, changes), BringIn: bringIn, BlockID: place.AtID, MayOpen: changes}
	if thing.State == bringin.HeldOpen && (thing.What == bringin.HeldFrame || changes) && thing.What != bringin.HeldAutomation {
		told.Value = thing.Value
	}
	if reader.barred(thing) {
		told.Thing.State, told.Value, told.MayOpen = bringin.HeldBarred, nil, false
	}
	return told, nil
}

// heldTold is a thing where it stands, as someone who may change it (whole)
// or may only read it is told it.
func heldTold(place heldPlace, whole bool) bringin.Held {
	thing := place.Thing
	told := bringin.Held{ID: place.Named, What: thing.What, State: thing.State, Name: place.Name, At: pagesPagePath(place.PageID), Same: 1,
		To: append([]string{}, thing.To...)}
	if !whole {
		if told.To, told.Name = heldSites(thing.To), ""; thing.What != bringin.HeldFrame {
			told.ID = "" // Told of a step by its ID, they could ask for it elsewhere.
		}
		return told
	}
	for _, sends := range append([]heldThing{thing}, place.Steps...) {
		var step any
		if sends.What == bringin.HeldSends && json.Unmarshal(sends.Value, &step) == nil {
			told.Sends = append(told.Sends, heldStepLines(step)...)
		}
	}
	return told
}

// heldStepLines say what a step that came in shut would send, a line each.
func heldStepLines(step any) []meant.Line {
	lines := []meant.Line{}
	walkSendingSteps(step, func(step map[string]any) {
		switch mapString(step, "type") {
		case interactiveAutomationActionSendWebhook:
			lines = append(lines, meant.HeldWebhook)
		case interactiveAutomationActionSendEmail:
			lines = append(lines, meant.HeldEmail(meant.Name(mapString(step, "subject"))))
		case interactiveAutomationActionSendSlack:
			lines = append(lines, meant.HeldSlack(meant.Name(mapString(step, "message"))))
		case interactiveAutomationActionSendNotification:
			lines = append(lines, meant.HeldNotification(meant.Name(mapString(step, "message"))))
		case interactiveAutomationActionRunAppAction:
			lines = append(lines, meant.HeldAppAction(meant.Name(mapString(step, "appAction"))))
		}
	})
	return lines
}

// heldReader is who reads or opens held things of pages.
type heldReader struct {
	app         core.App
	personID    string
	htmlAllowed map[string]bool
	may         map[string]bool
	sight       *settingsSight
	values      *databaseValueSight
	// all is for what Leafen's list revoked: told and turned off whoever may see it.
	all bool
}

func newHeldReader(app core.App, personID string) *heldReader {
	return &heldReader{app: app, personID: personID, may: map[string]bool{}, htmlAllowed: map[string]bool{}, sight: newSettingsSight(app, personID), values: newDatabaseValueSight(app, personID)}
}

// shows is whether they are told of a thing at all: what was put away of a
// row's file is told as the cell is, by its property's access rule.
func (reader *heldReader) shows(place heldPlace) (bool, error) {
	propertyID, cell := strings.CutPrefix(place.Thing.Field, heldFieldRow)
	if !cell || reader.all {
		return true, nil
	}
	return reader.values.shows(place.Thing.PageID, propertyID)
}

// shown are those of a page's things they are told of.
func (reader *heldReader) shown(places []heldPlace) ([]heldPlace, error) {
	told := []heldPlace{}
	for _, place := range places {
		if shows, err := reader.shows(place); err != nil {
			return nil, err
		} else if shows {
			told = append(told, place)
		}
	}
	return told, nil
}

// changes is whether they may change what has a thing, and so open it: a
// page's body, or a database's structure for its buttons, automations and
// templates.
func (reader *heldReader) changes(place heldPlace) (bool, error) {
	if reader.all {
		return true, nil
	}
	key := place.PageID + "\n" + place.DataSourceID + "\n" + place.At
	if may, known := reader.may[key]; known {
		return may, nil
	}
	may, err := reader.sight.changesSteps(stepsPlace{pageID: place.PageID, dataSourceID: place.DataSourceID, automation: place.At == heldAtAutomation})
	if err == nil {
		reader.may[key] = may
	}
	return may, err
}

// barred is whether the organization's settings keep a thing shut whoever
// opened it.
func (reader *heldReader) barred(thing heldThing) bool {
	if thing.Field != heldFieldHTML {
		return false
	}
	allowed, known := reader.htmlAllowed[thing.WorkspaceID]
	if !known {
		organizationID := ""
		// dropped read: fails closed, the frame itself asks again as it is drawn.
		found, err := queryRow(reader.app.DB().NewQuery(`SELECT [[organization]] FROM {{leafen_workspaces}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": thing.WorkspaceID}), &organizationID)
		if err == nil && found {
			allowed, err = heldHTMLAllowed(reader.app, organizationID)
		}
		allowed = allowed && err == nil
		reader.htmlAllowed[thing.WorkspaceID] = allowed
	}
	return !allowed
}

func registerHeldThingRoutes(event *core.ServeEvent) {
	event.Router.Route(pageHeldThingsMethod, apiRoot+pageHeldThingsPath, readPageHeldThings)
	event.Router.Route(pageHeldThingsOpenMethod, apiRoot+pageHeldThingsOpenPath, openPageHeldThings).Bind(requestBodyLimit(bringInMaxBodyBytes))
	event.Router.GET(heldAddressPath+"{heldId}", leadToHeldThing)
	fillPagesHeldThings(event.App)
}

func readPageHeldThings(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	authorization, err := authorizePage(event.App, user.Id, event.Request.PathValue("pageId"), permissionWorkspaceRead)
	if err != nil {
		return heldThingsError(event, err)
	}
	places, err := pageHeldPlaces(event.App, authorization.Workspace.WorkspaceID, authorization.Page.Id)
	if err != nil {
		return heldThingsError(event, err)
	}
	return answerHeldThings(event, user.Id, places)
}

func answerHeldThings(event *core.RequestEvent, personID string, places []heldPlace) error {
	reader, response := newHeldReader(event.App, personID), pageHeldThingsResponse{Things: []heldOnPage{}}
	places, err := reader.shown(places)
	if err != nil {
		return heldThingsError(event, err)
	}
	for _, place := range places {
		told, err := reader.wire(place)
		if err != nil {
			return heldThingsError(event, err)
		}
		response.Things = append(response.Things, told)
	}
	return event.JSON(http.StatusOK, response)
}

// openPageHeldThings opens those of a page a person pressed, for everyone.
func openPageHeldThings(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	input := pageHeldThingsOpenRequest{}
	if err := event.BindBody(&input); err != nil || len(input.IDs) == 0 {
		return apiError(event, http.StatusBadRequest, errorCodeBringInInvalid, refusalMessage("Check what to turn on.", "ids are those of the page's held things"))
	}
	authorization, err := authorizePage(event.App, user.Id, event.Request.PathValue("pageId"), permissionWorkspaceRead)
	if err != nil {
		return heldThingsError(event, err)
	}
	places, err := pageHeldPlaces(event.App, authorization.Workspace.WorkspaceID, authorization.Page.Id)
	if err != nil {
		return heldThingsError(event, err)
	}
	reader := newHeldReader(event.App, user.Id)
	places, err = reader.shown(slices.DeleteFunc(places, func(place heldPlace) bool { return !slices.Contains(input.IDs, place.Named) }))
	if err != nil {
		return heldThingsError(event, err)
	}
	if len(places) == 0 {
		return apiError(event, http.StatusNotFound, errorCodeHeldThingNotFound, "Held thing not found.")
	}
	for _, place := range places {
		if changes, err := reader.changes(place); err != nil {
			return heldThingsError(event, err)
		} else if !changes {
			return heldThingsError(event, errHeldNotTheirs)
		}
	}
	sayHeldOpens(event, places)
	if done, err := askBeforeActing(event); err != nil || done {
		return err
	}
	if err := openHeldPlaces(event.Request.Context(), reader, places); err != nil {
		return heldThingsError(event, err)
	}
	if places, err = pageHeldPlaces(event.App, authorization.Workspace.WorkspaceID, authorization.Page.Id); err != nil {
		return heldThingsError(event, err)
	}
	return answerHeldThings(event, user.Id, slices.DeleteFunc(places, func(place heldPlace) bool { return !slices.Contains(input.IDs, place.Named) }))
}
