package v3

import (
	"context"
	"encoding/json"
	"slices"
	"sync"

	"leafen.org/leafen/internal/drive/dlp"
)

// Where a data protection rule holds is asked of the organization — the unit
// and the groups of a file's owner, a shared drive's unit — and kept with what
// the rule found, so that each reading of a file knows what holds for it with
// no more to ask. It is asked again of all that was found once the
// organization has changed: beside the request that changed it, and what
// changed with the server's groups and accounts by the hour's upkeep.

// protectPlaces brings the findings to the organization as it is now.
func (api *API) protectPlaces(ctx context.Context) error {
	db := api.store.DB()
	version, err := api.directory.Version(ctx)
	if err != nil {
		return err
	}
	var before string
	if err := db.QueryRowContext(ctx, `SELECT places FROM protection_state WHERE id = 1`).Scan(&before); err != nil || before == version {
		return err
	}
	rules, _, err := api.protections(ctx)
	if err != nil {
		return err
	}
	places, turns := map[string]protectedPlace{}, newPace(ctx, db, &api.requests, protectFewest, protectMost)
	for after := ""; ; {
		ids, err := idsOf(ctx, db, `SELECT DISTINCT file_id FROM protection_findings WHERE file_id > ? ORDER BY file_id LIMIT ?`, after, turns.size())
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			break
		}
		after = ids[len(ids)-1]
		if err := api.placeAgain(ctx, rules, ids, places); err != nil {
			return err
		}
		if err := turns.next(ctx); err != nil {
			return err
		}
	}
	_, err = db.ExecContext(ctx, `UPDATE protection_state SET places = ? WHERE id = 1`, version)
	return err
}

// placeAgain asks of some files whether each rule that found something in
// them holds there now, and tells of those that began to.
func (api *API) placeAgain(ctx context.Context, rules []*protectionRule, ids []string, places map[string]protectedPlace) error {
	units, err := api.directory.Units(ctx)
	if err != nil {
		return err
	}
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	type finding struct {
		item        file
		rule        *protectionRule
		finds       []dlp.Find
		holds, told bool
	}
	var all []finding
	rows, err := tx.QueryContext(ctx, `SELECT g.file_id, g.rule_id, g.holds, g.told, g.found, f.name, f.mime_type, f.owner_id, f.drive_id FROM protection_findings g JOIN files f ON f.id = g.file_id
		WHERE g.file_id IN (SELECT value FROM json_each(?))`, listed(ids))
	if err != nil {
		return err
	}
	for rows.Next() {
		var one finding
		var id, found string
		if err := rows.Scan(&one.item.ID, &id, &one.holds, &one.told, &found, &one.item.Name, &one.item.MimeType, &one.item.Owner, &one.item.Drive); err != nil {
			rows.Close()
			return err
		}
		if at := slices.IndexFunc(rules, func(rule *protectionRule) bool { return rule.ID == id }); at >= 0 {
			one.rule = rules[at]
			_ = json.Unmarshal([]byte(found), &one.finds)
			all = append(all, one)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	active := slices.DeleteFunc(slices.Clone(rules), func(rule *protectionRule) bool { return rule.State != ruleActive })
	administrators := sync.OnceValues(func() ([]string, error) { return api.administrators(ctx, tx) })
	for _, one := range all {
		// One place for all of a person's files, and all of a shared drive's.
		key := one.item.Owner.String + "/" + one.item.Drive.String
		place, asked := places[key]
		if !asked {
			if place, err = api.placeOf(ctx, tx, &one.item); err != nil {
				return err
			}
			places[key] = place
		}
		holds := one.rule.holds(units, place)
		if holds == one.holds {
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE protection_findings SET holds = ?, told = told OR ? WHERE file_id = ? AND rule_id = ?`,
			holds, holds, one.item.ID, one.rule.ID); err != nil {
			return err
		}
		if holds && !one.told {
			if err := api.tellFound(ctx, tx, one.rule, &one.item, one.finds, true, administrators); err != nil {
				return err
			}
		}
		if err := api.labelBy(ctx, tx, active, &one.item); err != nil {
			return err
		}
	}
	return tx.Commit()
}
