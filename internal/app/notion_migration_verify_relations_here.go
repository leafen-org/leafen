package app

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
)

// The check's relations a run again left as they are here with nothing to tell
// whether the source or a person changed them (notion_migration_relations_here.go):
// each is named with both, while they differ, for the person to settle.
const notionMigrationVerifySetHereFix = "notion-update-page: set the relation as the source has it, if that is the one wanted"

func (v *notionMigrationVerifier) unsureRelations() error {
	rows := []struct {
		Parent string `db:"parent_source_id"`
		RowID  string `db:"native_id"`
		Title  string `db:"title"`
		State  string `db:"state"`
	}{}
	if err := v.app.DB().NewQuery(`
		SELECT [[source]].[[parent_source_id]], [[kept]].[[native_id]], COALESCE([[page]].[[title]], '') AS [[title]], [[kept]].[[state]]
		FROM {{leafen_notion_migration_ledger}} AS [[kept]]
		JOIN {{leafen_notion_import_sources}} AS [[source]] ON [[source]].[[job_id]]={:jobId} AND [[source]].[[source_id]]=[[kept]].[[source_id]] AND [[source]].[[kind]]='row'
		JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]]=[[kept]].[[native_id]]
		WHERE [[kept]].[[migration_id]]={:migrationId} AND [[kept]].[[kind]]={:kind} AND instr([[kept]].[[state]], '"unsure":')>0
		ORDER BY [[source]].[[sequence]]
	`).Bind(dbx.Params{"jobId": v.jobID, "migrationId": v.migrationID, "kind": notionMigrationLedgerRelations}).All(&rows); err != nil {
		return err
	}
	untitled := notionMigrationVerifyText[accountLanguageEn]["untitled"]
	if text := notionMigrationVerifyText[v.language]; text != nil {
		untitled = text["untitled"]
	}
	for _, row := range rows {
		kept := notionMigrationRowRelations{}
		if json.Unmarshal([]byte(row.State), &kept) != nil {
			continue
		}
		for _, propertyID := range kept.Unsure {
			var name, owner string
			// A property deleted since holds nothing to settle.
			if found, err := queryRow(v.app.DB().NewQuery(`
				SELECT [[name]], [[owner]] FROM {{leafen_database_properties}} WHERE [[id]]={:id} AND [[type]]='relation'
			`).Bind(dbx.Params{"id": propertyID}), &name, &owner); err != nil {
				return err
			} else if !found {
				continue
			}
			stands, err := loadDatabaseRelationPairTargets(v.app, owner, row.RowID, propertyID)
			if err != nil {
				return err
			}
			if notionMigrationSameRows(stands, kept.Gave[propertyID]) {
				continue
			}
			gave, err := v.relatedNames(kept.Gave[propertyID], untitled)
			if err != nil {
				return err
			}
			holds, err := v.relatedNames(stands, untitled)
			if err != nil {
				return err
			}
			v.differ(notionMigrationVerifyDifference{
				Kind: notionMigrationVerifyKindRelation, Setting: notionMigrationVerifySettingRelated, NotionID: notionMigrationVerifyDatabase(row.Parent), ID: row.RowID,
				Title: cmpOr(strings.TrimSpace(row.Title), untitled) + " · " + name, Notion: gave, Leafen: holds,
				Reason: notionMigrationVerifyKeptUnsure, Fix: notionMigrationVerifySetHereFix,
				About: notionMigrationVerifyRowNamed(row.RowID, propertyID, append(append([]string{}, kept.Gave[propertyID]...), stands...)...),
			})
		}
	}
	return nil
}

// relatedNames are the titles of related rows, in their order.
func (v *notionMigrationVerifier) relatedNames(rows []string, untitled string) (string, error) {
	names := make([]string, 0, len(rows))
	for _, id := range rows {
		var title string
		if _, err := queryRow(v.app.DB().NewQuery(`SELECT [[title]] FROM {{leafen_pages}} WHERE [[id]]={:id}`).Bind(dbx.Params{"id": id}), &title); err != nil {
			return "", err
		}
		names = append(names, cmpOr(strings.TrimSpace(title), untitled))
	}
	return notionMigrationVerifyCut(strings.Join(names, ", ")), nil
}
