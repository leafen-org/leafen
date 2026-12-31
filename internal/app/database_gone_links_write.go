package app

import (
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// goneDatabaseLinksAside is what a write keeps that its writer can't see
// (database_gone_links_live.go): the members out of sight each database it
// writes already holds, taken out of the database while the write is
// checked, as its reads leave them out, and put back once it is, those not
// gone for good coming back with their database in its 30 days. A database
// the write brings back out of the trash holds what the trash kept of it
// (loadKeptDatabaseBlock), its views of those members with them.
type goneDatabaseLinksAside struct {
	held  map[string][]databaseContainerLinkedMember
	views []graphOperation
}

// authorizeLinkedDatabaseReferencesKeepingGone authorizes what a change
// links from other pages (authorizeLinkedDatabaseReferences) once the
// databases it writes have set aside their members out of sight, and admits
// the targets out of sight that its relations keep. The change's operations
// take in the views the trash kept of the databases it brings back; returning
// names in the trash those that come back under another ID.
func authorizeLinkedDatabaseReferencesKeepingGone(
	app core.App, principalID string, current pageAuthorization, pageID string, operations *[]graphOperation,
	returning map[string]string,
) (map[string]graphEntityReference, map[string]graphEntityReference, goneDatabaseLinksAside, error) {
	aside := goneDatabaseLinksAside{held: map[string][]databaseContainerLinkedMember{}}
	links := newGoneDatabaseLinks(app, current.Workspace.WorkspaceID)
	targets, kept := map[string]graphEntityReference{}, keptDatabaseLinks{}
	access := newRelationTargetPageAccess(app, principalID, current, pageID)
	for _, operation := range *operations {
		var err error
		switch {
		case operation.Kind == graphOperationKindUpsertBlock && operation.Block != nil &&
			operation.Block.Type == graphBlockTypeInlineDatabase:
			err = aside.database(links, kept, pageID, operation.Block, returning[operation.Block.ID])
		case operation.Kind == graphOperationKindUpsertProperty && operation.Property != nil:
			err = keepRelationTarget(links, access, operation.Property, targets)
		}
		if err != nil {
			return nil, nil, aside, err
		}
	}
	var err error
	if *operations, err = aside.returnViews(links, kept, *operations); err != nil {
		return nil, nil, aside, err
	}
	sources, properties, err := authorizeLinkedDatabaseReferences(app, principalID, current, pageID, *operations, kept)
	if err != nil {
		return nil, nil, aside, err
	}
	for id, reference := range targets {
		if _, admitted := sources[id]; !admitted {
			sources[id] = reference
		}
	}
	return sources, properties, aside, nil
}

// database notes the links the database held before the write and sets
// aside its members out of sight. An empty link written as it stands names
// its source still: it is refused, as a link to a source no one sees is;
// one coming out of the trash comes back an empty link.
func (aside goneDatabaseLinksAside) database(
	links *goneDatabaseLinks, kept keptDatabaseLinks, pageID string, block *graphBlock, trashID string,
) error {
	stored, found, err := loadKeptDatabaseBlock(links.app, pageID, block.ID, trashID)
	if err != nil || !found {
		return err
	}
	before := stored.content
	written, err := parseDatabaseContainerBlockContent(block.Content)
	if err != nil {
		return nil
	}
	if err := links.load(append(before.memberDataSourceIDs(), written.memberDataSourceIDs()...)); err != nil {
		return err
	}
	held := slices.DeleteFunc(before.linkedMemberList(), func(member databaseContainerLinkedMember) bool {
		return !links.gone(member.DataSourceID)
	})
	// An empty link shows its writer what it held: linked anew, it holds
	// what it is linked to alone.
	empty := len(before.ownDataSourceIDs()) == 0 && len(held) == len(before.linkedMemberList())
	if !empty || stored.returning {
		kept[block.ID] = stored
	}
	if stored.returning && !empty {
		left, err := linksLeftBefore(links, before, written)
		if err != nil {
			return err
		}
		held = append(held, left...)
	}
	if len(held) == 0 || empty {
		return nil
	}
	heldBefore := func(id string) bool {
		return slices.ContainsFunc(held, func(member databaseContainerLinkedMember) bool { return member.DataSourceID == id })
	}
	own := written.ownDataSourceIDs()
	linked := slices.DeleteFunc(written.linkedMemberList(), func(member databaseContainerLinkedMember) bool {
		return heldBefore(member.DataSourceID)
	})
	if len(own) == 0 && len(linked) == 0 {
		return nil
	}
	content := map[string]any{}
	if err := json.Unmarshal(block.Content, &content); err != nil {
		return nil
	}
	if block.Content, err = json.Marshal(withDatabaseContainerMembers(content, own, linked)); err != nil {
		return err
	}
	// Those gone for good stay gone.
	ids := make([]string, len(held))
	for index, member := range held {
		ids[index] = member.DataSourceID
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	existing := []string{}
	if err := links.app.DB().NewQuery(`
		SELECT [[id]] FROM {{leafen_data_sources}} WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))
	`).Bind(dbx.Params{"ids": string(encoded)}).Column(&existing); err != nil {
		return err
	}
	held = slices.DeleteFunc(held, func(member databaseContainerLinkedMember) bool {
		return !slices.Contains(existing, member.DataSourceID) ||
			slices.ContainsFunc(linked, func(other databaseContainerLinkedMember) bool { return other.DataSourceID == member.DataSourceID })
	})
	if len(held) > 0 {
		aside.held[block.ID] = held
	}
	return nil
}

// linksLeftBefore are the links a database coming back is written with that
// the trash keeps no more, of sources gone for good: they left it when it
// came back once before, and a person's undo, redone and undone again, writes
// it still as it first went.
func linksLeftBefore(links *goneDatabaseLinks, before, written databaseContainerBlockContent) ([]databaseContainerLinkedMember, error) {
	known, ids := before.linkedSourceContainers(), []string{}
	left := slices.DeleteFunc(written.linkedMemberList(), func(member databaseContainerLinkedMember) bool {
		_, holds := known[member.DataSourceID]
		return holds || !links.gone(member.DataSourceID)
	})
	for _, member := range left {
		ids = append(ids, member.DataSourceID)
	}
	gone, err := dataSourcesGoneForGood(links.app, links.workspaceID, ids)
	return slices.DeleteFunc(left, func(member databaseContainerLinkedMember) bool { return !gone[member.DataSourceID] }), err
}

// restore puts back the members each database set aside, and the views of
// those coming back out of the trash with it.
func (aside goneDatabaseLinksAside) restore(operations []graphOperation) []graphOperation {
	for _, operation := range operations {
		if operation.Kind != graphOperationKindUpsertBlock || operation.Block == nil || len(aside.held[operation.Block.ID]) == 0 {
			continue
		}
		written, err := parseDatabaseContainerBlockContent(operation.Block.Content)
		content := map[string]any{}
		if err != nil || json.Unmarshal(operation.Block.Content, &content) != nil {
			continue
		}
		linked := append(written.linkedMemberList(), aside.held[operation.Block.ID]...)
		if encoded, err := json.Marshal(withDatabaseContainerMembers(content, written.ownDataSourceIDs(), linked)); err == nil {
			operation.Block.Content = encoded
		}
	}
	return append(operations, aside.views...)
}

// keepRelationTarget admits the target a relation keeps as it was where its
// writer neither chose nor sees it: one out of sight, and one on a page that
// doesn't open to them, whose relation is theirs to call, place and limit as
// any property here. The other side of its pair is not (refuseClosedPairChange).
func keepRelationTarget(
	links *goneDatabaseLinks, access *relationTargetPageAccess, property *graphProperty, targets map[string]graphEntityReference,
) error {
	target := graphRelationTarget(property.Type, property.Config)
	if target == "" {
		return nil
	}
	stored := []struct {
		Type   string `db:"type"`
		Config string `db:"config"`
	}{}
	if err := links.app.DB().NewQuery(`
		SELECT [[type]], [[config]] FROM {{leafen_database_properties}}
		WHERE [[id]] = {:id} AND [[page_id]] = {:pageId} AND [[data_source_id]] = {:dataSourceId} LIMIT 1
	`).Bind(dbx.Params{"id": property.ID, "pageId": access.pageID, "dataSourceId": property.DataSourceID}).All(&stored); err != nil ||
		len(stored) == 0 || graphRelationTarget(stored[0].Type, json.RawMessage(stored[0].Config)) != target {
		return err
	}
	if err := links.load([]string{target}); err != nil {
		return err
	}
	// In its 30 days it is on its page still; gone for good, on none.
	pages := []string{}
	if err := links.app.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": target}).Column(&pages); err != nil {
		return err
	}
	reference := graphEntityReference{ID: target, Owner: access.current.Workspace.OwnerID}
	if len(pages) > 0 {
		reference.PageID = pages[0]
	}
	if !links.gone(target) {
		if len(pages) == 0 || access.readable(reference.PageID) || access.failed != nil {
			return access.failed
		}
	}
	targets[target] = reference
	return nil
}
