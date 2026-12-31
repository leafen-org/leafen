package app

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"leafen.org/leafen/internal/bringin"
)

// What a Leafen file another server made has beside its blocks' addresses
// comes to the workspace it goes among the pages of as its last settings do:
// what was put away of a field, which came in empty and which the migration
// reads as nothing — a page's icon and cover, a row's files, a template's
// schedule —, which HTML files came shut, which pages came from outside, and
// the import itself, whose window tells all of it. The workspace the file went
// by way of goes after that, and what is only there goes with it.

// notionBundleBroughtKey remembers the import a migration's things are told in.
const notionBundleBroughtKey = "brought-in"

// broughtShut brings all of it, once everything it stands in is in.
func (mover *notionBundleMover) broughtShut() error {
	if err := mover.names.save(); err != nil {
		return err
	}
	staged, err := heldThingRows(mover.names.app, `[[workspace_id]] = {:workspace} AND [[field]] != ''`,
		dbx.Params{"workspace": mover.names.ids.stagingID}, nil)
	if err != nil {
		return err
	}
	for _, thing := range staged {
		if err := mover.heldField(thing); err != nil {
			return err
		}
	}
	if err := mover.heldInTemplates(); err != nil {
		return err
	}
	pages, err := mover.broughtPages()
	if err != nil {
		return err
	}
	return mover.broughtIn(pages)
}

// heldInTemplates has what came in shut on a template's page stand there: the
// template came in as a row, whose page its blocks were put on and left, and
// takes them anew each time. One opened on the template before is open again.
func (mover *notionBundleMover) heldInTemplates() error {
	app, workspaceID := mover.names.app, mover.authorization.WorkspaceID
	blocks := []struct {
		ID   string `db:"id"`
		Page string `db:"page_id"`
		Held string `db:"held"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[block]].[[id]], [[block]].[[page_id]], json_extract([[block]].[[content]], '$.held') AS [[held]]
		FROM {{leafen_pages}} [[page]] JOIN {{leafen_blocks}} [[block]] ON [[block]].[[page_id]] = [[page]].[[id]]
		WHERE [[page]].[[workspace]] = {:workspace} AND [[page]].[[database_template]] = TRUE
			AND json_type([[block]].[[content]], '$.held') = 'text'`).Bind(dbx.Params{"workspace": workspaceID}).All(&blocks); err != nil {
		return err
	}
	for _, block := range blocks {
		params := dbx.Params{"id": block.Held, "workspace": workspaceID, "page": block.Page, "block": block.ID}
		placed, err := app.DB().NewQuery(`UPDATE {{leafen_held_things}} SET [[page_id]] = {:page}, [[block_id]] = {:block}
			WHERE [[id]] = {:id} AND [[workspace_id]] = {:workspace} AND [[block_id]] != {:block}`).Bind(params).Execute()
		if err != nil {
			return err
		}
		if moved, err := placed.RowsAffected(); err != nil || moved == 0 {
			if err != nil {
				return err
			}
			continue
		}
		const before = `[[page_id]] = {:page} AND [[workspace_id]] = {:workspace} AND [[id]] != {:id}
			AND [[digest]] = (SELECT [[digest]] FROM {{leafen_held_things}} WHERE [[id]] = {:id})
			AND [[field]] = '' AND [[block_id]] NOT IN (SELECT [[id]] FROM {{leafen_blocks}} WHERE [[page_id]] = {:page})`
		for _, statement := range []string{
			`UPDATE {{leafen_held_things}} SET ([[state]], [[opened_by]], [[opened_at]]) = (
				SELECT [[state]], [[opened_by]], [[opened_at]] FROM {{leafen_held_things}} WHERE ` + before + ` AND [[state]] = 'open' LIMIT 1)
				WHERE [[id]] = {:id} AND EXISTS (SELECT 1 FROM {{leafen_held_things}} WHERE ` + before + ` AND [[state]] = 'open')`,
			`DELETE FROM {{leafen_held_things}} WHERE ` + before,
		} {
			if _, err := app.DB().NewQuery(statement).Bind(params).Execute(); err != nil {
				return err
			}
		}
	}
	return nil
}

