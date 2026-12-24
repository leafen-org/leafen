package app

import (
	"encoding/json"
	"errors"
	"slices"
	"sort"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// Which database owns a data source changes in one place. The writes that
// change it are:
//
//   - a change of a page's content graph — the editor, ⌘Z and ⌘⇧Z, the
//     public API and agents, a revert of a page's history, the trash's
//     restore, a data source moved to another database on its page or back,
//     a source taken back from the trash, a deleted database shown again
//     under a new block;
//   - a recorded database step outside the content graph: a data source
//     moved to or back from a database on another page, and the links that
//     follow a change on other pages (applyRecordedDatabaseStep);
//   - a version of a page restored with its databases, which writes the
//     page's blocks itself (page_history_linked_source_follow.go) and gives
//     its databases back only the sources no live database owns now: one
//     another database owns stays there, a linked tab of the version's
//     (page_history_source_owners.go).
//
// Copies, duplicates, templates and imports make databases of their own new
// sources or links to others, and a source's trash and the end of its 30
// days leave no database owning it; none of them gives a source to another
// database.
//
// Each of those writes passes its database blocks through this step:
//
//   - before they are written, settleDatabaseSourceMembership points their
//     links at the database that owns each source once the write is made
//     (ownerOf), and so the databases on the same page that link a source a
//     database of the write takes, through any other;
//   - once they are written, their rows are checked together, whatever order
//     the write named them in (databaseOwnershipCheck): a source is owned by
//     one database, and one in a database in the trash is attached to no
//     other. The databases on other pages that link a source a database took
//     then follow it, one recorded change a page, in the same transaction.
//
// A linked database in the trash is left out and keeps its old link until it
// comes back, when the write bringing it back links it as the source stands
// then. A source no database owns — its database in the trash, or gone for
// good — keeps its links as they are (database_kept_links.go). A
// database in the trash leaves a source another database takes to it and
// stays there with the rest (deleted_database_sources_taken.go).
// Before, a move written as one change refused or went through by which of
// its two databases it named first ("A data source can belong to only one
// database."), and the linked views on other pages of a source moved by a
// change, or by a restored version, kept linking it through the database it
// had left: they refused their every write ("The database to link was not
// found.").

// settleDatabaseSourceMembership points the links of a write's database
// blocks on one page, and of the page's other databases linking a source one
// of them takes, at the database that owns each source once it is written.
//
// It then says which kinds of source each has held, and refuses a write that
// gives a database one it takes no longer (database_source_history.go), but
// for one bringing back what was stored (asStored).
func settleDatabaseSourceMembership(
	app core.App, doc *crdt.Doc, owner, workspaceID, pageID string, operations []graphOperation, asStored bool,
) ([]graphOperation, error) {
	followed, err := followDatabaseSourceOwners(app, doc, owner, workspaceID, pageID, operations)
	if err != nil {
		return nil, err
	}
	return settleDatabaseSourceHistory(app, workspaceID, pageID, followed, asStored)
}

// followDatabaseSourceOwners points the write's links, and those following
// it on the page, at the databases that own their sources once it is made.
func followDatabaseSourceOwners(
	app core.App, doc *crdt.Doc, owner, workspaceID, pageID string, operations []graphOperation,
) ([]graphOperation, error) {
	change := readChangeDatabaseBlocks(operations)
	if len(change.written) == 0 {
		return operations, nil
	}
	operations, err := change.followWrittenLinks(app, owner, workspaceID, slices.Clone(operations))
	if err != nil {
		return nil, err
	}
	gained, err := change.gainedSources(app)
	if err != nil || len(gained) == 0 {
		return operations, err
	}
	linkers, err := databaseSourceLinkers(app, owner, workspaceID, pageID, true, gained)
	if err != nil {
		return nil, err
	}
	metadata, err := structuralMetadata(doc)
	if err != nil {
		return nil, err
	}
	// One the write holds, or takes away with a block above it, follows with it.
	linkers = slices.DeleteFunc(linkers, func(linker databaseSourceLinker) bool {
		if _, written := change.written[linker.ContainerID]; written {
			return true
		}
		for id, seen := linker.ContainerID, 0; id != "" && seen <= len(metadata); id, seen = metadata[id].ParentID, seen+1 {
			if change.deleted[id] {
				return true
			}
		}
		return false
	})
	followers, err := databaseSourceLinkerOperations(app, doc, owner, pageID, linkers, gained)
	if err != nil {
		return nil, err
	}
	return append(operations, followers...), nil
}

// gainedSources are the sources each database the write holds as its own
// that it doesn't own now — moved to it, shown again under it, or new — by
// that database.
func (change changeDatabaseBlocks) gainedSources(app core.App) (map[string]string, error) {
	ids := []string{}
	for _, id := range change.order {
		if content, written := change.written[id]; written && len(content.ownDataSourceIDs()) > 0 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows := []struct {
		ContainerID  string `db:"container_id"`
		DataSourceID string `db:"data_source_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[container_id]], [[data_source_id]] FROM {{leafen_database_container_sources}}
		WHERE [[container_id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[source_container_id]] = ''
	`).Bind(dbx.Params{"ids": string(encoded)}).All(&rows); err != nil {
		return nil, err
	}
	owned := map[string]bool{}
	for _, row := range rows {
		owned[row.ContainerID+"\x00"+row.DataSourceID] = true
	}
	gained := map[string]string{}
	for _, id := range ids {
		for _, sourceID := range change.written[id].ownDataSourceIDs() {
			if !owned[id+"\x00"+sourceID] {
				gained[sourceID] = id
			}
		}
	}
	return gained, nil
}

// databaseSourceLinker is a live database that links a source a write's
// database took, through another database.
type databaseSourceLinker struct {
	ContainerID string `db:"container_id"`
	PageID      string `db:"page_id"`
}

// databaseSourceLinkers are the databases out of the trash, on the page or on
// every other page, that link one of the gained sources through a database
// other than the one that took it.
func databaseSourceLinkers(
	app core.App, owner, workspaceID, pageID string, here bool, gained map[string]string,
) ([]databaseSourceLinker, error) {
	encoded, err := json.Marshal(gained)
	if err != nil {
		return nil, err
	}
	side := 0
	if here {
		side = 1
	}
	linkers := []databaseSourceLinker{}
	err = app.DB().NewQuery(`
		SELECT DISTINCT [[membership]].[[container_id]], [[container]].[[page_id]]
		FROM json_each({:gained}) AS [[taken]]
		JOIN {{leafen_database_container_sources}} AS [[membership]]
			ON [[membership]].[[data_source_id]] = [[taken]].[[key]]
		JOIN {{leafen_database_containers}} AS [[container]] ON [[container]].[[id]] = [[membership]].[[container_id]]
		WHERE [[membership]].[[owner]] = {:owner} AND [[membership]].[[workspace_id]] = {:workspaceId}
			AND [[membership]].[[source_container_id]] != '' AND [[membership]].[[source_container_id]] != [[taken]].[[value]]
			AND [[membership]].[[container_id]] != [[taken]].[[value]]
			AND ([[container]].[[page_id]] = {:pageId}) = {:here}
			AND NOT EXISTS (
				SELECT 1 FROM {{leafen_database_container_trash}} AS [[trash]]
				WHERE [[trash]].[[container_id]] = [[container]].[[id]]
			)
		ORDER BY [[container]].[[page_id]], [[membership]].[[container_id]]
	`).Bind(dbx.Params{
		"gained": string(encoded), "owner": owner, "workspaceId": workspaceID, "pageId": pageID, "here": side,
	}).All(&linkers)
	return linkers, err
}

// databaseSourceLinkerOperations points these databases' links on one page
// to the gained sources at the databases that took them, every such member
// of a database in one write. One its page no longer holds is passed by.
func databaseSourceLinkerOperations(
	app core.App, doc *crdt.Doc, owner, pageID string, linkers []databaseSourceLinker, gained map[string]string,
) ([]graphOperation, error) {
	metadata, err := structuralMetadata(doc)
	if err != nil {
		return nil, err
	}
	operations := []graphOperation{}
	for _, linker := range linkers {
		if linker.PageID != pageID {
			continue
		}
		entry, content, err := notionDataSourceMoveContainer(metadata, linker.ContainerID)
		if errors.Is(err, errDatabaseRowPageConflict) {
			continue
		}
		if err != nil {
			return nil, err
		}
		linked := content.linkedMemberList()
		for index := range linked {
			if taker, taken := gained[linked[index].DataSourceID]; taken {
				linked[index].SourceContainerID = taker
			}
		}
		block, err := notionDataSourceMoveBlock(app, entry, linker.ContainerID, pageID, owner,
			withDatabaseContainerMembers(entry.Content, content.ownDataSourceIDs(), linked))
		if err != nil {
			return nil, err
		}
		operations = append(operations, graphOperation{Kind: graphOperationKindUpsertBlock, Block: block})
	}
	return operations, nil
}

// followGainedSourcesElsewhere points the databases on other pages that link
// a source a write's database took at that database, one recorded change a
// page.
func followGainedSourcesElsewhere(
	app core.App, owner, workspaceID, actorID, pageID string, gained map[string]string,
) error {
	if len(gained) == 0 {
		return nil
	}
	linkers, err := databaseSourceLinkers(app, owner, workspaceID, pageID, false, gained)
	if err != nil || len(linkers) == 0 {
		return err
	}
	pages := []string{}
	for _, linker := range linkers {
		if !slices.Contains(pages, linker.PageID) {
			pages = append(pages, linker.PageID)
		}
	}
	sort.Strings(pages)
	batches := map[string]*structuralMutationBatch{}
	reference := newDiagnosticReference()
	for _, other := range pages {
		batch, err := loadStructuralMutationBatch(app, other, batches)
		if err != nil {
			return err
		}
		operations, err := databaseSourceLinkerOperations(app, batch.doc, owner, other, linkers, gained)
		if err != nil {
			return err
		}
		if err := applyRecordedDatabaseStep(
			app, owner, workspaceID, actorID, other, "database-source-follow:"+reference+":"+other, batch, operations,
		); err != nil {
			return err
		}
	}
	return nil
}
