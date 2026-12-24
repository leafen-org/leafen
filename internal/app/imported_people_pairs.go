package app

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What an imported person is in a workspace, once someone mapped them on the
// imported people screen or through its API (imported_people_mapping.go), or
// a migration's plan invited them (imported_people_invited.go):
// kept by the ID their values hold, so a Notion migration's run again maps
// the people it brings by it too — a row Notion added or changed since names
// the member they were mapped to, not the Notion person again (2026-12-01:
// an outside tester mapped a person after the move, and the rows a run again
// brought named the Notion person, unreadable through the API until mapped
// once more). It is the latest word on that person: it stands over what the
// migration's plan says of them, until the plan says something new of them
// (forgetImportedPeoplePairs). One whose member left the workspace, or whose
// invitation is gone, is passed by, the plan's choice standing.

const importedPeoplePairsTable = "leafen_imported_people_pairs"

func ensureNativeImportedPeoplePairsSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`CREATE TABLE {{leafen_imported_people_pairs}} (
		[[workspace_id]] TEXT NOT NULL REFERENCES {{leafen_workspaces}} ([[id]]) ON DELETE CASCADE,
		[[source_id]] TEXT NOT NULL CHECK (length([[source_id]]) BETWEEN 2 AND 255),
		[[target_id]] TEXT NOT NULL CHECK (length([[target_id]]) BETWEEN 1 AND 255),
		[[mapped_at]] INTEGER NOT NULL CHECK ([[mapped_at]] > 0),
		PRIMARY KEY ([[workspace_id]], [[source_id]])
	)`).Execute(); err != nil {
		return err
	}
	if err := trackInstanceProductExportSourceRevisions(app, importedPeoplePairsTable); err != nil {
		return err
	}
	// The mappings made on the screen before it are kept as they were last
	// made, so far as their jobs are still kept; a Notion migration's own
	// people step (notion-migration-…) is its plan's word, not one of them.
	if _, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_imported_people_pairs}} ([[workspace_id]],[[source_id]],[[target_id]],[[mapped_at]])
		SELECT [[job]].[[workspace_id]], [[pair]].[[key]], [[pair]].[[value]], [[job]].[[completed_at]]
		FROM {{leafen_imported_people_mapping_jobs}} AS [[job]], json_each([[job]].[[mappings_json]]) AS [[pair]]
		WHERE [[job]].[[status]]='completed' AND [[job]].[[completed_at]]>0
			AND substr([[job]].[[request_id]], 1, 17)<>'notion-migration-'
			AND [[pair]].[[type]]='text' AND [[pair]].[[value]]<>{:cleared}
			AND length([[pair]].[[key]]) BETWEEN 2 AND 255 AND length([[pair]].[[value]]) BETWEEN 1 AND 255
			AND EXISTS (SELECT 1 FROM {{leafen_workspaces}} WHERE [[id]]=[[job]].[[workspace_id]])
		ON CONFLICT ([[workspace_id]],[[source_id]]) DO UPDATE SET
			[[target_id]]=excluded.[[target_id]],[[mapped_at]]=excluded.[[mapped_at]]
		WHERE excluded.[[mapped_at]]>=[[mapped_at]]
	`).Bind(dbx.Params{"cleared": importedPeopleCleared}).Execute(); err != nil {
		return err
	}
	return validateNativeImportedPeoplePairsSchema(app)
}

func validateNativeImportedPeoplePairsSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_imported_people_pairs')
		WHERE [[name]] IN ('workspace_id', 'source_id', 'target_id', 'mapped_at') AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 4 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}

// rememberImportedPeoplePairs keeps what a mapping made each imported person.
func rememberImportedPeoplePairs(app core.App, workspaceID string, mappings map[string]string) error {
	return keepImportedPeoplePairs(app, workspaceID, mappings, time.Now().UTC().UnixMilli())
}

// keepImportedPeoplePairs keeps the pairs, over any made by before (in
// milliseconds). Whom one names by an invitation and is here already is
// turned once more, for what they made (endPeopleValueInvitee).
func keepImportedPeoplePairs(app core.App, workspaceID string, mappings map[string]string, before int64) error {
	now := time.Now().UTC().UnixMilli()
	return app.RunInTransaction(func(txApp core.App) error {
		for sourceID, targetID := range mappings {
			sourceID, targetID = strings.TrimSpace(sourceID), strings.TrimSpace(targetID)
			if !validImportedPeopleSourceID(sourceID) || targetID == "" || targetID == importedPeopleCleared {
				continue
			}
			if _, err := txApp.DB().NewQuery(`
				INSERT INTO {{leafen_imported_people_pairs}} ([[workspace_id]],[[source_id]],[[target_id]],[[mapped_at]])
				VALUES ({:workspaceId},{:sourceId},{:targetId},{:now})
				ON CONFLICT ([[workspace_id]],[[source_id]]) DO UPDATE SET
					[[target_id]]=excluded.[[target_id]],[[mapped_at]]=excluded.[[mapped_at]]
				WHERE [[mapped_at]]<={:before}
			`).Bind(dbx.Params{"workspaceId": workspaceID, "sourceId": sourceID, "targetId": targetID, "now": now, "before": before}).Execute(); err != nil {
				return err
			}
		}
		return turnInviteesNamedAgain(txApp, workspaceID, importedPeopleInviteesNamed(mappings)...)
	})
}

// forgetImportedPeoplePairs lets a migration plan's new word on these Notion
// people stand over a mapping made before it.
func forgetImportedPeoplePairs(app core.App, workspaceID string, notionUserIDs []string) error {
	sources := make([]string, 0, len(notionUserIDs))
	for _, id := range notionUserIDs {
		if id = canonicalNotionID(id); id != "" {
			sources = append(sources, notionMigrationKeptID(id))
		}
	}
	if len(sources) == 0 {
		return nil
	}
	encoded, err := json.Marshal(sources)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		DELETE FROM {{leafen_imported_people_pairs}}
		WHERE [[workspace_id]]={:workspaceId} AND [[source_id]] IN (SELECT [[value]] FROM json_each({:sources}))
	`).Bind(dbx.Params{"workspaceId": workspaceID, "sources": string(encoded)}).Execute()
	return err
}

