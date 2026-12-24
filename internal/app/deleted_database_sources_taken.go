package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database in the trash of deleted databases (deleted_databases.go) may
// own sources another database takes meanwhile: a change that deletes it and
// gives one of its sources to another database on the page, in either order,
// or a block that shows one of them again. The database that takes a source
// shows it from then on; the deleted one leaves it to that database and stays
// in the trash with the rest, its block listing only them, so that it comes
// back with them and its rows. Before, the whole deleted database left the
// trash: its other sources were in no database and no trash, and nothing
// reached their rows again. Which database owns a source changes in the one
// step of database_source_membership.go; this is that step's leaving a source
// by a database in the trash.

//
// A block may also name a source that isn't its database's: one gone for
// good, or one another database on the page owns, as the block a database
// left behind when it was taken out of the trash beside it, half back
// (database_half_back.go). The trash keeps none of these with it: kept, a
// source another database shows left that one's page at the end of the
// deleted one's days, its rows with it, and one gone had the whole refused
// when it was taken out.

// deletedDatabaseSourcesToKeep are those of the sources a database's block
// names that go to the trash with it.
func deletedDatabaseSourcesToKeep(app core.App, blockID string, named []string) ([]string, error) {
	encoded, err := json.Marshal(named)
	if err != nil {
		return nil, err
	}
	kept := []string{}
	err = app.DB().NewQuery(`
		SELECT [[source]].[[id]] FROM json_each({:named}) AS [[named]]
		CROSS JOIN {{leafen_data_sources}} AS [[source]] ON [[source]].[[id]] = [[named]].[[value]]
		WHERE NOT EXISTS (SELECT 1 FROM {{leafen_database_container_sources}} AS [[member]]
			WHERE [[member]].[[owner]] = [[source]].[[owner]] AND [[member]].[[workspace_id]] = [[source]].[[workspace_id]]
				AND [[member]].[[data_source_id]] = [[source]].[[id]] AND +[[member]].[[source_container_id]] = ''
				AND [[member]].[[container_id]] != {:blockId} AND [[member]].[[page_id]] = [[source]].[[page_id]])
		ORDER BY [[named]].[[key]]
	`).Bind(dbx.Params{"named": string(encoded), "blockId": blockID}).Column(&kept)
	return kept, err
}

// settleDeletedDatabaseSources has a deleted database's record keep only the
// sources that are its own to keep, and says whether it is in the trash
// still: one left with none goes out of it, as nothing of it is there.
func settleDeletedDatabaseSources(app core.App, blockID string) (storedDeletedDatabase, bool, error) {
	stored, members := storedDeletedDatabase{}, []string{}
	load := func() (bool, error) {
		return queryOne(app.DB().NewQuery(`
			SELECT [[block_id]],[[owner]],[[workspace_id]],[[page_id]],[[data_source_ids]],[[block_content]],[[title]],
				[[deleted_at]],[[expires_at]]
			FROM {{leafen_deleted_databases}} WHERE [[block_id]]={:id}
		`).Bind(dbx.Params{"id": blockID}), &stored)
	}
	if found, err := load(); err != nil || !found {
		return stored, false, err
	}
	if err := json.Unmarshal([]byte(stored.DataSourceIDs), &members); err != nil {
		return stored, false, err
	}
	kept, err := deletedDatabaseSourcesToKeep(app, blockID, members)
	if err != nil || len(kept) == len(members) {
		return stored, true, err
	}
	leaving := slices.DeleteFunc(slices.Clone(members), func(id string) bool { return slices.Contains(kept, id) })
	if left, err := leaveDeletedDatabaseSources(app, stored, leaving); err != nil {
		return stored, false, err
	} else if left {
		if err := unfenceSourcesPages(app, stored, leaving); err != nil {
			return stored, false, err
		}
		_, err := load()
		return stored, true, err
	}
	if _, err := app.DB().NewQuery(`DELETE FROM {{leafen_deleted_databases}} WHERE [[block_id]]={:id}`).
		Bind(dbx.Params{"id": blockID}).Execute(); err != nil {
		return stored, false, err
	}
	if err := endPageDeletionHold(app, stored.WorkspaceID, blockID); err != nil {
		return stored, false, err
	}
	return stored, false, dropDeletedDatabasePublicID(app, stored.WorkspaceID, blockID)
}

