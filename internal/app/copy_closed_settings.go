package app

import (
	"encoding/json"
	"maps"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A copy holds what its maker sees of what it copies — a site's copy, what a
// visitor does — and it is its maker's own, whom no rule there keeps from it.
// So a property closed to them altogether isn't copied (copyClosedProperties),
// and what names one goes without it: a view opens without its filters, sorts
// and groups by it, a formula names it no more, and a step of a button that
// used it is one that names nothing there, which the button's settings show as
// to be chosen again. Everything else of the copy is as it was.

// copySettingsSight tells the settings a copy keeps. What a formula of it reads
// of another database is asked of whoever reads the copy, where it stands in
// the workspace of what it copies and that database is there to ask of
// (settings_closed_tables.go).
func copySettingsSight(app core.App, job storedPageDuplicationJob) *settingsSight {
	if pageDuplicationReadsAsActor(job) {
		sight := newSettingsSight(app, job.ActorID)
		if !job.crossWorkspace() {
			sight.opens = everyTableOpens
		}
		return sight
	}
	sight := newSettingsSight(app, "")
	sight.opens = func(tables []formulaTable) (map[string]bool, error) {
		closer, err := siteCopyCloser(app, job.SourcePublicLinkID)
		if err != nil {
			return nil, err
		}
		open := make(map[string]bool, len(tables))
		for _, table := range tables {
			open[table.ID] = closer()("page", table.PageID).opens()
		}
		return open, nil
	}
	return sight
}

// copyClosedProperties are the properties of a page's databases closed to
// whoever a copy is read by, and the rollups through a relation among them.
func copyClosedProperties(app core.App, job storedPageDuplicationJob, pageID string) (map[string]struct{}, error) {
	left := map[string]struct{}{}
	sight := copySettingsSight(app, job)
	if ruled, err := sight.hasRules(); err != nil || !ruled {
		return left, err
	}
	properties := []struct {
		ID     string `db:"id"`
		Type   string `db:"type"`
		Config string `db:"config"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[type]], [[config]] FROM {{leafen_database_properties}}
		WHERE [[owner]] = {:ownerId} AND [[workspace_id]] = {:workspaceId} AND [[page_id]] = {:pageId} ORDER BY [[id]]
	`).Bind(dbx.Params{"ownerId": job.sourceOwner(), "workspaceId": job.sourceWorkspace(), "pageId": pageID}).All(&properties); err != nil {
		return nil, err
	}
	for _, property := range properties {
		if closed, err := sight.propertyClosed(property.ID, unnamed); err != nil {
			return nil, err
		} else if closed {
			left[property.ID] = struct{}{}
		}
	}
	for _, property := range properties {
		if property.Type != graphValueTypeRollup || len(left) == 0 {
			continue
		}
		if config, err := decodeDatabaseComputedConfig(property.Config); err == nil {
			relationID, _, _ := config.rollupFields()
			if _, through := left[relationID]; through {
				left[property.ID] = struct{}{}
			}
		}
	}
	return left, nil
}

// copiedViewConfig is a view's settings as a copy keeps them, and whether
// anything of them stayed behind.
func (sight *settingsSight) copiedViewConfig(dataSourceID string, raw json.RawMessage) (json.RawMessage, bool, error) {
	kept := map[string]any{}
	if ruled, err := sight.hasRules(); err != nil || !ruled || json.Unmarshal(raw, &kept) != nil {
		return raw, false, err
	}
	config, uses, changed, err := sight.viewConfigByProperties(dataSourceID, kept)
	if err != nil || !uses && !changed {
		return raw, false, err
	}
	for _, by := range append([]string{"groupBy", "subGroupBy", "chartGroupBy", "chartStackBy"}, viewPropertyKeys...) {
		if closed, err := sight.propertyClosed(mapString(config, by), unnamed); err != nil {
			return raw, false, err
		} else if closed {
			delete(config, by)
		}
	}
	if group, ok := config["filterGroup"].(map[string]any); ok {
		config["filterGroup"] = viewFilterGroupWithoutEmpty(group)
	}
	encoded, err := json.Marshal(config)
	return encoded, true, err
}

// viewFilterGroupWithoutEmpty is a filter group without the groups in it that
// hold no filter.
func viewFilterGroupWithoutEmpty(group map[string]any) map[string]any {
	kept := maps.Clone(group)
	groups, _ := group["groups"].([]any)
	left := make([]any, 0, len(groups))
	for _, raw := range groups {
		if child, ok := raw.(map[string]any); ok && viewFilterGroupHolds(child) {
			left = append(left, viewFilterGroupWithoutEmpty(child))
		}
	}
	if len(left) != len(groups) {
		delete(kept, "order")
	}
	kept["groups"] = left
	return kept
}

// copiedPropertyConfig is a property's settings as a copy keeps them.
func (sight *settingsSight) copiedPropertyConfig(dataSourceID, propertyID, propertyType string, raw json.RawMessage) (json.RawMessage, error) {
	config := map[string]any{}
	if json.Unmarshal(raw, &config) != nil {
		return raw, nil
	}
	typed, noted := config[formulaTypedNamesKey]
	changed, err := sight.propertyConfig(dataSourceID, propertyID, propertyType, config)
	if err != nil || !changed {
		return raw, err
	}
	delete(config, formulaClosedReadsKey)
	if noted {
		config[formulaTypedNamesKey] = typed // The copy is read as its names were typed too.
	}
	steps, _ := config[buttonPropertyStepsKey].(map[string]any)
	copiedStepsWithoutClosed(steps, true)
	return json.Marshal(config)
}

// copiedStepsWithoutClosed puts, for each step closed to a copy's maker, one
// that names nothing there: a property of the button's page, or for a button on
// a page, a database. One closed because they may not change it is one of its
// kind with nothing set.
func copiedStepsWithoutClosed(document map[string]any, onRow bool) {
	stepsUnsetWithoutEdit(document)
	actions, _ := document["actions"].([]any)
	for index, raw := range actions {
		step, _ := raw.(map[string]any)
		if step[settingClosedKey] != true {
			continue
		}
		gone := "closed-" + mapString(step, "id")
		nothing := map[string]any{"kind": "literal", "value": nil}
		if onRow {
			actions[index] = map[string]any{"id": step["id"], "type": interactiveAutomationActionEditProperty, "target": "trigger_page",
				"propertyId": gone, "value": nothing}
		} else {
			actions[index] = map[string]any{"id": step["id"], "type": interactiveAutomationActionAddPage, "target": "database",
				"databaseId": gone, "title": ""}
		}
	}
}

// closeCopiedSteps puts the steps of the buttons among the contents of a
// page's blocks a job copies as its maker's copy keeps them.
func closeCopiedSteps(app core.App, jobID, pageID string, contents []map[string]any) error {
	var sight *settingsSight
	for _, content := range contents {
		steps, held := content[buttonBlockStepsKey].(map[string]any)
		if !held {
			continue
		}
		if sight == nil {
			job := storedPageDuplicationJob{}
			found, err := queryRow(app.DB().NewQuery(`
				SELECT [[actor_id]], [[source_public_link_id]] FROM {{leafen_page_duplication_jobs}} WHERE [[job_id]] = {:id}
				UNION ALL SELECT [[actor_id]], '' FROM {{leafen_block_move_jobs}} WHERE [[job_id]] = {:id}
			`).Bind(dbx.Params{"id": jobID}), &job.ActorID, &job.SourcePublicLinkID)
			if err != nil || !found {
				return err
			}
			sight = copySettingsSight(app, job)
		}
		if closed, err := sight.steps(steps, stepsPlace{pageID: pageID}); err != nil {
			return err
		} else if closed {
			copiedStepsWithoutClosed(steps, false)
		}
	}
	return nil
}

// rowPageBodyStepsAsCopied puts the steps of the buttons in a database page's
// body as a copy made beside it by actorID keeps them.
func rowPageBodyStepsAsCopied(app core.App, actorID, sourcePageID string) func([]newRowPageBlock) error {
	sight := newSettingsSight(app, actorID)
	return func(body []newRowPageBlock) error {
		for _, block := range body {
			steps, _ := block.Content[buttonBlockStepsKey].(map[string]any)
			if closed, err := sight.steps(steps, stepsPlace{pageID: sourcePageID}); err != nil {
				return err
			} else if closed {
				copiedStepsWithoutClosed(steps, false)
			}
		}
		return nil
	}
}

// withCopyClosed adds the properties closed to a copy's reader to those it
// leaves out.
func withCopyClosed(app core.App, job storedPageDuplicationJob, pageID string, left map[string]struct{}) (map[string]struct{}, error) {
	closed, err := copyClosedProperties(app, job, pageID)
	if err == nil {
		maps.Copy(left, closed)
	}
	return left, err
}
