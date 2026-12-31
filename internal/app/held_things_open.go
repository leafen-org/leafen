package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
)

// Opening what came in shut, and shutting it again. It is one word of its row
// (leafen_held_things.state), so it is opened for everyone, with every copy of
// it the workspace has, and shut again the same way. Nothing else writes that
// word: a file says nothing of it, and what is copied to another workspace
// begins shut (held_things_copy.go).
//
// Who may change what has it may open it, not only who brought it in, who may
// be gone. A copy opened by someone who may not change what it was copied from
// opens itself alone.
//
// What stood in a field that names no thing by its ID, an icon or a cover, is
// put back there as it opens, where the field is still empty
// (held_things_fields.go), and an automation is turned on.

// errHeldNotTheirs is a thing whoever asks may not open or shut.
var errHeldNotTheirs = errors.New(errorCodeBringInNotAllowed)

// openHeldPlaces opens things where a page has them. One that has nowhere to
// send yet, or isn't there any more, stays as it is.
func openHeldPlaces(ctx context.Context, reader *heldReader, places []heldPlace) error {
	workspaces := map[string]bool{}
	var failed error
	for _, place := range places {
		if place.Thing.State != bringin.HeldShut {
			continue
		}
		if err := openHeldPlace(ctx, reader, place); err != nil {
			failed = errors.Join(failed, err)
			continue
		}
		workspaces[place.Thing.WorkspaceID] = true
	}
	for workspaceID := range workspaces {
		announceHeldThings(reader.app, workspaceID)
	}
	return failed
}

func openHeldPlace(ctx context.Context, reader *heldReader, place heldPlace) error {
	thing := place.Thing
	if thing.What == bringin.HeldAutomation {
		return openHeldAutomation(ctx, reader, place)
	}
	if thing.Field == heldFieldHTML {
		if err := keepHeldCopy(reader.app, thing); err != nil { // Its first word in this workspace, for one that came in to another.
			return err
		}
	}
	if heldOfField(thing) {
		// Put back first, or one that couldn't be would be told open, with nothing in its place and nothing to press.
		return turnHeldFields(ctx, reader, thing, true, false)
	}
	family, err := reader.family(thing)
	if err != nil {
		return err
	}
	return setHeldState(reader.app, thing.WorkspaceID, family, bringin.HeldShut, bringin.HeldOpen, reader.personID)
}

// family is the ID of the thing opened and shut with one: what it was copied
// from, where whoever does it may change that too, else itself alone.
func (reader *heldReader) family(thing heldThing) (string, error) {
	original := heldOriginalID(thing.ID)
	if original == thing.ID {
		return original, nil
	}
	rows, err := heldThingRows(reader.app, `[[workspace_id]] = {:workspace} AND [[id]] = {:id}`,
		dbx.Params{"workspace": thing.WorkspaceID, "id": original}, nil)
	if err != nil {
		return "", err
	}
	if len(rows) == 0 {
		return original, nil // Copied from elsewhere: every copy here is this workspace's.
	}
	home, err := heldHome(reader.app, rows[0])
	if err != nil {
		return "", err
	}
	changes, err := reader.changes(home)
	if err != nil || !changes {
		return thing.ID, err
	}
	return original, nil
}

// heldHome is what has a thing where it came in: a block's page, or the
// database of a property or an automation.
func heldHome(app core.App, thing heldThing) (heldPlace, error) {
	home := heldPlace{Named: thing.ID, Thing: thing, PageID: thing.PageID, At: heldAtBlock, AtID: thing.BlockID}
	if thing.BlockID == "" {
		return home, nil
	}
	of := struct {
		At     string `db:"at"`
		Source string `db:"source"`
	}{}
	found, err := queryOne(app.DB().NewQuery(`
		SELECT 'property' AS [[at]], [[data_source_id]] AS [[source]] FROM {{leafen_database_properties}} WHERE [[id]] = {:id}
		UNION ALL SELECT 'automation', [[database_id]] FROM {{leafen_database_automation_definitions}} WHERE [[id]] = {:id}
		UNION ALL SELECT 'template', [[data_source_id]] FROM {{leafen_database_templates}} WHERE [[id]] = {:id} LIMIT 1
	`).Bind(dbx.Params{"id": thing.BlockID}), &of)
	if err == nil && found {
		home.At, home.DataSourceID = of.At, of.Source
	}
	return home, err
}

