package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"sort"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/google/uuid"
	"github.com/reearth/ygo/crdt"
)

// A page's versions go on through its turns into a wiki and back, and a
// version from the other side of one holds its sub-pages in another way than
// the page does now: a wiki's body holds links marked as the wiki's, and its
// database's block, where a page's holds the sub-pages' own blocks. A version
// is written as the page holds its sub-pages now before it is restored, so
// each of them is known as the sub-page it is, and stays; turning the page
// into what the version was is a wiki change of its own, made with the
// restore (page_history_restore_wiki.go). Restored as it was written, a
// version from the wiki's days knew none of the sub-pages it links: they
// went to the trash as ones made since, and the page was left with an empty
// table (2026-12-23); one from before the wiki took the wiki's database off
// a page that stayed a wiki.

// pageHistoryWikiThen is what a version was of a wiki: whether it was one,
// and the wiki's database in it, empty when none of its databases is known
// to be that one.
type pageHistoryWikiThen struct {
	Wiki              bool
	BlockID, SourceID string
}

// pageHistoryOwnDatabases are a version's databases of its own at the top of
// the page, where a wiki's stands, by their block with their data source.
func pageHistoryOwnDatabases(metadata map[string]structuralBlockMetadata) map[string]string {
	own := map[string]string{}
	for id, entry := range metadata {
		if entry.Type != graphBlockTypeInlineDatabase || entry.ParentID != "" {
			continue
		}
		content, valid := pageHistoryDatabaseContent(entry)
		if valid && content.DataSourceID != "" && !content.LinkedDatabaseSource {
			own[id] = content.DataSourceID
		}
	}
	return own
}

// readPageHistoryWikiThen tells whether a version, made at a time, is of the
// page as a wiki. A wiki's page holds its database, so one with no database
// of its own is none. Otherwise the page's wiki changes tell: a page is what
// the first of them to end since found it as, and with none since, what it
// is now.
func readPageHistoryWikiThen(
	app core.App, pageID string, now wikiDatabaseOnPage, metadata map[string]structuralBlockMetadata, at int64,
) (pageHistoryWikiThen, error) {
	own := pageHistoryOwnDatabases(metadata)
	if len(own) == 0 {
		return pageHistoryWikiThen{}, nil
	}
	for blockID, sourceID := range now.Blocks {
		if own[blockID] == sourceID {
			return pageHistoryWikiThen{Wiki: true, BlockID: blockID, SourceID: sourceID}, nil
		}
	}
	since := struct {
		Operation   string `db:"operation"`
		CreatedAt   int64  `db:"created_at"`
		CompletedAt int64  `db:"completed_at"`
	}{}
	err := app.DB().NewQuery(`
		SELECT [[operation]], [[created_at]], [[completed_at]] FROM {{leafen_wiki_mutations}}
		WHERE [[target_page_id]] = {:pageId} AND [[phase]] = 'completed' AND [[completed_at]] >= {:at}
		ORDER BY [[completed_at]] LIMIT 1
	`).Bind(dbx.Params{"pageId": pageID, "at": at}).One(&since)
	if errors.Is(err, sql.ErrNoRows) {
		return pageHistoryWikiThen{Wiki: len(now.Sources) > 0}, nil
	}
	if err != nil {
		return pageHistoryWikiThen{}, err
	}
	// Turning into a wiki, it was none until the change put its database there.
	if since.Operation != wikiOperationUndo && since.CreatedAt > at {
		return pageHistoryWikiThen{}, nil
	}
	then := pageHistoryWikiThen{Wiki: true}
	ids := workspaceExportSortedKeys(own)
	for _, blockID := range ids {
		taken, err := databaseTakenBetween(app, blockID, since.CreatedAt, since.CompletedAt)
		if err != nil {
			return pageHistoryWikiThen{}, err
		}
		if isWikiDatabaseBlockID(blockID) || taken {
			then.BlockID, then.SourceID = blockID, own[blockID]
			if taken {
				break
			}
		}
	}
	return then, nil
}

// databaseTakenBetween reports whether a database went to the trash between
// two times: an undone wiki's does within its undoing.
func databaseTakenBetween(app core.App, blockID string, from, to int64) (bool, error) {
	taken := false
	err := app.DB().NewQuery(`
		SELECT EXISTS (SELECT 1 FROM {{leafen_database_container_trash}}
			WHERE [[container_id]] = {:id} AND [[deleted_at]] >= {:from} AND [[deleted_at]] <= {:to})
	`).Bind(dbx.Params{"id": blockID, "from": from, "to": to}).Row(&taken)
	return taken, err
}

