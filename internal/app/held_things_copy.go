package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/bringin"
)

// What is copied of a page has its own of each thing that came in shut, by an
// ID that begins with the one it was copied from: it opens with that, and
// shuts with it. So each page's are told, opened and carried further by who
// may do so there, and the ID alone, which more people read, is no key:
//
//   - Copied within a workspace by someone who may change what it was copied
//     from, it is as that is, open or shut.
//   - Copied to another workspace, or by someone who may only read it, it is
//     shut: they open what is theirs, not what they copied.
//   - A step's settings are told to nobody who may not change them, so an ID
//     put on a page by one who couldn't stands there for nothing.
//
// A row a template makes names the template's own, and what a version, the
// trash or a page kept elsewhere names isn't counted, so a page deleted for good
// leaves them: they go with their workspace alone (workspace_deletion_inventory.go).
//
// Pages moved to another workspace aren't written again: they name what they
// named, and the workspace's own row is found by the name and the workspace
// together (heldStandInID).

func heldCopyID(id string, of ...string) string {
	digest := sha256.New()
	for _, part := range append([]string{id}, of...) {
		_, _ = digest.Write([]byte(part + "\n"))
	}
	return heldOriginalID(id) + heldCopyMark + hex.EncodeToString(digest.Sum(nil)[:12])
}

// heldStandInID is the row by which a workspace has a thing its pages name by
// another workspace's ID.
func heldStandInID(id, workspaceID string) string { return heldCopyID(id, "workspace", workspaceID) }

// keepHeldCopy keeps a thing again as another, and leaves what is kept by the
// ID already as it is.
func keepHeldCopy(app core.App, thing heldThing) error {
	_, err := keepHeldThing(app, thing)
	return err
}

// heldShutAgain is the state a copy begins in: shut, or blank as it was.
func heldShutAgain(state bringin.HeldState) bringin.HeldState {
	if state == bringin.HeldBlank {
		return bringin.HeldBlank
	}
	return bringin.HeldShut
}

// copyHeldThingFor makes a thing that someone names on a page, where another
// page has it, the page's own, and answers the ID it is named by. It stands
// for nothing where they may not have it.
func copyHeldThingFor(reader *heldReader, thing heldThing, workspaceID, pageID string) (string, error) {
	named := heldCopyID(thing.ID, "page", pageID)
	home, err := heldHome(reader.app, thing)
	if err != nil {
		return "", err
	}
	changes, has, err := reader.has(home)
	if err != nil || !has {
		return named, err
	}
	if thing.WorkspaceID != workspaceID || !changes && thing.State != bringin.HeldOpen {
		thing.State = heldShutAgain(thing.State)
	}
	if thing.WorkspaceID != workspaceID {
		if thing.Value, err = withoutFilesNamed(thing.Value); err != nil {
			return named, err
		}
	}
	thing.ID, thing.WorkspaceID, thing.PageID, thing.BlockID = named, workspaceID, pageID, ""
	return named, keepHeldCopy(reader.app, thing)
}

// has is whether a reader may change a thing where it stands, and whether
// they may have it: a screen's address is for who reads its page, a step's
// settings for who may change them.
func (reader *heldReader) has(home heldPlace) (changes, has bool, err error) {
	if home.PageID == "" {
		return false, false, nil
	}
	if changes, err = reader.changes(home); err != nil || changes || home.Thing.What != bringin.HeldFrame {
		return changes, changes, err
	}
	_, err = authorizePage(reader.app, reader.personID, home.PageID, permissionWorkspaceRead)
	if storageFailure(err) {
		return false, false, err
	}
	return false, err == nil, nil
}

// heldCopying is a copy job as the things it copies need it.
type heldCopying struct {
	JobID     string `db:"job_id"`
	ActorID   string `db:"actor_id"`
	Workspace string `db:"workspace_id"`
	Source    string `db:"source_workspace_id"`
	Page      string `db:"target_page_id"`
	// Blocks says it copies blocks onto the page.
	Blocks bool `db:"blocks"`
}