// setHeldState turns a thing and its copies in a workspace — in every one, ""
// — from one state to another.
func setHeldState(app core.App, workspaceID, id string, from, to bringin.HeldState, personID string) error {
	opened := time.Now().UnixMilli()
	if to != bringin.HeldOpen {
		personID, opened = "", 0
	}
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_held_things}} SET [[state]] = {:to}, [[opened_by]] = {:person}, [[opened_at]] = {:at}
		WHERE [[state]] = {:from} AND ([[workspace_id]] = {:workspace} OR {:workspace} = '')
			AND ([[id]] = {:id} OR [[id]] > {:id} || '~' AND [[id]] < {:id} || '~~')
	`).Bind(dbx.Params{"to": string(to), "from": string(from), "person": personID, "at": opened, "workspace": workspaceID, "id": id}).Execute()
	return err
}

// setHeldStateOf is setHeldState of one thing without its copies.
func setHeldStateOf(app core.App, id string, from, to bringin.HeldState, personID string) error {
	opened := time.Now().UnixMilli()
	if to != bringin.HeldOpen {
		personID, opened = "", 0
	}
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_held_things}} SET [[state]] = {:to}, [[opened_by]] = {:person}, [[opened_at]] = {:at} WHERE [[id]] = {:id} AND [[state]] = {:from}
	`).Bind(dbx.Params{"to": string(to), "from": string(from), "person": personID, "at": opened, "id": id}).Execute()
	return err
}