// heldField keeps here what was put away of a field of the staged workspace,
// where what has the field moved. The same as a run before kept stands as it
// does here, open or shut. Another in its place takes it — but where someone
// opened that one here and the field shows it still, or shows this very value
// from before anything came in shut, it stays.
func (mover *notionBundleMover) heldField(thing heldThing) error {
	app, workspaceID := mover.names.app, mover.authorization.WorkspaceID
	staged := thing
	if err := mover.heldPlaced(&thing); err != nil {
		if errors.Is(err, errHeldFieldGone) {
			return nil
		}
		return err
	}
	thing.WorkspaceID, thing.State = workspaceID, heldShutAgain(staged.State)
	thing.ID = notionBundleHeldID(workspaceID, firstNonempty(thing.BlockID, thing.PageID), thing.Field, staged.Digest)
	stood, err := heldThingRows(app, `[[workspace_id]] = {:workspace} AND [[page_id]] = {:page} AND [[block_id]] = {:block} AND [[field]] = {:field}`,
		dbx.Params{"workspace": workspaceID, "page": thing.PageID, "block": thing.BlockID, "field": thing.Field}, nil)
	if err != nil {
		return err
	}
	for _, before := range stood {
		if before.ID == thing.ID {
			return nil
		}
	}
	for _, before := range append(stood, thing) {
		if before.ID != thing.ID && before.State != bringin.HeldOpen {
			continue
		}
		if shown, err := mover.heldFieldShows(before); err != nil || shown {
			return err
		}
	}
	for _, before := range stood {
		if _, err := app.DB().NewQuery(`DELETE FROM {{leafen_held_things}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": before.ID}).Execute(); err != nil {
			return err
		}
	}
	_, err = keepHeldThing(app, thing)
	return err
}

// heldFieldShows is whether a thing's place has what the thing was: one opened
// is taken to, where that isn't read here.
func (mover *notionBundleMover) heldFieldShows(thing heldThing) (bool, error) {
	place, taken := heldFieldPlaceOf(thing.Field), map[string]any{}
	if err := json.Unmarshal(thing.Value, &taken); err != nil {
		return false, err
	}
	switch place.Of {
	case "page", "source":
		table, id := "leafen_pages", thing.PageID
		if place.Of == "source" {
			table, id = "leafen_data_sources", thing.BlockID
		}
		var icon, cover string
		if _, err := queryRow(mover.names.app.DB().NewQuery(`SELECT [[icon]], [[cover]] FROM {{`+table+`}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": id}), &icon, &cover); err != nil {
			return false, err
		}
		shown := map[string]string{"icon": icon, "cover": cover}[place.Last]
		return shown != "" && shown == mapString(taken, place.Last), nil
	case "row":
		files, err := mover.cellHere(thing.PageID, strings.Join(place.Within, "."))
		return len(files) > 0 && graphViewValuesEqual(files, taken["value"]), err
	}
	return thing.State == bringin.HeldOpen, nil
}

// cellHere are the files a cell has.
func (mover *notionBundleMover) cellHere(rowID, propertyID string) ([]any, error) {
	files := []any{}
	cell, err := heldCell(mover.names.app, rowID, propertyID)
	if err != nil || cell == "" {
		return nil, err
	}
	err = json.Unmarshal([]byte(cell), &files)
	return files, err
}

// heldPlaced names a thing's page, its block and its field as they are here;
// errHeldFieldGone for one of what didn't move.
func (mover *notionBundleMover) heldPlaced(thing *heldThing) (err error) {
	names, app := mover.names, mover.names.app
	pageOf := func(table, id string) (string, error) {
		page := ""
		_, err := queryRow(app.DB().NewQuery(`SELECT [[page_id]] FROM {{`+table+`}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": id}), &page)
		return page, err
	}
	place := heldFieldPlaceOf(thing.Field)
	switch place.Of {
	case "page":
		thing.PageID, err = mover.pageHere(thing.PageID)
	case "row":
		var source string
		propertyID := strings.Join(place.Within, ".")
		if _, err = queryRow(app.DB().NewQuery(`SELECT [[data_source_id]] FROM {{leafen_database_properties}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": propertyID}), &source); err != nil {
			return err
		}
		if propertyID, _, err = names.became("property", propertyID, source); err != nil {
			return err
		}
		if thing.PageID, err = mover.pageHere(thing.PageID); err != nil {
			return err
		}
		if propertyID == "" || thing.PageID == "" {
			return errHeldFieldGone
		}
		thing.Field = heldFieldRow + propertyID
		thing.Value, err = mover.rowFilesHere(thing.PageID, propertyID, thing.Value)
	case "text", "block", heldFieldHTML:
		var shown string
		if shown, err = notionBlockPublicID(app, names.ids.stagingID, thing.BlockID); err != nil {
			break
		}
		var presented map[string]string
		if presented, err = names.ids.shownIDs([]string{shown}); err != nil {
			break
		}
		if thing.BlockID, err = names.moved.mapped(firstNonempty(presented[shown], shown), "block"); err == nil {
			thing.PageID, err = pageOf("leafen_blocks", thing.BlockID)
		}
	case "view":
		var source string
		if _, err = queryRow(app.DB().NewQuery(`SELECT [[data_source_id]] FROM {{leafen_database_views}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": thing.BlockID}), &source); err != nil {
			break
		}
		if thing.BlockID, err = names.view(thing.BlockID, source); err == nil {
			thing.PageID, err = pageOf("leafen_database_views", thing.BlockID)
		}
	case "source":
		var source notionBundleSource
		if source, err = names.source(thing.BlockID); err != nil {
			break
		}
		thing.BlockID, thing.PageID = source.Native, ""
		if _, joined := mover.run.mergeTarget(source.Database); !joined {
			thing.PageID, err = pageOf("leafen_data_sources", source.Native)
		}
	case "template":
		if thing.BlockID, err = names.template(thing.BlockID); err != nil {
			break
		}
		if place.Last == "repeat" {
			thing.PageID, err = pageOf("leafen_database_templates", thing.BlockID)
		} else {
			thing.PageID = thing.BlockID
		}
	default:
		thing.PageID = ""
	}
	if err == nil && thing.PageID == "" {
		return errHeldFieldGone
	}
	return err
}

// pageHere is what a staged page, a row or a template became.
func (mover *notionBundleMover) pageHere(id string) (string, error) {
	var row bool
	if _, err := queryRow(mover.names.app.DB().NewQuery(`SELECT [[data_source_id]] != '' OR [[database_template]] FROM {{leafen_pages}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": id}), &row); err != nil {
		return "", err
	}
	return mover.herePage(id, row)
}

// rowFilesHere are the files a cell had before those of other sites were put
// away, the ones that came with it as they are here.
func (mover *notionBundleMover) rowFilesHere(rowID, propertyID string, value json.RawMessage) (json.RawMessage, error) {
	was := map[string]any{}
	if err := json.Unmarshal(value, &was); err != nil {
		return nil, err
	}
	files, listed := was["value"].([]any)
	if !listed {
		return value, nil
	}
	stands, err := mover.cellHere(rowID, propertyID)
	if err != nil {
		return nil, err
	}
	here := heldFilesLeft(stands)
	whole := []any{}
	for _, file := range files {
		if len(heldFilesLeft([]any{file})) == 0 {
			whole = append(whole, file)
		} else if len(here) > 0 {
			whole, here = append(whole, here[0]), here[1:]
		}
	}
	was["value"] = append(whole, here...)
	return json.Marshal(was)
}

// broughtPages has the pages that came from outside read as such here, as an
// agent that reads one is told, and gives those the file has at its top.
func (mover *notionBundleMover) broughtPages() ([]string, error) {
	app, tops := mover.names.app, []string{}
	staged := []struct {
		ID      string `db:"id"`
		Top     bool   `db:"top"`
		BringIn string `db:"bring_in"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[page]].[[id]], [[page]].[[parent_id]] = '' AND [[page]].[[data_source_id]] = '' AS [[top]], [[brought]].[[bring_in]]
		FROM {{leafen_brought_pages}} [[brought]] JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[brought]].[[page_id]]
		WHERE [[page]].[[workspace]] = {:workspace} ORDER BY [[page]].[[position]], [[page]].[[id]]`).
		Bind(dbx.Params{"workspace": mover.names.ids.stagingID}).All(&staged); err != nil {
		return nil, err
	}
	for _, page := range staged {
		native, err := mover.pageHere(page.ID)
		if err != nil {
			return nil, err
		}
		if native == "" {
			continue
		}
		if page.Top {
			tops = append(tops, native)
		}
		if _, err := app.DB().NewQuery(`INSERT OR IGNORE INTO {{leafen_brought_pages}} ([[page_id]], [[bring_in]])
			SELECT [[id]], {:bringIn} FROM {{leafen_pages}} WHERE [[id]] = {:page}`).Bind(dbx.Params{"page": native, "bringIn": page.BringIn}).Execute(); err != nil {
			return nil, err
		}
	}
	return tops, nil
}

// broughtIn has the import whose window tells what came in shut stand for the
// pages here, in place of the workspace the file went by way of. Brought in
// again, the file's new import tells what the one before did, which goes: all
// of it came when the first did (heldHTMLStood). One taken back is over, and
// stays by itself.
func (mover *notionBundleMover) broughtIn(pages []string) error {
	app, ids, workspaceID := mover.names.app, mover.names.ids, mover.authorization.WorkspaceID
	var came string
	if _, err := queryRow(app.DB().NewQuery(`SELECT [[part]].[[bring_in]] FROM {{leafen_bundle_import_sources}} [[bundle]]
		JOIN {{leafen_bring_in_parts}} [[part]] ON [[part]].[[bring_in]] = [[bundle]].[[import_job_id]] AND [[part]].[[n]] = 1
		WHERE [[bundle]].[[connection_id]] = {:connection}`).Bind(dbx.Params{"connection": ids.connectionID}), &came); err != nil || came == "" {
		return err
	}
	version := notionBundleSettingVersion{ids: ids, key: notionBundleBroughtKey}
	told, err := version.last()
	if err != nil {
		return err
	}
	ref := broughtPagesRef{}
	if told != "" {
		var brought, state string
		if _, err := queryRow(app.DB().NewQuery(`SELECT [[part]].[[brought_json]], [[brought]].[[state]] FROM {{leafen_bring_in_parts}} [[part]]
			JOIN {{leafen_bring_ins}} [[brought]] ON [[brought]].[[id]] = [[part]].[[bring_in]] WHERE [[part]].[[bring_in]] = {:id} AND [[part]].[[n]] = 1`).
			Bind(dbx.Params{"id": told}), &brought, &state); err != nil {
			return err
		}
		was := bringin.Brought{}
		if bringInState(state) != bringInDone || json.Unmarshal([]byte(brought), &was) != nil || json.Unmarshal(was.Ref, &ref) != nil || ref.Workspace != workspaceID {
			told, ref = "", broughtPagesRef{}
		}
	}
	for _, page := range pages {
		if !slices.Contains(ref.Pages, page) {
			ref.Pages = append(ref.Pages, page)
		}
	}
	ref.Workspace = workspaceID
	opens := workspacePath(app, workspaceID, "/")
	if len(ref.Pages) > 0 {
		opens = pagesPagePath(ref.Pages[0])
	}
	brought, err := json.Marshal(bringin.Brought{N: 1, Kind: bringin.KindPage, Opens: opens, Ref: broughtJSON(ref)})
	if err != nil {
		return err
	}
	params := dbx.Params{"came": came, "told": firstNonempty(told, came), "here": heldBringIn(came, 1), "before": heldBringIn(firstNonempty(told, came), 1),
		"passed": heldBringIn(came, 0), "workspace": workspaceID, "staging": ids.stagingID, "brought": string(brought), "kind": bringin.KindPage}
	for _, statement := range []string{
		`UPDATE {{leafen_bring_in_parts}} SET [[brought_json]] = {:brought}, [[kind]] = {:kind} WHERE [[bring_in]] = {:came} AND [[n]] = 1`,
		// Those of the workspace that goes are told in no window beside them.
		`UPDATE {{leafen_held_things}} SET [[bring_in]] = {:passed} WHERE [[bring_in]] = {:here} AND [[workspace_id]] = {:staging}`,
		`UPDATE {{leafen_held_things}} SET [[bring_in]] = {:here} WHERE [[bring_in]] = {:before} AND [[workspace_id]] = {:workspace}`,
		`UPDATE {{leafen_brought_pages}} SET [[bring_in]] = {:came} WHERE [[bring_in]] = {:told}`,
		`UPDATE {{leafen_bring_ins}} SET [[created]] = MIN([[created]], (SELECT [[created]] FROM {{leafen_bring_ins}} WHERE [[id]] = {:told})) WHERE [[id]] = {:came}`,
		`DELETE FROM {{leafen_bring_ins}} WHERE [[id]] = {:told} AND [[id]] != {:came}`,
	} {
		if _, err := app.DB().NewQuery(statement).Bind(params).Execute(); err != nil {
			return err
		}
	}
	return version.keep(came, time.Now())
}
