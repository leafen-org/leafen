package app

import (
	"encoding/json"
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A copy of a database takes nothing in the trash, however it is made (a
// page's duplicate, a database block's
// duplicate and paste): no item, deleted property or data source in the
// trash. A data source its database keeps in the trash where it stands
// (database_source_trash_in_place.go) is not copied; the tabs the database
// keeps for it stay in the copy, linked to it as a linked view of it, and a
// database with no source of its own left is copied as a linked database of
// it. One whose views went to the trash with it leaves the copy with them,
// unless the database shows nothing else. Copied along before, the source
// came out of the trash in the copy, and one with files ended the copy, as
// its files can't be read while it is in the trash.

// databaseCopyWithoutTrashedSources rewrites the content of the database
// block sourceBlockID as its copy takes it, before what it names takes the
// copies' names: a source in the trash becomes a linked member naming this
// database, which keeps naming it (rewritePageDuplicationReferences).
func databaseCopyWithoutTrashedSources(sourceBlockID, blockType string, content map[string]any) (bool, error) {
	if blockType != graphBlockTypeInlineDatabase {
		return false, nil
	}
	encoded, err := json.Marshal(content)
	if err != nil {
		return false, err
	}
	parsed, err := parseDatabaseContainerBlockContent(encoded)
	if err != nil {
		return false, nil
	}
	trashed := slices.DeleteFunc(parsed.ownDataSourceIDs(), func(id string) bool { return !parsed.trashedInPlace(id) })
	if len(trashed) == 0 {
		return false, nil
	}
	live, linked := parsed.liveOwnDataSourceIDs(), parsed.linkedMemberList()
	gone := storedDatabaseListedSources(content, databaseTrashedWithViewsField)
	tabs := slices.DeleteFunc(slices.Clone(trashed), func(id string) bool { return slices.Contains(gone, id) })
	if len(live)+len(linked)+len(tabs) == 0 {
		tabs = trashed
	}
	for _, id := range tabs {
		linked = append(linked, databaseContainerLinkedMember{DataSourceID: id, SourceContainerID: sourceBlockID})
	}
	next := withDatabaseContainerMembers(content, live, linked)
	clear(content)
	maps.Copy(content, next)
	return true, plainDatabaseMembers(content)
}

// plainDatabaseMembers keeps a rewritten block's member lists as the plain
// values a content map holds: the copy renames what they name, and writes
// them into its page's document, which takes no typed values.
func plainDatabaseMembers(content map[string]any) error {
	for _, field := range []string{"additionalDataSourceIds", "linkedMembers", databaseTrashedSourcesField, databaseTrashedWithViewsField} {
		value, found := content[field]
		if !found {
			continue
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return err
		}
		var plain any
		if err := json.Unmarshal(encoded, &plain); err != nil {
			return err
		}
		content[field] = plain
	}
	return nil
}

// pageDuplicationDatabaseBlocks makes a window's database blocks the ones the
// copy takes: without their sources in the trash, and, into another
// workspace, with a linked database of one left behind waiting there.
func pageDuplicationDatabaseBlocks(
	app core.App, job storedPageDuplicationJob, blocks []pageDuplicationSourceBlock,
) error {
	for index := range blocks {
		if blocks[index].Type != graphBlockTypeInlineDatabase {
			continue
		}
		content := map[string]any{}
		if json.Unmarshal([]byte(blocks[index].Content), &content) != nil {
			continue
		}
		changed, err := databaseCopyWithoutTrashedSources(blocks[index].ID, blocks[index].Type, content)
		if err != nil {
			return err
		}
		if !changed {
			continue
		}
		encoded, err := json.Marshal(content)
		if err != nil {
			return err
		}
		blocks[index].Content = string(encoded)
	}
	return newPageDuplicationUnlinks(app, job).blocks(blocks)
}

// databaseCopyTrashedTabSQL holds for a view of a data source in the trash
// where it stands that its database's copy keeps as a linked view: one of the
// source's own views (or a dashboard's widget showing it) while the database
// keeps its tabs for it, or shows nothing else. view is the views table's
// alias.
func databaseCopyTrashedTabSQL(view string) string {
	source := "[[" + view + "]].[[data_source_id]]"
	return `([[` + view + `]].[[container_id]] = '' AND EXISTS (
		SELECT 1 FROM {{leafen_database_container_sources}} AS [[tab_member]]
		JOIN {{leafen_database_containers}} AS [[tab_container]]
			ON [[tab_container]].[[id]] = [[tab_member]].[[container_id]] AND [[tab_container]].[[kind]] = 'source'
		WHERE [[tab_member]].[[data_source_id]] = ` + source + ` AND [[tab_member]].[[source_container_id]] = ''
			AND ` + databaseSourceTrashedInPlaceSQL("[[tab_member]].[[data_source_id]]") + `
			AND (COALESCE(json_extract([[` + view + `]].[[config]], '$.dashboardViewId'), '') != ''
				OR NOT ` + databaseSourceGoneWithViewsSQL("[[tab_container]].[[id]]", "[[tab_member]].[[data_source_id]]") + `
				OR NOT EXISTS (
					SELECT 1 FROM {{leafen_database_container_sources}} AS [[shown_member]]
					WHERE [[shown_member]].[[container_id]] = [[tab_container]].[[id]]
						AND ([[shown_member]].[[source_container_id]] != ''
							OR NOT ` + databaseSourceGoneWithViewsSQL("[[tab_container]].[[id]]", "[[shown_member]].[[data_source_id]]") + `)
				))
	))`
}

// databaseCopyViewOwnerBlockSQL is the database block that keeps view's
// source among its own, whose copy shows a kept tab of a source in the trash.
func databaseCopyViewOwnerBlockSQL(view string) string {
	return `(SELECT [[owner_member]].[[container_id]] FROM {{leafen_database_container_sources}} AS [[owner_member]]
		JOIN {{leafen_database_containers}} AS [[owner_container]]
			ON [[owner_container]].[[id]] = [[owner_member]].[[container_id]] AND [[owner_container]].[[kind]] = 'source'
		WHERE [[owner_member]].[[data_source_id]] = [[` + view + `]].[[data_source_id]]
			AND [[owner_member]].[[source_container_id]] = '' LIMIT 1)`
}

// databaseCopyPropertySQL holds for a property a database's copy takes: of
// a source out of the trash, and not in Deleted properties.
func databaseCopyPropertySQL(property, dataSource string) string {
	return databaseSourceNotTrashedSQL(dataSource) + " AND " + databasePropertyNotTrashedSQL(property)
}

// deletedDatabaseProperties are the properties among ids in Deleted
// properties, which a copy doesn't take.
func deletedDatabaseProperties(app core.App, ids []string) ([]string, error) {
	deleted := []string{}
	if len(ids) == 0 {
		return deleted, nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	err = app.DB().NewQuery(`SELECT [[property_id]] FROM {{leafen_database_property_trash}}
		WHERE [[property_id]] IN (SELECT [[value]] FROM json_each({:ids}))`).
		Bind(dbx.Params{"ids": string(encoded)}).Column(&deleted)
	return deleted, err
}

// databaseCopyViewConfigWithoutDeleted drops from a copied view's settings
// what it is grouped or dated by that the copy doesn't take, as it sits in
// Deleted properties.
func databaseCopyViewConfigWithoutDeleted(app core.App, raw json.RawMessage) (json.RawMessage, error) {
	deleted, err := deletedDatabaseProperties(app, graphViewPropertyReferences(raw))
	if err != nil || len(deleted) == 0 {
		return raw, err
	}
	config := map[string]any{}
	if json.Unmarshal(raw, &config) != nil {
		return raw, nil
	}
	for _, key := range graphViewPropertySettingKeys {
		if value, _ := config[key].(string); slices.Contains(deleted, value) {
			delete(config, key)
		}
	}
	return json.Marshal(config)
}

// databaseCopyViewOrder is a copied database's view with the order of its rows
// naming those the copy takes alone: one in the trash, or closed to whoever
// makes the copy, has no copy to stand there, and by its own ID it would be
// told to everyone the copy opens to.
func databaseCopyViewOrder(app core.App, jobID string, config json.RawMessage) (json.RawMessage, error) {
	order := parseDatabaseNaturalOrder(string(config)).Order
	if len(order) == 0 {
		return config, nil
	}
	copied, err := pageDuplicationReferenceMappings(app, jobID, "row", order)
	if err != nil || len(copied) == len(order) {
		return config, err
	}
	return withDatabaseViewRowOrder(config, slices.DeleteFunc(slices.Clone(order), func(id string) bool {
		_, taken := copied[id]
		return !taken
	}))
}