// openHeldAutomation opens the steps an automation sends by and turns it on,
// as whoever opens it, whom it then runs as.
func openHeldAutomation(ctx context.Context, reader *heldReader, place heldPlace) error {
	app, thing := reader.app, place.Thing
	if thing.Field != "" {
		if err := putHeldFieldBack(ctx, app, personAccessSubject(reader.personID), thing); err != nil {
			return err
		}
		return setHeldState(app, thing.WorkspaceID, thing.ID, bringin.HeldShut, bringin.HeldOpen, reader.personID)
	}
	row := struct {
		Steps    string `db:"action_json"`
		Revision int    `db:"revision"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[action_json]], [[revision]] FROM {{leafen_database_automation_definitions}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": thing.BlockID}).One(&row); err != nil {
		return err
	}
	_, waiting, err := stepsToRun(app, thing.WorkspaceID, json.RawMessage(row.Steps))
	if err != nil {
		return err
	}
	for _, step := range waiting {
		family, err := reader.family(step)
		if err != nil {
			return err
		}
		if err := setHeldState(app, thing.WorkspaceID, family, bringin.HeldShut, bringin.HeldOpen, reader.personID); err != nil {
			return err
		}
	}
	if _, err := setDatabaseAutomationDefinitionState(app, reader.personID, place.PageID, place.DataSourceID, thing.BlockID, "enabled",
		databaseAutomationMutationInput{MutationID: automationStableID("held", thing.ID, time.Now().UTC().Format(time.RFC3339Nano)), ExpectedRevision: row.Revision, Enabled: true}); err != nil {
		return err
	}
	return setHeldState(app, thing.WorkspaceID, thing.ID, bringin.HeldShut, bringin.HeldOpen, reader.personID)
}

// announceHeldThings tells the screens of a workspace's open pages that
// something of it was opened or shut: each that shows one asks for its page's
// again.
func announceHeldThings(app core.App, workspaceID string) {
	authorization, ok := app.Store().Get(ygoRoomAuthorizationStoreKey).(*ygoRoomAuthorization)
	if !ok {
		return
	}
	for _, room := range authorization.openRoomsOf(workspaceID) {
		announceRoomStateAfterCommit(app, room, "leafenHeld", map[string]any{"revision": nextGraphReaderRevision()})
	}
}

// fillPagesHeldThings fills what the window after an import asks of the
// pages' parts.
func fillPagesHeldThings(app core.App) {
	pagesBringIn.Held = func(ctx context.Context, by account.Identity, id string, brought bringin.Brought) ([]bringin.Held, error) {
		reader := newHeldReader(app, by.UserID)
		places, err := broughtHeldPlaces(app, id, brought.N)
		if err != nil {
			return nil, err
		}
		return reader.window(places)
	}
	heldOfRevoked[bringin.KindPage], heldOfRevoked[bringin.KindWorkspace] = pagesHeldOfRevoked, pagesHeldOfRevoked
	pagesBringIn.Open = func(ctx context.Context, by account.Identity, id string, brought bringin.Brought, held []string) error {
		reader := newHeldReader(app, by.UserID)
		places, err := reader.chosen(id, brought.N, held)
		if err != nil {
			return err
		}
		return openHeldPlaces(ctx, reader, places)
	}
	pagesBringIn.Close = func(ctx context.Context, by account.Identity, id string, brought bringin.Brought, held []string) error {
		reader := newHeldReader(app, by.UserID)
		administers, err := isAdministrator(app, by.UserID)
		if err != nil {
			return err
		}
		places, err := chosenHeldPlaces(app, id, brought.N, held)
		if !administers && err == nil {
			places, err = reader.chosen(id, brought.N, held)
		}
		if err != nil {
			return err
		}
		return shutHeldPlaces(ctx, reader, places, administers)
	}
}

// pagesHeldOfRevoked are the lines of a part Leafen's list revoked, whoever may
// see them (revokedPartHeld). One is on while any copy of it is: a button copied
// to another workspace is turned on there by itself, and runs on once the page
// it came in is deleted. Automations aren't copied, so theirs is what they are.
func pagesHeldOfRevoked(app core.App, id string, part int) ([]bringin.Held, error) {
	places, err := broughtHeldPlaces(app, id, part)
	if err != nil {
		return nil, err
	}
	rows, err := heldThingRows(app, `[[bring_in]] = {:bringIn}`, dbx.Params{"bringIn": heldBringIn(id, part)}, nil)
	if err != nil {
		return nil, err
	}
	on, automations := map[string]bool{}, map[string]bool{}
	for _, row := range rows {
		if row.State == bringin.HeldOpen {
			on[heldOriginalID(row.ID)] = true
		}
		if row.What == bringin.HeldAutomation {
			automations[row.BlockID] = true
		}
	}
	for at, place := range places {
		if on[heldOriginalID(place.Thing.ID)] && !automations[place.Thing.BlockID] {
			places[at].Thing.State = bringin.HeldOpen
		}
	}
	reader := newHeldReader(app, "")
	reader.all = true
	return reader.window(places)
}

// chosen are those of a part someone chose, all of them theirs to change.
func (reader *heldReader) chosen(id string, part int, held []string) ([]heldPlace, error) {
	places, err := chosenHeldPlaces(reader.app, id, part, held)
	if err != nil {
		return nil, err
	}
	// A line of many is of those they are told of.
	if places, err = reader.shown(places); err != nil {
		return nil, err
	}
	for _, place := range places {
		if changes, err := reader.changes(place); err != nil {
			return nil, err
		} else if !changes {
			return nil, &bringin.Refusal{Code: errorCodeBringInNotAllowed, Why: meant.HeldNotTheirs}
		}
	}
	return places, nil
}

// broughtHeldPlaces are the things a part came with where they stand now, in
// the workspace their page is in now. Its copies aren't among them: they open
// and shut with it.
func broughtHeldPlaces(app core.App, id string, part int) ([]heldPlace, error) {
	rows, err := heldThingRows(app, `[[bring_in]] = {:bringIn} AND instr([[id]], '~') = 0`, dbx.Params{"bringIn": heldBringIn(id, part)}, nil)
	if err != nil {
		return nil, err
	}
	type standing struct {
		workspaceID string
		on          []heldPlace
	}
	stand := map[string]standing{}
	places := []heldPlace{}
	for _, thing := range rows {
		page, read := stand[thing.PageID]
		if !read {
			page.workspaceID = thing.WorkspaceID
			if _, err := queryRow(app.DB().NewQuery(`SELECT [[workspace]] FROM {{leafen_pages}} WHERE [[id]] = {:id}`).
				Bind(dbx.Params{"id": thing.PageID}), &page.workspaceID); err != nil {
				return nil, err
			}
			if page.on, err = pageHeldPlaces(app, page.workspaceID, thing.PageID); err != nil {
				return nil, err
			}
			stand[thing.PageID] = page
		}
		here := thing.ID
		if page.workspaceID != thing.WorkspaceID {
			here = heldStandInID(thing.ID, page.workspaceID) // Its page was moved there.
		}
		on := page.on
		at := slices.IndexFunc(on, func(place heldPlace) bool { return place.Thing.ID == here })
		if at < 0 {
			gone := heldPlace{Named: thing.ID, Thing: thing, PageID: thing.PageID, At: heldAtBlock, AtID: thing.BlockID, Name: thing.Name}
			gone.Thing.State = bringin.HeldGone
			places = append(places, gone)
			continue
		}
		places = append(places, on[at])
	}
	return places, nil
}

// shutHeldPlaces shuts things again, with every copy of them: those in the
// workspace, and, as an administrator of the server asks, wherever they were
// copied to.
func shutHeldPlaces(ctx context.Context, reader *heldReader, places []heldPlace, everywhere bool) error {
	app := reader.app
	workspaces := map[string]bool{}
	for _, place := range places {
		thing := place.Thing
		// What is taken back everywhere is taken out of pages who does it may not read, by the server.
		by := pageAccessSubject(personAccessSubject(reader.personID))
		if everywhere {
			var err error
			if by, err = heldTakenBackBy(app, thing); err != nil {
				return err
			}
		}
		if thing.What == bringin.HeldAutomation && thing.State == bringin.HeldOpen {
			if err := shutHeldAutomation(ctx, app, by, thing); err != nil {
				return err
			}
		}
		if heldOfField(thing) {
			if err := turnHeldFields(ctx, reader, thing, false, everywhere); err != nil {
				return err
			}
		}
		copied, workspaceID := `[[id]] = {:id} OR [[id]] > {:id} || '~' AND [[id]] < {:id} || '~~'`, thing.WorkspaceID
		if everywhere {
			workspaceID = ""
		}
		rows, err := heldThingRows(app, copied, dbx.Params{"id": heldOriginalID(thing.ID)}, nil)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if everywhere || row.WorkspaceID == thing.WorkspaceID {
				workspaces[row.WorkspaceID] = true
			}
		}
		shut := []heldThing{thing}
		if heldOfField(thing) {
			shut = nil // Each is told off as it was taken out.
		}
		if thing.What == bringin.HeldAutomation {
			// With the steps opened with it: turned on again by its own switch,
			// it would send with nobody asked.
			steps, err := heldThingRows(app, `[[bring_in]] = {:bringIn} AND [[block_id]] = {:automation} AND [[what]] = 'sends'`,
				dbx.Params{"bringIn": thing.BringIn, "automation": thing.BlockID}, nil)
			if err != nil {
				return err
			}
			shut = append(shut, steps...)
		}
		for _, each := range shut {
			if err := setHeldState(app, workspaceID, heldOriginalID(each.ID), bringin.HeldOpen, bringin.HeldShut, ""); err != nil {
				return err
			}
		}
	}
	for workspaceID := range workspaces {
		announceHeldThings(app, workspaceID)
	}
	return nil
}

// heldTakenBackBy is who takes a thing back out of pages an administrator may
// not read: the server.
func heldTakenBackBy(app core.App, thing heldThing) (pageAccessSubject, error) {
	workspace, err := app.FindRecordById(workspacesCollection, thing.WorkspaceID)
	if err != nil {
		return nil, err
	}
	system := systemJobSubjectFor(workspace)
	system.inTrash = true
	return system, nil
}

func heldThingsError(event *core.RequestEvent, err error) error {
	switch {
	case errors.Is(err, errHeldNotTheirs):
		return apiError(event, http.StatusForbidden, errorCodeBringInNotAllowed, "Someone who can edit this page can turn it on.")
	case isPermissionDenied(err):
		return apiError(event, http.StatusNotFound, errorCodePageNotFound, "Page not found.")
	}
	return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeBringInFailed, "Couldn't do that. Try again.", "held_things", "held", errorCodeBringInFailed, err)
}
