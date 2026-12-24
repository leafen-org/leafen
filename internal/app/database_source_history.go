package app

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database that holds two or more data sources of its own, or once did,
// makes no new view of another database's data source: no link to one, no
// tab or dashboard widget of one, no view turned to one. A database that
// shows another database's data source, or once did, takes no further data
// source of its own, made there or moved in. The view, or the source, goes
// in a database block of its own on the page instead. A database of one data
// source shows any number of others' beside it.
//
// Deleting, moving or unlinking a source, or an undo, doesn't change which
// of the two a database is; a data source moved to a new database starts
// anew there, its block being new. What a database held is kept in its
// block's content (databaseSourceHistoryField), written by the server alone
// as each change of its sources is made (settleDatabaseSourceHistory), and
// read with what the block held before the change, so a database made before
// it was kept is told from its sources as they stand.
//
// What stands stays: a database that has both keeps them, and its links and
// views are renamed, filtered, moved and unlinked as any other's. A source
// may come back to the database that held it as its own when it first showed
// another's, as an undo has it, and a linked view may come back to the
// database it was in. A source moved away leaves its views linked. An
// import, a restore from the trash and a version of a page bring back what
// they hold as it was.

// databaseSourceHistoryField is what a database block's content keeps of the
// sources it held: present once it held several of its own, or showed
// another database's beside or after its own.
const databaseSourceHistoryField = "sourceHistory"

type databaseSourceHistory struct {
	// Of is the block it is of: a copy of the block takes it along, and none
	// of Own, which are the sources of the block copied.
	Of string `json:"of"`
	// Several is that it held two or more sources of its own.
	Several bool `json:"several,omitempty"`
	// Linked is that it showed another database's source.
	Linked bool `json:"linked,omitempty"`
	// Own are the sources it held as its own once Linked, which may come
	// back to it.
	Own []string `json:"own,omitempty"`
}

// databaseSourceStanding is a database block's own and linked sources, and
// what it held up to then.
type databaseSourceStanding struct {
	history     databaseSourceHistory
	own, linked []string
	// found is whether the block stands, or stood and was taken away.
	found bool
}

// databaseSourceStandingIn reads a stored block's content.
func databaseSourceStandingIn(blockID string, content json.RawMessage) databaseSourceStanding {
	parsed, err := parseDatabaseContainerBlockContent(content)
	if err != nil {
		return databaseSourceStanding{}
	}
	kept := struct {
		History databaseSourceHistory `json:"sourceHistory"`
	}{}
	if json.Unmarshal(content, &kept) != nil {
		kept.History = databaseSourceHistory{}
	}
	if kept.History.Of != blockID {
		kept.History.Own = nil
	}
	return databaseSourceStanding{history: kept.History}.holding(blockID, parsed)
}

// holding is the database once its block holds content, its history taking
// in the sources it held before and those it holds then.
func (standing databaseSourceStanding) holding(blockID string, content databaseContainerBlockContent) databaseSourceStanding {
	own, linked := content.ownDataSourceIDs(), []string{}
	for _, member := range content.linkedMemberList() {
		linked = append(linked, member.DataSourceID)
	}
	next := databaseSourceStanding{history: standing.history, own: own, linked: linked, found: true}
	next.history.Of = blockID
	next.history.Several = standing.history.Several || len(own) > 1
	next.history.Linked = standing.history.Linked || len(linked) > 0
	next.history.Own = slices.Clone(standing.history.Own)
	if next.history.Linked {
		next.keepOwn(standing.own)
		next.keepOwn(own)
	}
	return next
}

func (standing *databaseSourceStanding) keepOwn(sources []string) {
	for _, id := range sources {
		if !slices.Contains(standing.history.Own, id) {
			standing.history.Own = append(standing.history.Own, id)
		}
	}
}

// takesOwn is whether the source may be the database's own.
func (standing databaseSourceStanding) takesOwn(sourceID string) bool {
	return !standing.history.Linked || slices.Contains(standing.own, sourceID) || slices.Contains(standing.history.Own, sourceID)
}

// kept is the history as the block's content keeps it, nil where the block's
// sources tell it as they stand: one source of its own, or others' alone.
func (standing databaseSourceStanding) kept() (json.RawMessage, error) {
	if !standing.history.Several && (!standing.history.Linked || len(standing.history.Own) == 0) {
		return nil, nil
	}
	return json.Marshal(standing.history)
}