// markedWikiPageLinks are the links marked as a wiki's among blocks, by
// their block with the page each stands for.
func markedWikiPageLinks(metadata map[string]structuralBlockMetadata) map[string]string {
	links := map[string]string{}
	for id, entry := range metadata {
		pageID, _ := entry.Content["childPageId"].(string)
		marked, _ := entry.Content[wikiPageLinkMark].(bool)
		if entry.Type == graphBlockTypeLinkToPage && marked && pageID != "" {
			links[id] = pageID
		}
	}
	return links
}

// pageHistoryBlockSwap is what writing a version as the page is now does to
// a block of it: another block in its place, or none.
type pageHistoryBlockSwap struct {
	id    string
	entry structuralBlockMetadata
}

// changePageHistoryBlocks puts each block named by its ID in the place of the
// one it is named by, or takes that one out where none is given.
func changePageHistoryBlocks(
	target pageHistoryMaterializedState, metadata map[string]structuralBlockMetadata, changes map[string]pageHistoryBlockSwap,
) error {
	if len(changes) == 0 {
		return nil
	}
	orders := map[string][]string{}
	for id := range changes {
		parentID := metadata[id].ParentID
		if _, read := orders[parentID]; read {
			continue
		}
		order, err := structuralOrder(target.Structural, parentID)
		if err != nil {
			return err
		}
		kept := make([]string, 0, len(order))
		for _, blockID := range order {
			if change, changed := changes[blockID]; !changed {
				kept = append(kept, blockID)
			} else if change.id != "" {
				kept = append(kept, change.id)
			}
		}
		orders[parentID] = kept
	}
	target.Structural.Transact(func(transaction *crdt.Transaction) {
		blocks := transaction.GetMap(ygoBlockMetadataRoot)
		for _, id := range workspaceExportSortedKeys(changes) {
			change := changes[id]
			blocks.Delete(transaction, id)
			if change.id != "" {
				blocks.Set(transaction, change.id, map[string]any{
					"parentId": metadata[id].ParentID, "type": change.entry.Type, "content": change.entry.Content,
				})
			}
		}
		for parentID, order := range orders {
			array := transaction.GetArray(blockOrderRoot(parentID))
			if array.Len() > 0 {
				array.Delete(transaction, 0, array.Len())
			}
			if len(order) > 0 {
				array.Push(transaction, stringSliceAsAny(order))
			}
		}
	})
	return nil
}

// writePageHistoryAsPage writes a version's blocks as a page that is no wiki
// holds its sub-pages: each link marked as a wiki's is the block of the page
// it stands for, unless that page is gone or in another workspace. The
// wiki's database leaves the version unless it comes back with the wiki
// (keep) or stands on the page: a page that is no wiki has no use for it.
func writePageHistoryAsPage(
	app core.App, workspaceID string, target pageHistoryMaterializedState,
	now map[string]structuralBlockMetadata, then pageHistoryWikiThen, keep bool,
) error {
	metadata, err := structuralMetadata(target.Structural)
	if err != nil {
		return err
	}
	changes := map[string]pageHistoryBlockSwap{}
	links := markedWikiPageLinks(metadata)
	placed := map[string]bool{}
	for _, id := range workspaceExportSortedKeys(links) {
		pageID := links[id]
		if _, held := metadata[pageID]; held || placed[pageID] {
			changes[id] = pageHistoryBlockSwap{}
			continue
		}
		page, err := app.FindRecordById(pagesCollection, pageID)
		if err != nil {
			if err := refusedUnlessStorage(nil, err); err != nil {
				return err
			}
			continue
		}
		if page.GetString("workspace") != workspaceID {
			continue
		}
		placed[pageID] = true
		content := map[string]any{}
		if err := json.Unmarshal(childPageBlockContent(pageID), &content); err != nil {
			return err
		}
		changes[id] = pageHistoryBlockSwap{id: pageID, entry: structuralBlockMetadata{Type: graphBlockTypeChildPage, Content: content}}
	}
	if _, stands := now[then.BlockID]; then.BlockID != "" && !keep && !stands {
		changes[then.BlockID] = pageHistoryBlockSwap{}
	}
	return changePageHistoryBlocks(target, metadata, changes)
}