func heldCopyingOf(app core.App, jobID string) (heldCopying, bool, error) {
	copying := heldCopying{}
	found, err := queryRow(app.DB().NewQuery(`
		SELECT [[job_id]], [[actor_id]], [[workspace_id]], [[source_workspace_id]], [[target_root_page_id]], FALSE AS [[blocks]] FROM {{leafen_page_duplication_jobs}} WHERE [[job_id]] = {:id}
		UNION ALL SELECT [[job_id]], [[actor_id]], [[workspace_id]], [[source_workspace_id]], [[destination_page_id]], TRUE FROM {{leafen_block_move_jobs}} WHERE [[job_id]] = {:id}
	`).Bind(dbx.Params{"id": jobID}), &copying.JobID, &copying.ActorID, &copying.Workspace, &copying.Source, &copying.Page, &copying.Blocks)
	if copying.Source == "" {
		copying.Source = copying.Workspace
	}
	return copying, found, err
}

// nameCopiedHeldThings makes what a job's copies — the contents of blocks of
// the page pageID, or the settings of properties, which name no page — name of
// what came in shut the copy's own.
func nameCopiedHeldThings(app core.App, jobID, pageID string, records []map[string]any) error {
	named := map[string]struct{}{}
	for _, record := range records {
		heldIDsIn(record, named)
	}
	if len(named) == 0 {
		return nil
	}
	copying, found, err := heldCopyingOf(app, jobID)
	if err != nil || !found {
		return err
	}
	things, err := heldThingsOf(app, copying.Source, slices.Sorted(maps.Keys(named)))
	if err != nil {
		return err
	}
	values := map[string]any{}
	names := buttonStepNames{}
	from := []string{pageID}
	for id, thing := range things {
		var value any
		if thing.What == bringin.HeldSends && json.Unmarshal(thing.Value, &value) == nil {
			values[id] = value
			names.collectWithin("", value)
		}
		from = append(from, thing.PageID)
	}
	// A step names what was copied with it — a button of a copied database fills the copy's properties.
	copies, err := names.copies(app, jobID)
	if err != nil {
		return err
	}
	pages, err := pageDuplicationReferenceMappings(app, jobID, "page", slices.DeleteFunc(slices.Compact(slices.Sorted(slices.Values(from))), func(page string) bool { return page == "" }))
	if err != nil {
		return err
	}
	reader, renamed := newHeldReader(app, copying.ActorID), map[string]string{}
	for _, id := range slices.Sorted(maps.Keys(things)) {
		thing := things[id]
		page := firstNonempty(pages[pageID], pages[thing.PageID], copying.Page)
		copied := heldCopyID(id, "job", jobID, page)
		renamed[id] = copied
		home, err := heldHome(app, thing)
		if err != nil {
			return err
		}
		changes := copying.ActorID == ""
		if !changes && home.PageID != "" {
			if changes, err = reader.changes(home); err != nil {
				return err
			}
		}
		if !changes && thing.What != bringin.HeldFrame {
			continue // A screen's address they read where it is copied from, published or not.
		}
		if value, ok := values[id]; ok {
			// The files it gives come along to another workspace, as a button's do.
			if step, _ := value.(map[string]any); step != nil {
				if err := nameCopiedRecordFiles(app, jobID, []map[string]any{step}); err != nil {
					return err
				}
			}
			if thing.Value, err = json.Marshal(copies.rewriteWithin("", value)); err != nil {
				return err
			}
		}
		if copying.Workspace != copying.Source || !changes && thing.State != bringin.HeldOpen {
			thing.State = heldShutAgain(thing.State)
		}
		thing.ID, thing.WorkspaceID, thing.PageID, thing.BlockID = copied, copying.Workspace, page, ""
		if err := keepHeldCopy(app, thing); err != nil {
			return err
		}
	}
	for _, record := range records {
		renameHeldThings(record, renamed)
	}
	return nil
}

// renameHeldThings points what value names at the copies.
func renameHeldThings(value any, renamed map[string]string) {
	switch typed := value.(type) {
	case []any:
		for _, item := range typed {
			renameHeldThings(item, renamed)
		}
	case map[string]any:
		if copied := renamed[heldIDIn(typed)]; copied != "" {
			typed[heldKey] = copied
		}
		for key, item := range typed {
			if key != heldKey {
				renameHeldThings(item, renamed)
			}
		}
	}
}

