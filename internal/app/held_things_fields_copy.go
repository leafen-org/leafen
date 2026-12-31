package app

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/bringin"
)

// What was put away of a field (held_things_fields.go) is named by nothing of
// its page: a copy of the page, of a block or of a row has the field empty, as
// what it was copied from has. So a copy takes the thing along here, as its
// own, or a file kept on another site would be missing from it with nothing
// that says so. It is as what it was copied from is, by the rules a thing named
// by its ID goes by (held_things_copy.go); one opened already is in the field,
// and was copied with it.
//
// One turned on or off takes its copies in the workspace with it, each put back
// in a field of its own.

// heldFieldsSQL are the things of fields that go with a copy: an HTML file goes
// by its bytes, and a template's schedule isn't copied.
const heldFieldsSQL = `[[workspace_id]] = {:workspace} AND [[page_id]] != '' AND [[what]] = 'frame' AND [[field]] NOT IN ('', '` + heldFieldHTML + `')`

// heldFieldCopies brings them along for one copy.
type heldFieldCopies struct {
	app      core.App
	reader   *heldReader
	from, to string // the workspaces
	jobID    string // of a copy a job makes, whose maps say what became what
	blocks   bool   // the job copies blocks onto a page, whose look they aren't
	// page, beside a job, is what a copied page became.
	page map[string]string
	// made, beside a job, is what each copied block and view became, where
	// their IDs aren't told by the page's (rowPageBodyCopyID).
	made map[string]string
	// used says a row is made from a template, as often as someone presses it:
	// it takes what is shut still, and has the rest in its fields.
	used bool
}

// copyHeldFieldsOfJob brings along those of all a page's or blocks' copy made.
func copyHeldFieldsOfJob(app core.App, jobID string) error {
	copying, found, err := heldCopyingOf(app, jobID)
	if err != nil || !found {
		return err
	}
	if any, err := workspaceHoldsThings(app, copying.Source); err != nil || !any {
		return err
	}
	things, err := heldThingRows(app, heldFieldsSQL+` AND (EXISTS (SELECT 1 FROM {{leafen_page_duplication_identity_map}} [[made]]
			WHERE [[made]].[[job_id]] = {:job} AND [[made]].[[kind]] IN ('page','row','block','view','data_source')
				AND [[made]].[[source_id]] IN ({{leafen_held_things}}.[[page_id]], {{leafen_held_things}}.[[block_id]]))
		OR EXISTS (SELECT 1 FROM {{leafen_database_templates}} [[template]] JOIN {{leafen_page_duplication_identity_map}} [[made]]
			ON [[made]].[[job_id]] = {:job} AND [[made]].[[kind]] = 'data_source' AND [[made]].[[source_id]] = [[template]].[[data_source_id]]
			WHERE [[template]].[[id]] = {{leafen_held_things}}.[[page_id]]))`, dbx.Params{"workspace": copying.Source, "job": jobID}, nil)
	if err != nil {
		return err
	}
	copies := heldFieldCopies{app: app, reader: newHeldReader(app, copying.ActorID), from: copying.Source, to: copying.Workspace, jobID: jobID, blocks: copying.Blocks}
	return copies.take(things)
}

// copyHeldFieldsOfPage brings along those of a row, or a template, a page of a
// database was made from: what the page has of its own by now.
func copyHeldFieldsOfPage(app core.App, actorID, fromID, toID string) error {
	from, to, used := "", "", 0
	if _, err := queryRow(app.DB().NewQuery(`SELECT [[source]].[[workspace]], [[copy]].[[workspace]], [[source]].[[database_template]] AND NOT [[copy]].[[database_template]]
		FROM {{leafen_pages}} [[source]] JOIN {{leafen_pages}} [[copy]] WHERE [[source]].[[id]] = {:from} AND [[copy]].[[id]] = {:to}`).
		Bind(dbx.Params{"from": fromID, "to": toID}), &from, &to, &used); err != nil || from == "" {
		return err
	}
	things, err := heldThingRows(app, heldFieldsSQL+` AND [[page_id]] = {:page}`, dbx.Params{"workspace": from, "page": fromID}, nil)
	if err != nil {
		return err
	}
	copies := heldFieldCopies{app: app, reader: newHeldReader(app, actorID), from: from, to: to, page: map[string]string{fromID: toID}, used: used == 1}
	return copies.take(things)
}