// writePageHistoryAsWiki writes a version's blocks as a wiki's page holds its
// pages: the block of each page at the wiki's top is a link to it marked as the
// wiki's, the one the page has now where it has one, and the line of a page
// that is elsewhere now, out of the wiki or under another page of it, leaves
// the version, that page staying where it is.
// The wiki's database stays on the page, and one of an earlier wiki of the
// page's stays off it.
func writePageHistoryAsWiki(
	app core.App, pageID string, target pageHistoryMaterializedState, now map[string]structuralBlockMetadata,
	then pageHistoryWikiThen, wiki wikiDatabaseOnPage,
) error {
	metadata, err := structuralMetadata(target.Structural)
	if err != nil {
		return err
	}
	linked := map[string]string{}
	for id, childID := range markedWikiPageLinks(now) {
		linked[childID] = id
	}
	links, held := markedWikiPageLinks(metadata), []string{}
	for _, childID := range links {
		held = append(held, childID)
	}
	for id, entry := range metadata {
		if isChildPageBlock(id, entry) {
			held = append(held, id)
		}
	}
	places, err := pageHistorySubPagePlaces(app, held)
	if err != nil {
		return err
	}
	atTop := func(id string) bool {
		place := places[id]
		_, ours := wiki.Sources[place.SourceID]
		return ours && place.ParentID == pageID
	}
	changes := map[string]pageHistoryBlockSwap{}
	stands := map[string]bool{}
	for id, childID := range links {
		if stands[childID] = atTop(childID); !stands[childID] {
			changes[id] = pageHistoryBlockSwap{}
		}
	}
	for _, id := range workspaceExportSortedKeys(metadata) {
		if _, stands := now[id]; !stands && (id == then.BlockID || isWikiDatabaseBlockID(id)) {
			changes[id] = pageHistoryBlockSwap{}
		}
		if !isChildPageBlock(id, metadata[id]) {
			continue
		}
		changes[id] = pageHistoryBlockSwap{}
		if stands[id] || !atTop(id) {
			continue
		}
		link := linked[id]
		if _, taken := metadata[link]; link == "" || taken {
			link = uuid.NewString()
		}
		changes[id] = pageHistoryBlockSwap{id: link, entry: structuralBlockMetadata{
			Type: graphBlockTypeLinkToPage, Content: map[string]any{"childPageId": id, wikiPageLinkMark: true},
		}}
	}
	if err := changePageHistoryBlocks(target, metadata, changes); err != nil {
		return err
	}
	missing := []string{}
	for blockID := range wiki.Blocks {
		if _, there := metadata[blockID]; !there {
			missing = append(missing, blockID)
		}
	}
	sort.Strings(missing)
	appendPageHistoryBlocks(target, now, missing)
	return nil
}

// appendPageHistoryBlocks puts blocks the page holds now after the version's
// last, at the top of the page.
func appendPageHistoryBlocks(target pageHistoryMaterializedState, now map[string]structuralBlockMetadata, ids []string) {
	if len(ids) == 0 {
		return
	}
	target.Structural.Transact(func(transaction *crdt.Transaction) {
		blocks := transaction.GetMap(ygoBlockMetadataRoot)
		for _, id := range ids {
			blocks.Set(transaction, id, map[string]any{"parentId": "", "type": now[id].Type, "content": now[id].Content})
		}
		transaction.GetArray(blockOrderRoot("")).Push(transaction, stringSliceAsAny(ids))
	})
}

// pageHistoryPageInWikiThen reports whether a page was one of a version's
// wiki's pages at its time, which a wiki's body may hold no link to: its
// values then were of that wiki's properties.
func pageHistoryPageInWikiThen(
	app core.App, target pageHistoryMaterializedState, then pageHistoryWikiThen, pageID string, at int64,
) (bool, error) {
	if !then.Wiki || then.SourceID == "" {
		return false, nil
	}
	values, err := pageHistoryRowValuesAt(app, pageID, at)
	if err != nil {
		return false, err
	}
	for _, property := range target.Databases[then.SourceID].Properties {
		if _, held := values[property.ID]; held {
			return true, nil
		}
	}
	return false, nil
}
