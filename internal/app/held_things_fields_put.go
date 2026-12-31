package app

import (
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/bringin"
)

// What is put on a page that stands already — a template's body or its look, a
// synced block's blocks once it is on its own, a callout's icon as its line is made
// a page — is a copy as any other (held_things_fields_copy.go), of blocks whose
// copies only what puts them there knows.

// copyHeldFieldsOfBlocks brings along those of some of a page's blocks and views
// put on another; made is what each became, by its ID.
func copyHeldFieldsOfBlocks(app core.App, actorID, fromID, toID string, made map[string]string) error {
	from, to := "", ""
	if _, err := queryRow(app.DB().NewQuery(`SELECT [[source]].[[workspace]], [[copy]].[[workspace]] FROM {{leafen_pages}} [[source]] JOIN {{leafen_pages}} [[copy]]
		WHERE [[source]].[[id]] = {:from} AND [[copy]].[[id]] = {:to}`).Bind(dbx.Params{"from": fromID, "to": toID}), &from, &to); err != nil || from == "" || len(made) == 0 {
		return err
	}
	things, err := heldThingRows(app, heldFieldsSQL+` AND [[page_id]] = {:page} AND [[block_id]] != ''`, dbx.Params{"workspace": from, "page": fromID}, nil)
	if err != nil {
		return err
	}
	return heldFieldCopies{app: app, reader: newHeldReader(app, actorID), from: from, to: to, made: made}.take(things)
}

// overWritten is whether a page or a cell has something of its own where what is
// put away would go: a template put on a page leaves it that, and so puts nothing
// away there. A job's copy is all of what it was copied from.
func (copies heldFieldCopies) overWritten(copied heldThing) (bool, error) {
	place, was := heldFieldPlaceOf(copied.Field), map[string]any{}
	if copies.jobID != "" || copied.State == bringin.HeldOpen || place.Of != "page" && place.Of != "row" {
		return false, nil
	}
	if err := json.Unmarshal(copied.Value, &was); err != nil {
		return false, err
	}
	if place.Of == "page" {
		icon, cover := "", ""
		_, err := queryRow(copies.app.DB().NewQuery(`SELECT [[icon]], [[cover]] FROM {{leafen_pages}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": copied.PageID}), &icon, &cover)
		return map[string]string{"icon": icon, "cover": cover}[place.Last] != "", err
	}
	cell, err := heldCell(copies.app, copied.PageID, heldCellProperty(place))
	if err != nil || cell == "" {
		return false, err
	}
	var here any
	if err := json.Unmarshal([]byte(cell), &here); err != nil {
		return false, err
	}
	left := heldFilesLeft(was[place.Last])
	return !graphValueHoldsNothing(here) && (len(left) == 0 || !graphViewValuesEqual(here, left)), nil
}

// keepHeldCalloutIcon has a page a callout's line was made into have the icon
// put away of the callout, which stood on another, as it has the one it shows.
func keepHeldCalloutIcon(app core.App, stoodOn, pageID string) error {
	things, err := heldThingRows(app, `[[page_id]] = {:on} AND [[page_id]] != '' AND [[block_id]] = {:block} AND [[what]] = 'frame' AND [[field]] = 'block.icon' AND [[state]] != 'open'`,
		dbx.Params{"on": stoodOn, "block": pageID}, nil)
	if err != nil {
		return err
	}
	for _, thing := range things {
		thing.PageID, thing.BlockID, thing.Field = pageID, "", "page.icon"
		thing.ID = heldCopyID(thing.ID, "field", pageID, "", thing.Field)
		if err := keepHeldCopy(app, thing); err != nil {
			return err
		}
	}
	return nil
}

// templateBodyCopies finds what each block of a template became among the
// blocks a device copied from it (web lib/rowTemplateHere.ts), which come in
// their order under IDs of the device's own. A template changed since has them
// no longer in the same places: those that aren't are left out.
func templateBodyCopies(app core.App, templateID string, copied []graphBlock) (map[string]string, error) {
	held := 0
	if _, err := queryRow(app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_held_things}} WHERE [[page_id]] = {:page} AND [[page_id]] != '' AND [[field]] != '')`).
		Bind(dbx.Params{"page": templateID}), &held); err != nil || held == 0 {
		return nil, err
	}
	standing := []struct {
		ID     string `db:"id"`
		Parent string `db:"parent_id"`
		Type   string `db:"type"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[id]], [[parent_id]], [[type]] FROM {{leafen_blocks}} WHERE [[page_id]] = {:page} ORDER BY [[position]], [[id]]`).
		Bind(dbx.Params{"page": templateID}).All(&standing); err != nil {
		return nil, err
	}
	type line struct{ id, kind string }
	theirs, ours := map[string][]line{}, map[string][]line{}
	for _, block := range standing {
		theirs[block.Parent] = append(theirs[block.Parent], line{block.ID, block.Type})
	}
	for _, block := range copied {
		parent := ""
		if block.ParentID != nil {
			parent = *block.ParentID
		}
		ours[parent] = append(ours[parent], line{block.ID, block.Type})
	}
	made := map[string]string{}
	for level := [][2]string{{"", ""}}; len(level) > 0; level = level[1:] {
		under, copies := theirs[level[0][0]], ours[level[0][1]]
		if !slices.EqualFunc(under, copies, func(one, other line) bool { return one.kind == other.kind }) {
			continue
		}
		for at, block := range under {
			if _, twice := made[block.id]; !twice {
				made[block.id] = copies[at].id
				level = append(level, [2]string{block.id, copies[at].id})
			}
		}
	}
	return made, nil
}
