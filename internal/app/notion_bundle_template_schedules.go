package app

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
)

// templates gives the moved templates their schedules, as a file's import
// does: the pages are the person's who moved them, the next at the
// schedule's first time from now. A schedule set here since stays.
func (mover *notionBundleMover) templates() error {
	names := mover.names
	stored := []struct {
		TemplateID   string `db:"template_id"`
		RepeatJSON   string `db:"repeat_json"`
		PausedReason string `db:"repeat_paused_reason"`
		Runs         int    `db:"repeat_runs"`
	}{}
	if err := names.app.DB().NewQuery(`
		SELECT [[template_id]], [[repeat_json]], [[repeat_paused_reason]], [[repeat_runs]] FROM {{leafen_database_toolbar_template_state}}
		WHERE [[workspace_id]] = {:workspace} AND [[deleted_at]] = '' ORDER BY [[template_id]]
	`).Bind(dbx.Params{"workspace": names.ids.stagingID}).All(&stored); err != nil {
		return err
	}
	for _, template := range stored {
		native, err := names.template(template.TemplateID)
		if err != nil {
			return err
		}
		if native == "" {
			continue
		}
		here := struct {
			DataSourceID string `db:"data_source_id"`
			PageID       string `db:"page_id"`
			RepeatJSON   string `db:"repeat_json"`
			DeletedAt    string `db:"deleted_at"`
		}{}
		if err := names.app.DB().NewQuery(`
			SELECT [[template]].[[data_source_id]], [[template]].[[page_id]], COALESCE([[state]].[[repeat_json]], '') AS [[repeat_json]],
				COALESCE([[state]].[[deleted_at]], '') AS [[deleted_at]]
			FROM {{leafen_database_templates}} AS [[template]]
			LEFT JOIN {{leafen_database_toolbar_template_state}} AS [[state]] ON [[state]].[[template_id]] = [[template]].[[id]]
			WHERE [[template]].[[id]] = {:id}
		`).Bind(dbx.Params{"id": native}).One(&here); storageFailure(err) {
			return err
		} else if err != nil || here.DeletedAt != "" {
			continue
		}
		shown, err := names.shown(notionObjectIdentityRowPage, template.TemplateID)
		if err != nil {
			return err
		}
		version := notionBundleSettingVersion{ids: names.ids, key: "template-repeat:" + shown}
		last, err := version.last()
		if err != nil {
			return err
		}
		if here.RepeatJSON == template.RepeatJSON || last == "" && here.RepeatJSON != "" || last != "" && notionBundleSettingHash(here.RepeatJSON) != last {
			continue
		}
		if strings.TrimSpace(template.RepeatJSON) == "" {
			// The bundle's stopped repeating.
			if _, err := names.app.DB().NewQuery(`UPDATE {{leafen_database_toolbar_template_state}} SET [[authority_revision]] = [[authority_revision]] + 1,
				[[repeat_json]] = '', [[repeat_actor_id]] = '', [[repeat_next_run_at]] = 0, [[repeat_paused_reason]] = '', [[repeat_runs]] = 0
				WHERE [[template_id]] = {:id}`).Bind(dbx.Params{"id": native}).Execute(); err != nil {
				return err
			}
		} else {
			repeat := archiveTemplateRepeat{Runs: template.Runs, PausedReason: template.PausedReason}
			if json.Unmarshal([]byte(template.RepeatJSON), &repeat.databaseToolbarTemplateRepeatWire) != nil {
				continue
			}
			if _, err := publishWorkspaceArchiveTemplateStatus(names.app, workspaceImportSettingsPlace{
				authorization: mover.authorization, sourceID: here.DataSourceID, pageID: here.PageID, now: mover.now,
			}, workspaceImportStagedTemplateStatus{ID: native, Repeat: &repeat}); err != nil {
				return err
			}
		}
		if err := version.keep(notionBundleSettingHash(template.RepeatJSON), mover.now); err != nil {
			return err
		}
	}
	return nil
}