// unfenceSourcesPages lets go of the pages of the items of sources that leave
// a deleted database in its 30 days after a deletion for good.
func unfenceSourcesPages(app core.App, stored storedDeletedDatabase, sources []string) error {
	encoded, err := json.Marshal(sources)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_pages}} SET [[deletion_job_id]] = ''
		WHERE [[workspace]] = {:workspaceId} AND ` + partialIndexKey(`[[deletion_job_id]]`, `={:fence}`) + `
			AND [[id]] IN (` + heldDatabasePagesSQL + `)
	`).Bind(dbx.Params{
		"workspaceId": stored.WorkspaceID, "fence": pageDeletionFence(stored.BlockID), "sources": string(encoded),
	}).Execute()
	return err
}

// leaveDeletedDatabaseSources has a deleted database leave the sources a
// block shows to it and keep the rest, and tells whether it kept any; one it
// kept none of goes out of the trash whole, as its caller has it.
func leaveDeletedDatabaseSources(app core.App, stored storedDeletedDatabase, shown []string) (bool, error) {
	members := []string{}
	if err := json.Unmarshal([]byte(stored.DataSourceIDs), &members); err != nil {
		return false, err
	}
	kept := slices.DeleteFunc(slices.Clone(members), func(id string) bool { return slices.Contains(shown, id) })
	if len(kept) == 0 {
		return false, nil
	}
	if len(kept) == len(members) {
		return true, nil
	}
	encoded, err := deletedDatabaseContentShowing(app, stored, kept)
	if err != nil {
		return false, err
	}
	// It goes by its first source's name, as one deleted is recorded.
	title := stored.Title
	if kept[0] != members[0] {
		err := app.DB().NewQuery(`SELECT [[title]] FROM {{leafen_data_sources}} WHERE [[id]]={:id}`).
			Bind(dbx.Params{"id": kept[0]}).Row(&title)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return false, err
		}
	}
	keptIDs, err := json.Marshal(kept)
	if err != nil {
		return false, err
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_deleted_databases}} SET [[data_source_ids]]={:members}, [[block_content]]={:content}, [[title]]={:title}
		WHERE [[block_id]]={:id}
	`).Bind(dbx.Params{
		"id": stored.BlockID, "members": string(keptIDs), "content": encoded, "title": title,
	}).Execute()
	return err == nil, err
}

// deletedDatabaseContentShowing is a deleted database's block content with
// these of its own sources, on a view it shows.
func deletedDatabaseContentShowing(app core.App, stored storedDeletedDatabase, own []string) (string, error) {
	content := map[string]any{}
	if err := json.Unmarshal([]byte(stored.BlockContent), &content); err != nil {
		return "", err
	}
	parsed, err := parseDatabaseContainerBlockContent(json.RawMessage(stored.BlockContent))
	if err != nil {
		return "", err
	}
	next := withDatabaseContainerMembers(content, own, parsed.linkedMemberList())
	if err := selectDeletedDatabaseShownView(app, stored, next); err != nil {
		return "", err
	}
	encoded, err := json.Marshal(next)
	return string(encoded), err
}

// deletedDatabaseBlockShowingView is a deleted database's block content as it
// comes back, showing its first view where it names none: one a file carried
// without the database whose tab it had open.
func deletedDatabaseBlockShowingView(app core.App, stored storedDeletedDatabase) (json.RawMessage, error) {
	kept := json.RawMessage(stored.BlockContent)
	parsed, err := parseDatabaseContainerBlockContent(kept)
	if err != nil || parsed.ViewID != "" {
		return kept, nil
	}
	content := map[string]any{}
	if err := json.Unmarshal(kept, &content); err != nil {
		return nil, err
	}
	if err := selectDeletedDatabaseShownView(app, stored, content); err != nil {
		return nil, err
	}
	return json.Marshal(content)
}

// selectDeletedDatabaseShownView has the deleted database's block select its
// first view, by position, when the view it selected belongs to a source it
// left: brought back selecting it, its block would be refused.
func selectDeletedDatabaseShownView(app core.App, stored storedDeletedDatabase, content map[string]any) error {
	encoded, err := json.Marshal(content)
	if err != nil {
		return err
	}
	parsed, err := parseDatabaseContainerBlockContent(encoded)
	if err != nil {
		return err
	}
	views := []graphEntityReference{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[owner]], [[page_id]], [[data_source_id]], [[container_id]], [[type]], [[config]]
		FROM {{leafen_database_views}} WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId}
		ORDER BY [[position]], [[id]]
	`).Bind(dbx.Params{"owner": stored.Owner, "pageId": stored.PageID}).All(&views); err != nil {
		return err
	}
	first := ""
	for _, view := range views {
		if !graphViewShownByContainer(view, stored.BlockID, stored.PageID, parsed) {
			continue
		}
		if view.ID == parsed.ViewID {
			return nil
		}
		if first == "" {
			first = view.ID
		}
	}
	if first != "" {
		content["viewId"] = first
	}
	return nil
}