func errDatabaseOwnSourcesOnly() error {
	return graphRefused(errorCodeGraphOwnSourcesOnly,
		"This database holds more than one data source of its own, or once did, so it takes no new view of another database's.",
		"show that data source in a block of its own, an inline_database with linkedDatabaseSource true")
}

func errDatabaseNoMoreOwnSources() error {
	return graphRefused(errorCodeGraphNoMoreOwnSources,
		"This database shows another database's data source, or once did, so it takes no more data sources of its own.",
		"hold that data source in a database of its own, an inline_database block of its own")
}

// settleDatabaseSourceHistory writes what each database of a write has held
// into its block, whatever the write says of it, and refuses a write that
// gives a database a source, or a view, it takes no longer. A write bringing
// back what was stored is written as it is (asStored).
func settleDatabaseSourceHistory(
	app core.App, workspaceID, pageID string, operations []graphOperation, asStored bool,
) ([]graphOperation, error) {
	standings := map[string]databaseSourceStanding{}
	before := map[string]databaseSourceStanding{}
	views := []*graphDatabaseView{}
	for index, operation := range operations {
		if operation.Kind == graphOperationKindUpsertView && operation.View != nil && operation.View.ContainerID != "" {
			views = append(views, operation.View)
		}
		if operation.Kind != graphOperationKindUpsertBlock || operation.Block == nil ||
			operation.Block.Type != graphBlockTypeInlineDatabase {
			continue
		}
		// One that doesn't parse is refused when the change is checked.
		content, err := parseDatabaseContainerBlockContent(operation.Block.Content)
		if err != nil {
			continue
		}
		id := operation.Block.ID
		standing, read := standings[id]
		if !read {
			if standing, err = loadDatabaseSourceStanding(app, workspaceID, pageID, id, content.ownDataSourceIDs()); err != nil {
				return nil, err
			}
			before[id] = standing
		}
		next := standing.holding(id, content)
		if !standing.found && asStored {
			// Under a new ID, what it was stored with goes on, its own sources aside.
			stored := databaseSourceStandingIn(id, operation.Block.Content)
			next.history.Several, next.history.Linked = stored.history.Several, stored.history.Linked
			next = next.holding(id, content)
		}
		if !asStored {
			if err := refuseDatabaseSourcesGained(app, pageID, id, standing, next, operations); err != nil {
				return nil, err
			}
			if err := refuseFilledSourcesLeft(app, *operation.Block, standing, next); err != nil {
				return nil, err
			}
		}
		standings[id] = next
		kept, err := withDatabaseSourceHistory(operation.Block.Content, next)
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(kept, operation.Block.Content) {
			block := *operation.Block
			block.Content = kept
			operations[index].Block = &block
		}
	}
	if asStored {
		return operations, nil
	}
	return operations, refuseLinkedViewsGained(app, workspaceID, pageID, views, before, standings)
}

// withDatabaseSourceHistory is a database block's content with what it held,
// or with none of it.
func withDatabaseSourceHistory(content json.RawMessage, standing databaseSourceStanding) (json.RawMessage, error) {
	kept, err := standing.kept()
	if err != nil {
		return nil, err
	}
	fields := map[string]json.RawMessage{}
	if err := json.Unmarshal(content, &fields); err != nil {
		return nil, err
	}
	written, present := fields[databaseSourceHistoryField]
	if kept == nil && !present || kept != nil && bytes.Equal(written, kept) {
		return content, nil
	}
	if kept == nil {
		delete(fields, databaseSourceHistoryField)
	} else {
		fields[databaseSourceHistoryField] = kept
	}
	return json.Marshal(fields)
}

// refuseDatabaseSourcesGained refuses a block's write that gives the
// database a source it takes no longer: another database's one that held
// several of its own, unless it held that source itself until this write, or
// the write brings back a view of it the database had; one of its own that
// showed another database's, but for those it held then. A block made with
// one source of its own and others' beside it is made so.
func refuseDatabaseSourcesGained(
	app core.App, pageID, blockID string, before, after databaseSourceStanding, operations []graphOperation,
) error {
	if after.history.Several {
		for _, id := range after.linked {
			if slices.Contains(before.linked, id) || slices.Contains(before.own, id) {
				continue
			}
			returned, err := databaseViewsReturn(app, pageID, blockID, id, operations)
			if err != nil {
				return err
			}
			if !returned {
				return errDatabaseOwnSourcesOnly()
			}
		}
	}
	if after.history.Linked && before.found {
		held := before
		held.history.Linked = true
		for _, id := range after.own {
			if !held.takesOwn(id) {
				return errDatabaseNoMoreOwnSources()
			}
		}
	}
	return nil
}

