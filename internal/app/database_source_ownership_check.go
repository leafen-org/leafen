package app

import (
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// databaseOwnershipCheck gathers what a write's database blocks take as they
// are written, one after another, and checks it once all are, on the
// write's final state (database_source_membership.go): a write that moves a
// source between two of its databases is the same whichever it names first,
// and two databases trading sources are one write.
type databaseOwnershipCheck struct {
	owner, workspaceID, pageID, actorID string
	// attached are the sources each database took as its own.
	attached [][2]string
	// owned are the sources the write's databases own.
	owned []string
	// gained are the sources a database took as its own, by that database.
	gained map[string]string
}

func newDatabaseOwnershipCheck(owner, workspaceID, pageID, actorID string) *databaseOwnershipCheck {
	return &databaseOwnershipCheck{
		owner: owner, workspaceID: workspaceID, pageID: pageID, actorID: actorID, gained: map[string]string{},
	}
}

// took notes a database's own sources as written, given the members it held
// before and the own sources it held before. What it links was settled as the
// write was authorized: a link to a database in the trash is one it held
// already (database_kept_links.go).
func (check *databaseOwnershipCheck) took(
	blockID string, content databaseContainerBlockContent, before, ownBefore []string,
) {
	own := content.ownDataSourceIDs()
	for _, sourceID := range own {
		if !slices.Contains(before, sourceID) {
			check.attached = append(check.attached, [2]string{blockID, sourceID})
		}
		check.owned = append(check.owned, sourceID)
		if !slices.Contains(ownBefore, sourceID) {
			check.gained[sourceID] = blockID
		}
	}
	// One it took earlier in the write and let go again took nothing.
	for _, sourceID := range ownBefore {
		if !slices.Contains(own, sourceID) && check.gained[sourceID] == blockID {
			delete(check.gained, sourceID)
		}
	}
}

// verify refuses a write that leaves a source it gave to a database in
// another in the trash, or a source owned by two databases.
func (check *databaseOwnershipCheck) verify(app core.App) error {
	for _, member := range check.attached {
		var trashed int
		if err := app.DB().NewQuery(`
			SELECT COUNT(*)
			FROM {{leafen_database_containers}} AS [[container]]
			JOIN {{leafen_database_container_sources}} AS [[membership]]
				ON [[membership]].[[container_id]] = [[container]].[[id]]
			JOIN {{leafen_database_container_trash}} AS [[trash]]
				ON [[trash]].[[container_id]] = [[container]].[[id]] AND [[trash]].[[kind]] = 'source'
			WHERE [[container]].[[kind]] = 'source' AND [[membership]].[[source_container_id]] = ''
				AND [[membership]].[[data_source_id]] = {:dataSourceId} AND [[container]].[[id]] != {:blockId}
		`).Bind(dbx.Params{"dataSourceId": member[1], "blockId": member[0]}).Row(&trashed); err != nil {
			return err
		}
		if trashed != 0 {
			return graphInputError(
				errorCodeGraphReferenceInvalid,
				"A database in trash cannot be attached to another active container.",
			)
		}
	}
	if len(check.owned) == 0 {
		return nil
	}
	encoded, err := json.Marshal(check.owned)
	if err != nil {
		return err
	}
	var shared int
	if err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM (
			SELECT [[membership]].[[data_source_id]]
			FROM {{leafen_database_container_sources}} AS [[membership]]
			JOIN {{leafen_database_containers}} AS [[container]]
				ON [[container]].[[id]] = [[membership]].[[container_id]]
			WHERE [[membership]].[[owner]] = {:owner} AND [[membership]].[[workspace_id]] = {:workspaceId}
				AND [[membership]].[[data_source_id]] IN (SELECT [[value]] FROM json_each({:owned}))
				AND [[container]].[[kind]] = 'source' AND [[membership]].[[source_container_id]] = ''
			GROUP BY [[membership]].[[data_source_id]] HAVING COUNT(DISTINCT [[container]].[[id]]) > 1
		)
	`).Bind(dbx.Params{
		"owner": check.owner, "workspaceId": check.workspaceID, "owned": string(encoded),
	}).Row(&shared); err != nil {
		return err
	}
	if shared != 0 {
		return graphInputError(errorCodeGraphReferenceInvalid, "A data source can belong to only one database.")
	}
	return nil
}

// finish checks the write, lets a deleted database it took a source of
// leave the source to the database that took it, and has the databases on
// other pages linking a source it gave to another database follow it.
func (check *databaseOwnershipCheck) finish(app core.App) error {
	if err := check.verify(app); err != nil {
		return err
	}
	if len(check.gained) == 0 {
		return nil
	}
	encoded, err := json.Marshal(check.gained)
	if err != nil {
		return err
	}
	// Those it still owns once the write is made: one written again without
	// it, or taken away, took nothing.
	held := []struct {
		DataSourceID string `db:"data_source_id"`
		ContainerID  string `db:"container_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[membership]].[[data_source_id]], [[membership]].[[container_id]]
		FROM json_each({:gained}) AS [[taken]]
		JOIN {{leafen_database_container_sources}} AS [[membership]]
			ON [[membership]].[[data_source_id]] = [[taken]].[[key]] AND [[membership]].[[container_id]] = [[taken]].[[value]]
			AND [[membership]].[[source_container_id]] = ''
		ORDER BY [[membership]].[[container_id]], [[membership]].[[data_source_id]]
	`).Bind(dbx.Params{"gained": string(encoded)}).All(&held); err != nil {
		return err
	}
	gained := make(map[string]string, len(held))
	for _, row := range held {
		gained[row.DataSourceID] = row.ContainerID
		// A database the write deleted after another took its source leaves
		// it to that one, as one deleted before it was taken does when the
		// other shows it (reviveDeletedDatabases).
		if _, err := reviveDeletedDatabases(app, check.workspaceID, row.ContainerID, []string{row.DataSourceID}); err != nil {
			return err
		}
	}
	return followGainedSourcesElsewhere(app, check.owner, check.workspaceID, check.actorID, check.pageID, gained)
}
