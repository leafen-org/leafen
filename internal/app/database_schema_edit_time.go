package app

import (
	"context"
	"encoding/json"
	"errors"
	"sort"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A change to a data source's properties — one added, renamed, given another
// type or settings, deleted or brought back — or to its name or icon is an
// edit of the data source and of the database that holds it as its own: its
// database, that database's child_database block and its data source take
// the change's time together, a full-page one's and an inline one's alike,
// a data source renamed or given an icon through PATCH /v1/data_sources
// too, while a row added or the page holding an inline one moves none of
// them. The database's own name or icon changed through
// PATCH /v1/databases moves none of them (notion_database_edit_times_kept.go).
// Whoever made the change last edited the block. Only a person's or a
// connection's change counts (graphChangeIsSomeones); the server's own
// writes — an import, an ID numbered, a relation mirrored — leave the times
// as they were.

// noteDatabaseSchemasEdited gives the change's time to each data source whose
// live properties the change left different on its page (capture before,
// changes after), to the databases holding it as their own and to their
// blocks; a database takes its block's last edit as its own
// (refreshDatabaseContainerPlacements), so the two are written together.
func noteDatabaseSchemasEdited(
	app core.App, capture *pageHistoryDatabaseCapture, changes pageHistoryDatabaseChanges, actorID string, at int64,
) error {
	if capture == nil || len(changes) == 0 || at < 1 {
		return nil
	}
	sources := []string{}
	for id, after := range changes {
		before, existed := capture.before[id]
		// A source made by the change has its times already; one the page no
		// longer holds is not edited here.
		if !existed || after == nil {
			continue
		}
		left, leftErr := json.Marshal(before.Properties)
		right, rightErr := json.Marshal(after.Properties)
		if leftErr != nil || rightErr != nil {
			return errors.Join(leftErr, rightErr)
		}
		if string(left) != string(right) || databaseSourceNamingEdited(before.Source, after.Source) {
			sources = append(sources, id)
		}
	}
	if len(sources) == 0 {
		return nil
	}
	sort.Strings(sources)
	encoded, err := json.Marshal(sources)
	if err != nil {
		return err
	}
	params := dbx.Params{"owner": capture.owner, "sources": string(encoded), "at": at, "actorId": actorID}
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_data_sources}} SET [[updated]] = {:at}
		WHERE +[[owner]] = {:owner} AND [[id]] IN (SELECT [[value]] FROM json_each({:sources}))
	`).Bind(params).Execute(); err != nil {
		return err
	}
	// The databases holding a source as their own, by their own membership.
	owning := `SELECT [[member]].[[container_id]] FROM {{leafen_database_container_sources}} AS [[member]]
		WHERE [[member]].[[owner]] = {:owner} AND [[member]].[[source_container_id]] = ''
			AND [[member]].[[data_source_id]] IN (SELECT [[value]] FROM json_each({:sources}))`
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_blocks}} SET [[updated]] = {:at}, [[last_edited_by]] = {:actorId}
		WHERE +[[owner]] = {:owner} AND [[id]] IN (SELECT [[container]].[[block_id]] FROM {{leafen_database_containers}} AS [[container]]
			WHERE [[container]].[[kind]] = 'source' AND [[container]].[[id]] IN (` + owning + `))
	`).Bind(params).Execute(); err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_database_containers}} SET [[updated]] = {:at}
		WHERE +[[owner]] = {:owner} AND [[kind]] = 'source' AND [[id]] IN (` + owning + `)
	`).Bind(params).Execute()
	return err
}

// databaseSourceNamingEdited says a change gave a data source another name
// (or its name another formatting) or icon.
func databaseSourceNamingEdited(before, after *pageHistoryDatabaseSource) bool {
	if before == nil || after == nil {
		return false
	}
	return before.Title != after.Title || before.TitleSpans != after.TitleSpans ||
		before.Icon != after.Icon || before.IconType != after.IconType
}

// The database's own name or icon changed through PATCH /v1/databases keeps
// its times (notion_database_edit_times_kept.go), which a source renamed with
// it would otherwise move here.
type databaseEditTimesKeptKey struct{}

func withDatabaseEditTimesKept(ctx context.Context) context.Context {
	return context.WithValue(ctx, databaseEditTimesKeptKey{}, true)
}

func databaseEditTimesKept(ctx context.Context) bool {
	kept := false
	if ctx != nil {
		kept, _ = ctx.Value(databaseEditTimesKeptKey{}).(bool)
	}
	return kept
}