// databaseViewsReturn is whether a write brings back a view of the source
// that the database had.
func databaseViewsReturn(app core.App, pageID, blockID, sourceID string, operations []graphOperation) (bool, error) {
	for _, operation := range operations {
		if operation.Kind != graphOperationKindUpsertView || operation.View == nil ||
			operation.View.ContainerID != blockID || operation.View.DataSourceID != sourceID {
			continue
		}
		if had, err := databaseHadView(app, pageID, blockID, operation.View.ID, sourceID); err != nil || had {
			return had, err
		}
	}
	return false, nil
}

// refuseLinkedViewsGained refuses a write making a view of another
// database's source in a database that holds several of its own, or once
// did, or turning a view of it to one. A view of a source that was its own
// until then, which moved to another database, and one the database had stay.
func refuseLinkedViewsGained(
	app core.App, workspaceID, pageID string, views []*graphDatabaseView, before, standings map[string]databaseSourceStanding,
) error {
	for _, view := range views {
		standing, written := standings[view.ContainerID]
		if !written {
			var err error
			if standing, err = loadDatabaseSourceStanding(app, workspaceID, pageID, view.ContainerID, nil); err != nil {
				return err
			}
			standings[view.ContainerID], before[view.ContainerID] = standing, standing
		}
		if !standing.history.Several || slices.Contains(standing.own, view.DataSourceID) {
			continue
		}
		stored, exists, err := loadDatabaseViewRecord(app, pageID, view.ID)
		if err != nil {
			return err
		}
		if exists && stored.DataSourceID == view.DataSourceID && (stored.ContainerID == view.ContainerID ||
			stored.ContainerID == "" && slices.Contains(before[view.ContainerID].own, view.DataSourceID)) {
			continue
		}
		had, err := databaseHadView(app, pageID, view.ContainerID, view.ID, view.DataSourceID)
		if err != nil {
			return err
		}
		if !had {
			return errDatabaseOwnSourcesOnly()
		}
	}
	return nil
}

// loadDatabaseSourceStanding is what a database block holds and held: as it
// stands, or, taken away, as the page's history last had it, or as the trash
// of deleted databases keeps the database of exactly these own sources. The
// sources of its own that left it for the trash count among those it held.
func loadDatabaseSourceStanding(
	app core.App, workspaceID, pageID, blockID string, own []string,
) (databaseSourceStanding, error) {
	content := ""
	stands, err := queryRow(app.DB().NewQuery(`SELECT [[content]] FROM {{leafen_blocks}} WHERE [[id]] = {:id} AND [[type]] = {:type}`).
		Bind(dbx.Params{"id": blockID, "type": graphBlockTypeInlineDatabase}), &content)
	if err != nil {
		return databaseSourceStanding{}, err
	}
	if !stands {
		if content, err = databaseBlockTakenAway(app, workspaceID, blockID, own); err != nil || content == "" {
			return databaseSourceStanding{}, err
		}
	}
	standing := databaseSourceStandingIn(blockID, json.RawMessage(content))
	if len(standing.own) == 0 && len(standing.linked) == 0 {
		return databaseSourceStanding{}, nil
	}
	detached, err := loadNotionDatabaseDetachedSources(app, notionDatabaseContainer{WorkspaceID: workspaceID, PageID: pageID, ID: blockID})
	if err != nil {
		return databaseSourceStanding{}, err
	}
	if len(detached) > 0 {
		standing.history.Several = standing.history.Several || len(standing.own)+len(detached) > 1
		if standing.history.Linked {
			for _, source := range detached {
				standing.keepOwn([]string{source.ID})
			}
		}
	}
	return standing, nil
}

