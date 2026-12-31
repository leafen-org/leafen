package app

import (
	"encoding/json"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/bringin"
)

// What came in shut with a page brought in by a link — an automation, a
// button's step that sends outside, another site's screen — stands in the
// page by its ID alone. What it was, its address and all, is in
// leafen_held_things and nowhere else: whatever copies the page's words, a
// duplicate, a template, a version, an export, copies no address, so nothing
// it makes can send or open anything (docs of internal/bringin).

// heldKey names, in a block's content, a step or a row's file, the thing kept
// shut there by its ID: what it was is in leafen_held_things alone.
const heldKey = "held"

type heldThing struct {
	ID, BringIn, WorkspaceID string
	What                     bringin.HeldWhat
	// Value is what was taken out, as it stood: a step whole, or a frame's fields.
	Value json.RawMessage
	// To is where it goes, as a person reads it, whole.
	To []string
	// Digest is of Value without what a copy names anew: its ID and the properties' IDs.
	Digest                string
	Name, PageID, BlockID string
	// Field is where Value goes back as it is opened, "" for one whose place names it by heldKey:
	// "page.icon", "page.cover", "block.image", "row.<property>" … — put back only while it is still empty.
	Field string
	State bringin.HeldState // HeldShut, HeldOpen or HeldBlank
}

// keepHeldThing keeps one, answering what stands in its place: {"held": id}, with the type and ID a step has.
// Kept again by the same ID, as a turn asked for twice does, it is as it was: open if someone opened it meanwhile. A state not given is HeldShut.
func keepHeldThing(app core.App, thing heldThing) (map[string]any, error) {
	if thing.ID == "" || thing.WorkspaceID == "" || thing.Digest == "" {
		return nil, fmt.Errorf("a held thing needs its ID, its workspace and its digest: %q %q", thing.ID, thing.What)
	}
	// An HTML file is found by its bytes alone, and what came with an import by the part it came in: named by either in another way, the file would
	// run and the import have nothing to turn on.
	if thing.Field == heldFieldHTML && !strings.HasPrefix(thing.Digest, heldHTMLDigest("")) {
		thing.Digest = heldHTMLDigest(thing.Digest)
	}
	if thing.BringIn != "" && !strings.Contains(thing.BringIn, ":") {
		thing.BringIn = heldBringIn(thing.BringIn, 1)
	}
	to, err := json.Marshal(append([]string{}, thing.To...))
	if err != nil {
		return nil, err
	}
	if thing.State == "" {
		thing.State = bringin.HeldShut
	}
	if _, err := app.DB().NewQuery(`INSERT INTO {{leafen_held_things}}
			([[id]], [[bring_in]], [[workspace_id]], [[what]], [[digest]], [[value_json]], [[to_json]], [[name]], [[page_id]], [[block_id]], [[field]], [[state]])
		VALUES ({:id}, {:bringIn}, {:workspace}, {:what}, {:digest}, {:value}, {:to}, {:name}, {:page}, {:block}, {:field}, {:state})
		ON CONFLICT ([[id]]) DO NOTHING`).Bind(dbx.Params{
		"id": thing.ID, "bringIn": thing.BringIn, "workspace": thing.WorkspaceID, "what": string(thing.What), "digest": thing.Digest,
		"value": string(thing.Value), "to": string(to), "name": thing.Name, "page": thing.PageID, "block": thing.BlockID, "field": thing.Field, "state": string(thing.State),
	}).Execute(); err != nil {
		return nil, err
	}
	stands := map[string]any{heldKey: thing.ID}
	if thing.What == bringin.HeldSends {
		step := struct {
			ID   string `json:"id"`
			Type string `json:"type"`
		}{}
		if err := json.Unmarshal(thing.Value, &step); err != nil {
			return nil, err
		}
		if step.ID != "" {
			stands["id"] = step.ID
		}
		if step.Type != "" {
			stands["type"] = step.Type
		}
	}
	return stands, nil
}

// heldThingsOf are those named, by the IDs they are named by, of one
// workspace: one of another workspace's is none. A page copied or moved from
// another workspace names its things as it did there, and here they are the
// workspace's own rows (heldStandInID).
func heldThingsOf(app core.App, workspaceID string, ids []string) (map[string]heldThing, error) {
	things := map[string]heldThing{}
	if len(ids) == 0 {
		return things, nil
	}
	asked := make([]string, 0, 2*len(ids))
	for _, id := range ids {
		asked = append(asked, id, heldStandInID(id, workspaceID))
	}
	rows, err := heldThingRows(app, `[[workspace_id]] = {:workspace} AND [[id]] IN (SELECT [[value]] FROM json_each({:ids}))`,
		dbx.Params{"workspace": workspaceID}, asked)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]heldThing, len(rows))
	for _, row := range rows {
		byID[row.ID] = row
	}
	for _, id := range ids {
		if thing, found := byID[id]; found {
			things[id] = thing
		} else if thing, found := byID[heldStandInID(id, workspaceID)]; found {
			things[id] = thing
		}
	}
	return things, nil
}

// heldThingRows are the rows a condition takes, in the order of their IDs;
// ids, where given, is its {:ids}.
func heldThingRows(app core.App, where string, params dbx.Params, ids []string) ([]heldThing, error) {
	if ids != nil {
		named, err := json.Marshal(ids)
		if err != nil {
			return nil, err
		}
		params["ids"] = string(named)
	}
	rows := []struct {
		ID        string `db:"id"`
		BringIn   string `db:"bring_in"`
		Workspace string `db:"workspace_id"`
		What      string `db:"what"`
		Digest    string `db:"digest"`
		ValueJSON string `db:"value_json"`
		ToJSON    string `db:"to_json"`
		Name      string `db:"name"`
		PageID    string `db:"page_id"`
		BlockID   string `db:"block_id"`
		Field     string `db:"field"`
		State     string `db:"state"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[id]], [[bring_in]], [[workspace_id]], [[what]], [[digest]], [[value_json]], [[to_json]], [[name]],
			[[page_id]], [[block_id]], [[field]], [[state]]
		FROM {{leafen_held_things}} WHERE ` + where + ` ORDER BY [[id]]`).Bind(params).All(&rows); err != nil {
		return nil, err
	}
	things := make([]heldThing, 0, len(rows))
	for _, row := range rows {
		thing := heldThing{
			ID: row.ID, BringIn: row.BringIn, WorkspaceID: row.Workspace, What: bringin.HeldWhat(row.What), Value: json.RawMessage(row.ValueJSON),
			Digest: row.Digest, Name: row.Name, PageID: row.PageID, BlockID: row.BlockID,
			Field: row.Field, State: bringin.HeldState(row.State),
		}
		if err := json.Unmarshal([]byte(row.ToJSON), &thing.To); err != nil {
			return nil, err
		}
		things = append(things, thing)
	}
	return things, nil
}
