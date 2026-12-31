package app

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/google/uuid"
)

// A server before the rules of steps changed type with their property
// (nativePropertyConversionButtonsVersion) left them as they were, and the
// record of a change is kept for its recovery alone: of one longer ago nothing
// says what a rule meant, and a button that archived what had no text went on
// archiving what has no number. The workspace's updates still say what type
// the property was and when it changed. Rules from before such a change are
// converted or marked to be chosen again as those with a record are, but for
// the names of the options it had; the values steps set stay as they are.
// One whose age nothing tells goes on.

// nativePropertyConversionButtonsVersion is the migration since which every
// change of type converts its steps.
const nativePropertyConversionButtonsVersion = 1075

// untoldTypeChanges are the changes of a property's type its updates tell, the
// oldest first, and by whom the last was made.
func untoldTypeChanges(app core.App, workspaceID, propertyID, now string) ([]typeChange, string, error) {
	lines := []struct {
		Kind    string `db:"kind"`
		ActorID string `db:"actor_id"`
		Created int64  `db:"created"`
		LastAt  int64  `db:"last_at"`
	}{}
	if err := queryAll(app.DB().NewQuery(`SELECT COALESCE(json_extract([[metadata_json]], '$.kind'), '') AS [[kind]], [[actor_id]], [[created]], [[last_at]]
		FROM {{leafen_workspace_activity}} WHERE [[workspace_id]]={:workspaceId} AND [[subject_id]]={:propertyId} AND [[subject_type]]='property'
		ORDER BY [[last_at]], [[created]], [[id]]`).Bind(dbx.Params{"workspaceId": workspaceID, "propertyId": propertyID}), &lines); err != nil {
		return nil, "", err
	}
	changes, was, seen, actorID := []typeChange{}, "", int64(0), ""
	for _, line := range lines {
		if line.Kind == "" {
			continue
		}
		if was != "" && line.Kind != was {
			changes, actorID = append(changes, typeChange{from: was, to: line.Kind, at: line.Created}), line.ActorID
		}
		was, seen = line.Kind, line.LastAt
	}
	if was != "" && was != now {
		// One no line tells came after the last.
		changes = append(changes, typeChange{from: was, to: now, at: seen})
	}
	return changes, actorID, nil
}