// rememberedNotionPeoplePairs is what the workspace's mappings made each
// Notion person, by their Notion ID as canonicalNotionID writes it, and each
// stand-in by theirs (notionMigrationKeptPersonID), as a run
// that began at before (in milliseconds; 0 for now) reads it throughout:
// those still the workspace's member or invitee, as a mapping takes them
// (validateImportedPeopleTargets).
func rememberedNotionPeoplePairs(app core.App, workspaceID string, before int64) (map[string]string, error) {
	if before <= 0 {
		before = time.Now().UTC().UnixMilli()
	}
	rows := []struct {
		SourceID string `db:"source_id"`
		TargetID string `db:"target_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[source_id]],[[target_id]] FROM {{leafen_imported_people_pairs}}
		WHERE [[workspace_id]]={:workspaceId} AND [[mapped_at]]<={:before}
			AND (substr([[source_id]], 1, length({:prefix}))={:prefix} OR substr([[source_id]], 1, length({:standIn}))={:standIn})
		ORDER BY [[source_id]]
	`).Bind(dbx.Params{"workspaceId": workspaceID, "prefix": importedPeopleSourcePrefix, "standIn": workspaceImportPersonPrefix,
		"before": before}).All(&rows); err != nil {
		return nil, err
	}
	pairs := map[string]string{}
	if len(rows) == 0 {
		return pairs, nil
	}
	targets := make([]string, 0, len(rows))
	for _, row := range rows {
		targets = append(targets, row.TargetID)
	}
	invitees, err := loadPeopleValueInvitees(app, workspaceID, targets)
	if err != nil {
		return nil, err
	}
	for _, invitee := range invitees {
		if invitee.AccountID != "" {
			targets = append(targets, invitee.AccountID)
		}
	}
	eligible, err := eligibleImportedPeopleTargets(app, workspaceID, targets)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		invitee, invited := invitees[row.TargetID]
		if eligible[row.TargetID] || invited && (invitee.AccountID == "" || eligible[invitee.AccountID]) {
			if person, kept := notionMigrationKeptPersonID(row.SourceID); kept {
				pairs[person] = row.TargetID
			}
		}
	}
	return pairs, nil
}