// take keeps, for each thing whose place was copied, the copy's own.
func (copies heldFieldCopies) take(things []heldThing) error {
	for _, thing := range things {
		copied, placed, err := copies.placed(thing)
		if err != nil {
			return err
		}
		if !placed || copied.PageID == thing.PageID && copied.BlockID == thing.BlockID {
			continue
		}
		if copies.reader.personID != "" {
			if shows, err := copies.reader.shows(heldPlace{Thing: thing}); err != nil {
				return err
			} else if !shows {
				continue
			}
		}
		if thing.State == bringin.HeldOpen && (copies.from != copies.to || copies.used) {
			continue // The field was copied with what it has.
		}
		changes := copies.reader.personID == ""
		if !changes {
			home, err := heldHome(copies.app, thing)
			if err != nil {
				return err
			}
			if changes, err = copies.reader.changes(home); err != nil {
				return err
			}
		}
		if copied.Value, err = copies.files(copied.Value); err != nil {
			return err
		}
		if written, err := copies.overWritten(copied); err != nil {
			return err
		} else if written {
			continue
		}
		if copies.from != copies.to || !changes && thing.State != bringin.HeldOpen {
			copied.State = heldShutAgain(thing.State)
		}
		copied.ID, copied.WorkspaceID = heldCopyID(thing.ID, "field", copied.PageID, copied.BlockID, copied.Field), copies.to
		if err := keepHeldCopy(copies.app, copied); err != nil {
			return err
		}
	}
	return nil
}

// files names a cell's own files as the copy's cell has them already: by its
// copies of them, where it made some, and none of another workspace's.
func (copies heldFieldCopies) files(value json.RawMessage) (json.RawMessage, error) {
	record, named := map[string]any{}, map[string]struct{}{}
	if json.Unmarshal(value, &record) != nil {
		return value, nil
	}
	if workspaceFileIDsNamed(record, named); len(named) == 0 {
		return value, nil
	}
	made := map[string]string{}
	if copies.jobID != "" {
		var err error
		if made, err = pageDuplicationReferenceMappings(copies.app, copies.jobID, "file", referenceIDs(named)); err != nil {
			return nil, err
		}
	}
	mapWorkspaceFileNames(record, func(name workspaceFileName) (string, bool) {
		if fileID, managed := name.fileID(); managed && made[fileID] != "" {
			return productFilePresentationWithID(name.Text, made[fileID]), true
		} else if managed && copies.from != copies.to {
			return name.Text, name.Loose && !name.addressed()
		}
		return name.Text, true
	})
	return json.Marshal(record)
}