// moveHeldThingsPage puts what came in shut with blocks, or with parts of a
// database, on the page they are moved to: where a thing is, and so who may
// open it or shut it, is told by its page.
func moveHeldThingsPage(app core.App, fromPageID, toPageID string, of ...string) error {
	encoded, err := json.Marshal(of)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`UPDATE {{leafen_held_things}} SET [[page_id]] = {:to}
		WHERE [[page_id]] = {:from} AND [[page_id]] != '' AND [[block_id]] IN (SELECT [[value]] FROM json_each({:of}))`).
		Bind(dbx.Params{"from": fromPageID, "to": toPageID, "of": string(encoded)}).Execute()
	return err
}

// moveHeldThings gives the workspace pages moved to its own of each thing
// they name, as it stood where they came from: an open one is open there, as
// the pages are the same.
func moveHeldThings(app core.App, move storedPageWorkspaceMove) error {
	if any, err := workspaceHoldsThings(app, move.SourceWorkspaceID); err != nil || !any {
		return err
	}
	kept := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[block]].[[content]] FROM {{leafen_page_workspace_move_items}} [[item]]
			JOIN {{leafen_blocks}} [[block]] ON [[block]].[[page_id]] = [[item]].[[item_id]]
			WHERE [[item]].[[job_id]] = {:job} AND [[item]].[[kind]] = 'page' AND instr([[block]].[[content]], '"held"') > 0
		UNION ALL SELECT [[property]].[[config]] FROM {{leafen_page_workspace_move_items}} [[item]]
			JOIN {{leafen_database_properties}} [[property]] ON [[property]].[[id]] = [[item]].[[item_id]]
			WHERE [[item]].[[job_id]] = {:job} AND [[item]].[[kind]] = 'property' AND instr([[property]].[[config]], '"held"') > 0
		UNION ALL SELECT [[automation]].[[action_json]] FROM {{leafen_page_workspace_move_items}} [[item]]
			JOIN {{leafen_database_automation_definitions}} [[automation]] ON [[automation]].[[page_id]] = [[item]].[[item_id]]
			WHERE [[item]].[[job_id]] = {:job} AND [[item]].[[kind]] = 'page' AND instr([[automation]].[[action_json]], '"held"') > 0
	`).Bind(dbx.Params{"job": move.JobID}).Column(&kept); err != nil {
		return err
	}
	named := map[string]struct{}{}
	for _, raw := range kept {
		var value any
		if json.Unmarshal([]byte(raw), &value) == nil {
			heldIDsIn(value, named)
		}
	}
	things, err := heldThingsOf(app, move.SourceWorkspaceID, slices.Sorted(maps.Keys(named)))
	if err != nil {
		return err
	}
	for _, id := range slices.Sorted(maps.Keys(things)) {
		moved := things[id]
		moved.ID, moved.WorkspaceID = heldStandInID(id, move.TargetWorkspaceID), move.TargetWorkspaceID
		if carried, err := pageWorkspaceMoveCarries(app, move.JobID, pageWorkspaceMoveItemPage, moved.PageID); err != nil {
			return err
		} else if !carried {
			moved.PageID, moved.BlockID = "", ""
			if moved.Value, err = withoutFilesNamed(moved.Value); err != nil {
				return err
			}
		}
		if err := keepHeldCopy(app, moved); err != nil {
			return err
		}
	}
	// What no place names — an automation as it was, an icon, an HTML file — goes by its page.
	rows, err := heldThingRows(app, `[[workspace_id]] = {:source} AND ([[field]] != '' OR [[what]] = 'automation')
		AND [[page_id]] IN (SELECT [[item_id]] FROM {{leafen_page_workspace_move_items}} WHERE [[job_id]] = {:job} AND [[kind]] = 'page')`,
		dbx.Params{"source": move.SourceWorkspaceID, "job": move.JobID}, nil)
	if err != nil {
		return err
	}
	for _, thing := range rows {
		thing.ID, thing.WorkspaceID = heldStandInID(thing.ID, move.TargetWorkspaceID), move.TargetWorkspaceID
		if err := keepHeldCopy(app, thing); err != nil {
			return err
		}
	}
	return nil
}
