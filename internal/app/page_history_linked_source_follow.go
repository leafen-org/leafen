package app

import (
	"encoding/json"
	"sort"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A restored version writes the page's blocks itself, not through the
// content graph (page_history_linked_views_back.go), so its databases pass
// the step that keeps which database owns a source and the links to it
// (database_source_membership.go) as one write of the page's databases:
// before its blocks are written, a linked database it brings back, or holds
// as it stood then, links its source through the database that owns it once
// it is restored, as a change writing it would; once they are written, the
// databases on other pages linking a source it gave back to a database
// follow it (bringBackPageHistoryDatabaseBlocks). A linked view written as
// the version had it, after its source had moved to another database or
// come back under a new block, linked the source through the database it had
// left, and a linked view on another page of a source the version moved back
// kept linking it through the database it left again: each showed the
// source's rows and refused its every write ("The database to link was not
// found.").

// followPageHistoryDatabaseLinks passes the version's database blocks through
// that step as one write of them, the page's databases the version doesn't
// hold taken away by it, and writes the links it follows into the version. A
// database the version holds otherwise than the page does now that can't
// stand as the version has it (pageHistoryDatabasesStanding) keeps the
// page's database as it stands, whose sources the others are read with: a
// source the page moved to a database on another page stays there, and the
// version's links to it follow it there. Restored as the version had it, the
// database named the source as its own while another owned it, and the
// version's linked views linked it through a database that didn't.
func followPageHistoryDatabaseLinks(
	app core.App, authorization pageAuthorization, target pageHistoryMaterializedState,
) error {
	then, err := structuralMetadata(target.Structural)
	if err != nil {
		return err
	}
	rows := []struct {
		ID      string `db:"id"`
		Content string `db:"content"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[content]] FROM {{leafen_blocks}} WHERE [[page_id]]={:pageId} AND [[type]]={:type} ORDER BY [[id]]
	`).Bind(dbx.Params{"pageId": authorization.Page.Id, "type": graphBlockTypeInlineDatabase}).All(&rows); err != nil {
		return err
	}
	operations, away, now := []graphOperation{}, []string{}, map[string]string{}
	for _, row := range rows {
		now[row.ID] = row.Content
		if entry, held := then[row.ID]; !held || entry.Type != graphBlockTypeInlineDatabase {
			away = append(away, row.ID)
			operations = append(operations, graphOperation{
				Kind: graphOperationKindDeleteBlock, Deletion: &graphBlockDelete{BlockID: row.ID},
			})
		}
	}
	// Its databases own the sources they own now (page_history_source_owners.go).
	if err := keepPageHistorySourceOwners(app, authorization.Workspace.WorkspaceID, target, then, now, away); err != nil {
		return err
	}
	if then, err = structuralMetadata(target.Structural); err != nil {
		return err
	}
	ids := []string{}
	for id, entry := range then {
		if entry.Type == graphBlockTypeInlineDatabase {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	sort.Strings(ids)
	written := make(map[string]string, len(ids))
	returning := map[string]databaseContainerBlockContent{}
	for _, id := range ids {
		content, err := json.Marshal(then[id].Content)
		if err != nil {
			return err
		}
		written[id] = string(content)
		if current, found := now[id]; found && pageHistorySameJSON(current, written[id]) {
			continue
		}
		if parsed, err := parseDatabaseContainerBlockContent(content); err == nil {
			returning[id] = parsed
		}
	}
	standing, err := pageHistoryDatabasesStanding(
		app, authorization.Workspace.OwnerID, authorization.Workspace.WorkspaceID, authorization.Page.Id, returning, away,
	)
	if err != nil {
		return err
	}
	changed := map[string]map[string]any{}
	for _, id := range ids {
		content := json.RawMessage(written[id])
		if _, returns := returning[id]; returns && !standing[id] {
			current, found := now[id]
			if !found {
				// A block alone, owning nothing.
				continue
			}
			kept := map[string]any{}
			if err := json.Unmarshal([]byte(current), &kept); err != nil {
				return err
			}
			content, changed[id] = json.RawMessage(current), kept
		}
		operations = append(operations, graphOperation{Kind: graphOperationKindUpsertBlock, Block: &graphBlock{
			ID: id, Type: graphBlockTypeInlineDatabase, Content: content,
		}})
	}
	followed, err := settleDatabaseSourceMembership(
		app, target.Structural, authorization.Workspace.OwnerID, authorization.Workspace.WorkspaceID,
		authorization.Page.Id, operations, true,
	)
	if err != nil {
		return err
	}
	for _, operation := range followed {
		if operation.Kind != graphOperationKindUpsertBlock || operation.Block == nil {
			continue
		}
		before, held := written[operation.Block.ID]
		if _, asNow := changed[operation.Block.ID]; !held || !asNow && pageHistorySameJSON(before, string(operation.Block.Content)) {
			continue
		}
		content := map[string]any{}
		if err := json.Unmarshal(operation.Block.Content, &content); err != nil {
			return err
		}
		changed[operation.Block.ID] = content
	}
	if len(changed) == 0 {
		return nil
	}
	target.Structural.Transact(func(transaction *crdt.Transaction) {
		metadata := transaction.GetMap(ygoBlockMetadataRoot)
		for _, id := range ids {
			if content, follows := changed[id]; follows {
				metadata.Set(transaction, id, map[string]any{
					"parentId": then[id].ParentID, "type": then[id].Type, "content": content,
				})
			}
		}
	})
	return nil
}

// pageHistoryDatabasesStanding says which of the database blocks a restore
// writes otherwise than the page holds them can stand as their databases
// (databaseBlockCanReturn), read with each other as the restore writes them
// and without the page's databases it takes away; one that can't is read
// as the page holds it until none changes.
func pageHistoryDatabasesStanding(
	app core.App, owner, workspaceID, pageID string, returning map[string]databaseContainerBlockContent, away []string,
) (map[string]bool, error) {
	standing := make(map[string]bool, len(returning))
	for id := range returning {
		standing[id] = true
	}
	ids := make([]string, 0, len(returning))
	for id := range returning {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for changed := true; changed; {
		changed = false
		write := databasesRewritten{blocks: append([]string{}, away...), linksThen: true}
		for _, id := range ids {
			if standing[id] {
				write.blocks = append(write.blocks, id)
				write.owned = append(write.owned, returning[id].ownDataSourceIDs()...)
			}
		}
		for _, id := range ids {
			if !standing[id] {
				continue
			}
			stands, err := databaseBlockCanReturn(app, owner, workspaceID, pageID, id, returning[id], write)
			if err != nil {
				return nil, err
			}
			if !stands {
				standing[id], changed = false, true
			}
		}
	}
	return standing, nil
}