// placed is a thing where the copy has its field, and whether it does.
func (copies heldFieldCopies) placed(thing heldThing) (heldThing, bool, error) {
	place, copied := heldFieldPlaceOf(thing.Field), thing
	page, err := copies.pageOf(thing.PageID)
	if err != nil {
		return copied, false, err
	}
	switch place.Of {
	case "page":
		copied.PageID = page
		return copied, page != "", nil
	case "row":
		if page == "" {
			return copied, false, nil
		}
		propertyID := strings.Join(place.Within, ".")
		copied.PageID = page
		property, err := copies.named("property", propertyID)
		if err != nil {
			return copied, false, err
		}
		if property == "" {
			property = propertyID // A row copied in its own database.
		}
		copied.Field = heldFieldRow + property
		// A property the copy has another of is named by the copy that made it.
		err = copies.found(&copied.PageID, `SELECT [[row]].[[id]] FROM {{leafen_database_properties}} [[property]] JOIN (
				SELECT [[id]], [[data_source_id]] FROM {{leafen_database_rows}} WHERE [[id]] = {:page}
				UNION ALL SELECT [[id]], [[data_source_id]] FROM {{leafen_database_templates}} WHERE [[id]] = {:page}
			) [[row]] ON [[row]].[[data_source_id]] = [[property]].[[data_source_id]] WHERE [[property]].[[id]] = {:id}`, dbx.Params{"page": page, "id": property})
		return copied, copied.PageID != "", err
	case "template":
		if page == "" {
			return copied, false, nil
		}
		copied.PageID, copied.BlockID = page, page
		template := page
		if err := copies.found(&template, `SELECT [[id]] FROM {{leafen_database_templates}} WHERE [[id]] = {:page}`, dbx.Params{"page": page}); err != nil || template != "" {
			return copied, err == nil, err
		}
		// A row takes the template's icon as its page's.
		icon := map[string]any{}
		if place.Last != "icon" || json.Unmarshal(thing.Value, &icon) != nil {
			return copied, false, nil
		}
		icon["icon"], icon["iconType"] = databaseTemplateRowIcon(mapString(icon, "icon"))
		copied.BlockID, copied.Field = "", "page.icon"
		copied.Value, err = json.Marshal(icon)
		return copied, err == nil, err
	case "block", "text":
		if copied.BlockID, err = copies.named("block", thing.BlockID); err != nil {
			return copied, false, err
		}
		if copied.BlockID == "" && page != "" {
			copied.BlockID = rowPageBodyCopyID(page, thing.BlockID)
		}
		return copies.standing(copied, `SELECT [[page_id]] FROM {{leafen_blocks}} WHERE [[id]] = {:id}`)
	case "view":
		if copied.BlockID, err = copies.named("view", thing.BlockID); err != nil {
			return copied, false, err
		}
		if copied.BlockID == "" && page != "" {
			copied.BlockID = rowPageBodyCopyID(page, thing.BlockID)
		}
		return copies.standing(copied, `SELECT [[page_id]] FROM {{leafen_database_views}} WHERE [[id]] = {:id}`)
	case "source":
		if copied.BlockID, err = copies.named("data_source", thing.BlockID); err != nil {
			return copied, false, err
		}
		return copies.standing(copied, `SELECT [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`)
	}
	return copied, false, nil
}

// standing is a thing on the page what has it stands on, where it is there.
func (copies heldFieldCopies) standing(copied heldThing, query string) (heldThing, bool, error) {
	copied.PageID = ""
	if copied.BlockID == "" {
		return copied, false, nil
	}
	err := copies.found(&copied.PageID, query, dbx.Params{"id": copied.BlockID})
	return copied, copied.PageID != "", err
}

// found reads one ID, "" where there is none.
func (copies heldFieldCopies) found(id *string, query string, params dbx.Params) error {
	read := ""
	_, err := queryRow(copies.app.DB().NewQuery(query).Bind(params), &read)
	*id = read
	return err
}

// pageOf is the copy of a page, a row or a template, "" for none.
func (copies heldFieldCopies) pageOf(pageID string) (string, error) {
	if copies.jobID == "" {
		return copies.page[pageID], nil
	}
	for _, kind := range []string{"row", "page"} {
		if kind == "page" && copies.blocks {
			break // A page they carry has a copy of its own.
		}
		if page, err := copies.named(kind, pageID); err != nil || page != "" {
			return page, err
		}
	}
	template := ""
	err := copies.found(&template, `SELECT [[id]] FROM {{leafen_database_templates}} WHERE [[id]] = {:id}`, dbx.Params{"id": databaseTemplateCopyID(copies.jobID, pageID)})
	return template, err
}

// named is what a job's copy made of one it copied, "" for none.
func (copies heldFieldCopies) named(kind, id string) (string, error) {
	if copies.jobID == "" || id == "" {
		return copies.made[id], nil
	}
	made, err := pageDuplicationReferenceMappings(copies.app, copies.jobID, kind, []string{id})
	return made[id], err
}