// databaseBlockTakenAway is the content a database block no page holds now
// was taken away with, "" for one there never was.
func databaseBlockTakenAway(app core.App, workspaceID, blockID string, own []string) (string, error) {
	content := ""
	if _, err := queryRow(app.DB().NewQuery(`
		SELECT [[content]] FROM {{`+pageHistoryBlockSpansTable+`}} INDEXED BY [[`+pageHistoryBlockSpansBlockIndex+`]]
		WHERE [[block_id]] = {:id} AND [[workspace_id]] = {:workspaceId} AND [[type]] = {:type}
		ORDER BY [[valid_from]] DESC LIMIT 1
	`).Bind(dbx.Params{"id": blockID, "workspaceId": workspaceID, "type": graphBlockTypeInlineDatabase}), &content); err != nil || content != "" {
		return content, err
	}
	// Kept without a history, or shown again under a new ID.
	members := []byte("")
	if len(own) > 0 {
		var err error
		if members, err = json.Marshal(own); err != nil {
			return "", err
		}
	}
	record := struct {
		BlockID string `db:"block_id"`
		Content string `db:"block_content"`
	}{}
	err := app.DB().NewQuery(`
		SELECT [[block_id]], [[block_content]] FROM {{leafen_deleted_databases}}
		WHERE [[workspace_id]] = {:workspaceId} AND ([[block_id]] = {:id} OR [[data_source_ids]] = {:members})
		ORDER BY [[block_id]] = {:id} DESC, [[deleted_at]] DESC LIMIT 1
	`).Bind(dbx.Params{"id": blockID, "workspaceId": workspaceID, "members": string(members)}).One(&record)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil || record.BlockID == blockID {
		return record.Content, err
	}
	// The same database under a new ID: its history is the new block's.
	kept, err := withDatabaseSourceHistory(json.RawMessage(record.Content),
		databaseSourceStandingIn(record.BlockID, json.RawMessage(record.Content)).of(blockID))
	return string(kept), err
}

// of is the same standing as another block's.
func (standing databaseSourceStanding) of(blockID string) databaseSourceStanding {
	standing.history.Of = blockID
	return standing
}

// databaseHadViewChanges bounds how far back a view a database had is looked
// for, in the page's changes and in the whole states its history keeps: an
// undo brings back what went lately.
const (
	databaseHadViewChanges     = 400
	databaseHadViewCheckpoints = 4
)

// databaseHadView is whether the database had this view, of this source,
// before, as the page's history has it.
func databaseHadView(app core.App, pageID, blockID, viewID, sourceID string) (bool, error) {
	among := func(state *pageHistoryDatabaseState) bool {
		return state != nil && slices.ContainsFunc(state.Views, func(view pageHistoryDatabaseView) bool {
			return view.ID == viewID && view.ContainerID == blockID
		})
	}
	events := []storedPageHistoryEvent{}
	if err := app.DB().NewQuery(`
		SELECT [[version_cursor]], [[payload]] FROM {{leafen_page_history_events}}
		WHERE [[page_id]] = {:pageId} AND [[kind]] IN ({:graph}, {:collaboration}, {:restore}, {:rewrite})
		ORDER BY [[version_cursor]] DESC LIMIT {:limit}
	`).Bind(dbx.Params{
		"pageId": pageID, "limit": databaseHadViewChanges,
		"graph": pageHistoryEventGraph, "collaboration": pageHistoryEventCollaboration,
		"restore": pageHistoryEventRestore, "rewrite": pageHistoryEventRewrite,
	}).All(&events); err != nil {
		return false, err
	}
	for _, event := range events {
		envelope, err := pageHistoryEventPayload(event.Payload)
		if err != nil {
			return false, err
		}
		if among(envelope.Databases[sourceID]) {
			return true, nil
		}
	}
	checkpoints := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[databases_json]] FROM {{leafen_page_history_checkpoints}}
		WHERE [[page_id]] = {:pageId} AND [[databases_json]] != '' ORDER BY [[version_cursor]] DESC LIMIT {:limit}
	`).Bind(dbx.Params{"pageId": pageID, "limit": databaseHadViewCheckpoints}).Column(&checkpoints); err != nil {
		return false, err
	}
	for _, packed := range checkpoints {
		encoded, err := unpackPageHistoryText(packed)
		if err != nil {
			return false, err
		}
		states := map[string]*pageHistoryDatabaseState{}
		if err := json.Unmarshal([]byte(encoded), &states); err != nil {
			return false, err
		}
		if among(states[sourceID]) {
			return true, nil
		}
	}
	return false, nil
}

// refuseDatabaseTakingSource refuses moving a data source into a database
// that takes none of its own any more.
func refuseDatabaseTakingSource(app core.App, workspaceID, pageID, blockID, sourceID string) error {
	standing, err := loadDatabaseSourceStanding(app, workspaceID, pageID, blockID, nil)
	if err != nil || standing.takesOwn(sourceID) {
		return err
	}
	return errDatabaseNoMoreOwnSources()
}