// untoldStepsOf prepares the conversion of the rules on a property written
// before a change of its type until then, nil where there was none.
func untoldStepsOf(app core.App, propertyID string, until int64) (*stepConversion, error) {
	place := struct {
		WorkspaceID string `db:"workspace_id"`
		PageID      string `db:"page_id"`
	}{}
	if found, err := queryOne(app.DB().NewQuery(`SELECT [[workspace_id]], [[page_id]] FROM {{leafen_database_properties}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": propertyID}), &place); err != nil || !found {
		return nil, err
	}
	property, exists, err := loadDatabasePropertyRecord(app, place.PageID, propertyID)
	if err != nil || !exists {
		return nil, err
	}
	changes, actorID, err := untoldTypeChanges(app, place.WorkspaceID, propertyID, property.Type)
	if err != nil || len(changes) == 0 || changes[0].at > until {
		return nil, err
	}
	settings := func(valueType string) map[string]any {
		_, was := databasePropertyConversionOptionTypes[valueType]
		_, is := databasePropertyConversionOptionTypes[property.Type]
		if was && is {
			// The options keep their IDs from one such type to another.
			return map[string]any{"options": property.Config["options"]}
		}
		return map[string]any{}
	}
	last := changes[len(changes)-1]
	names, namesFailed := databasePropertyConversionNamesIn(app, actorID)
	history := databasePropertyConversionHistory{own: settings(last.from), names: names, namesFailed: namesFailed,
		conversion: storedDatabasePropertyConversion{WorkspaceID: place.WorkspaceID, PageID: place.PageID, DataSourceID: property.DataSourceID,
			PropertyID: propertyID, ActorID: actorID, FromType: last.from, FromConfig: "{}", ToType: last.to, CreatedAt: last.at}}
	for _, change := range slices.Backward(changes[:len(changes)-1]) {
		history.past = append(history.past, databasePropertyConversionPast{config: settings(change.from), next: settings(change.to),
			conversion: storedDatabasePropertyConversion{FromType: change.from, ToType: change.to, CreatedAt: change.at}})
	}
	reader, err := newDatabasePropertyConversionReader(app, history, property.Config)
	if err != nil {
		return nil, err
	}
	return &stepConversion{history: history, reader: reader, settled: true, untoldUntil: until}, nil
}

// convertRulesUntold goes over the rules left from before the steps changed
// type with their property, once as the server comes up. It leaves what is
// done as it is, so the next start goes over it to no effect.
func (p *pocketBaseYgoPersistence) convertRulesUntold(ctx context.Context) error {
	since, applied, err := productMigrationAppliedAt(p.app, nativePropertyConversionButtonsVersion)
	if err != nil || !applied {
		return err
	}
	until := since.Add(-recoverableBlockTrashRetention).UnixMilli()
	readable := func(column string) string {
		return `CASE WHEN json_valid(` + column + `) THEN ` + column + ` ELSE '{}' END`
	}
	properties := []string{}
	if err := queryColumn(p.app.DB().NewQuery(`SELECT DISTINCT [[property]].[[id]] FROM (
			SELECT [[named]].[[atom]] AS [[id]] FROM {{leafen_blocks}} AS [[block]], json_tree(`+readable("[[block]].[[content]]")+`) AS [[named]]
			WHERE [[block]].[[type]]='button' AND [[block]].[[updated]]<={:since} AND [[named]].[[key]]='propertyId'
			UNION SELECT [[named]].[[atom]] FROM {{leafen_database_properties}} AS [[button]], json_tree(`+readable("[[button]].[[config]]")+`) AS [[named]]
			WHERE [[button]].[[type]]='button' AND [[button]].[[updated]]<={:since} AND [[named]].[[key]]='propertyId'
			UNION SELECT [[named]].[[atom]] FROM {{leafen_database_automation_definitions}} AS [[automation]],
				json_tree(json_array(json(`+readable("[[automation]].[[trigger_json]]")+`), json(`+readable("[[automation]].[[action_json]]")+`))) AS [[named]]
			WHERE [[automation]].[[status]]!='deleted' AND [[automation]].[[updated]]<={:since} AND [[named]].[[key]]='propertyId'
		) AS [[step]] JOIN {{leafen_database_properties}} AS [[property]] ON [[property]].[[id]]=[[step]].[[id]]
		WHERE EXISTS (SELECT 1 FROM {{leafen_workspace_activity}} AS [[line]] WHERE [[line]].[[workspace_id]]=[[property]].[[workspace_id]]
			AND [[line]].[[subject_id]]=[[property]].[[id]] AND [[line]].[[created]]<={:until} AND [[line]].[[subject_type]]='property'
			AND json_extract([[line]].[[metadata_json]], '$.kind')!=[[property]].[[type]])
		ORDER BY [[property]].[[id]]`).Bind(dbx.Params{"since": since.UnixMilli(), "until": until}).WithContext(ctx), &properties); err != nil {
		return err
	}
	failed := []error{}
	for _, propertyID := range properties {
		if err := ctx.Err(); err != nil {
			return err
		}
		yieldToPeople(ctx)
		if err := p.convertRulesOfUntold(ctx, propertyID, until); err != nil {
			failed = append(failed, fmt.Errorf("property %s: %w", propertyID, err))
		}
	}
	return errors.Join(failed...)
}

func (p *pocketBaseYgoPersistence) convertRulesOfUntold(ctx context.Context, propertyID string, until int64) error {
	steps, err := untoldStepsOf(p.app, propertyID, until)
	if err != nil || steps == nil {
		return err
	}
	conversion := steps.history.conversion
	if err := runGuardedTransaction(p.app, "automation rules left behind", func(txApp core.App) error {
		steps, err := untoldStepsOf(txApp, propertyID, until)
		if err != nil || steps == nil {
			return err
		}
		return steps.convertAutomationSteps(txApp)
	}); err != nil {
		return err
	}
	buttons, err := loadStepButtons(p.app, conversion.WorkspaceID, propertyID, "")
	if err != nil {
		return err
	}
	failed, pageID := []error{}, ""
	for _, button := range buttons {
		if button.PageID == pageID {
			continue
		}
		pageID = button.PageID
		if operations, _, err := steps.pageButtons(p.app, pageID); err != nil || len(operations) == 0 {
			failed = append(failed, err)
			continue
		}
		failed = append(failed, p.changeWithType(ctx, conversion, "property-rules-untold:"+uuid.NewString(), pageID, func(txApp core.App) ([]graphOperation, error) {
			steps, err := untoldStepsOf(txApp, propertyID, until)
			if err != nil || steps == nil {
				return nil, err
			}
			operations, _, err := steps.pageButtons(txApp, pageID)
			return operations, err
		}, func(core.App) error { return nil }))
	}
	return errors.Join(failed...)
}