// moveHeldCells has what was put away of rows' files go to the property that
// has them in the database the rows were moved to, by its name as their values do.
func moveHeldCells(app core.App, rowIDs []string, leavingID, enteringID string) error {
	encoded, err := json.Marshal(rowIDs)
	if err != nil {
		return err
	}
	const entering = `(SELECT [[there]].[[id]] FROM {{leafen_database_properties}} [[here]] JOIN {{leafen_database_properties}} [[there]]
		ON [[there]].[[data_source_id]] = {:entering} AND [[there]].[[type]] = [[here]].[[type]] AND lower(trim([[there]].[[name]])) = lower(trim([[here]].[[name]]))
		WHERE [[here]].[[data_source_id]] = {:leaving} AND '` + heldFieldRow + `' || [[here]].[[id]] = [[field]] ORDER BY [[there]].[[position]], [[there]].[[id]] LIMIT 1)`
	_, err = app.DB().NewQuery(`UPDATE {{leafen_held_things}} SET [[field]] = '` + heldFieldRow + `' || ` + entering + `
		WHERE [[page_id]] IN (SELECT [[value]] FROM json_each({:rows})) AND [[page_id]] != '' AND [[field]] GLOB '` + heldFieldRow + `*' AND ` + entering + ` IS NOT NULL`).
		Bind(dbx.Params{"rows": string(encoded), "leaving": leavingID, "entering": enteringID}).Execute()
	return err
}

// heldOfField is whether a thing goes back to a field that can't name it, and
// so is in it, once it is on.
func heldOfField(thing heldThing) bool {
	return thing.What == bringin.HeldFrame && thing.Field != "" && thing.Field != heldFieldHTML
}

// turnHeldFields puts what a field had back (on), or takes it out, in it and in
// its copies that whoever does it may change, each told on or off as it is:
// those in its workspace, or, as an administrator takes it back everywhere, all
// of them, by the server.
func turnHeldFields(ctx context.Context, reader *heldReader, thing heldThing, on, everywhere bool) error {
	from, to, turn, person, workspaceID := bringin.HeldOpen, bringin.HeldShut, takeHeldFieldOut, "", thing.WorkspaceID
	family, err := heldOriginalID(thing.ID), error(nil)
	if on {
		from, to, turn, person = bringin.HeldShut, bringin.HeldOpen, putHeldFieldBack, reader.personID
		if family, err = reader.family(thing); err != nil {
			return err
		}
	}
	if everywhere {
		workspaceID = ""
	}
	turned := []heldThing{}
	if thing.State == from {
		turned = append(turned, thing) // One off already may hold what somebody wrote there since.
	}
	if family == heldOriginalID(thing.ID) {
		copies, err := heldThingRows(reader.app, `([[workspace_id]] = {:workspace} OR {:workspace} = '') AND [[state]] = {:from}
			AND ([[id]] = {:id} OR [[id]] > {:id} || '~' AND [[id]] < {:id} || '~~')`,
			dbx.Params{"workspace": workspaceID, "from": string(from), "id": family}, nil)
		if err != nil {
			return err
		}
		turned = append(turned, slices.DeleteFunc(copies, func(one heldThing) bool { return one.ID == thing.ID })...)
	}
	for _, one := range turned {
		by := pageAccessSubject(personAccessSubject(reader.personID))
		if everywhere {
			if by, err = heldTakenBackBy(reader.app, one); err != nil {
				return err
			}
		} else if one.ID != thing.ID {
			home, err := heldHome(reader.app, one)
			if err != nil {
				return err
			}
			if changes, err := reader.changes(home); err != nil {
				return err
			} else if !changes {
				continue // It is theirs to turn, whose page it is on.
			}
		}
		err = turn(ctx, reader.app, by, one)
		if one.ID != thing.ID && isPermissionDenied(err) {
			continue // Something holds its page for a while.
		}
		if err != nil {
			return err
		}
		if err := setHeldStateOf(reader.app, one.ID, from, to, person); err != nil {
			return err
		}
	}
	return nil
}
