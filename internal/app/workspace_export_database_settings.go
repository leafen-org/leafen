package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What an archive carries of a database beside its lines' own fields, each an
// optional field an older Leafen passes over: the sprints its tasks run in
// (sprints, on the task database's data source), the trash its page's deletion
// put it in (deletedDatabase, on its first data source, whose lines were
// always carried but came back in no database and no trash, out of reach),
// and a template's schedule and its place in the trash (repeat and deletedAt,
// on the template; one in the trash came back in the menu). They come back
// with the data source's settings (workspace_import_archive_database_settings.go).

// archiveSprints is a task database's sprints: the Sprints database and the
// Sprint board made for them, the properties and views they are kept in, and
// how they go on.
type archiveSprints struct {
	SprintsDataSourceID  string                     `json:"sprintsDataSourceId"`
	BoardPageID          string                     `json:"boardPageId,omitempty"`
	TaskSprintPropertyID string                     `json:"taskSprintPropertyId"`
	SprintTasksProperty  string                     `json:"sprintTasksPropertyId"`
	StatusPropertyID     string                     `json:"statusPropertyId"`
	DatesPropertyID      string                     `json:"datesPropertyId"`
	Views                databaseSprintViews        `json:"views"`
	Settings             databaseSprintSettingsWire `json:"settings"`
	Sequence             int                        `json:"sequence"`
	NextRolloverAt       int64                      `json:"nextRolloverAt,omitzero"`
}

// archiveDeletedDatabase is a database deleted from its page, in the trash:
// its block as it was, whose content names its data sources, and its views of
// the other databases' sources it shows.
type archiveDeletedDatabase struct {
	BlockID       string              `json:"blockId"`
	ParentBlockID string              `json:"parentBlockId,omitempty"`
	Content       json.RawMessage     `json:"content"`
	Title         string              `json:"title"`
	DeletedBy     string              `json:"deletedBy,omitempty"`
	DeletedAt     int64               `json:"deletedAt"`
	ExpiresAt     int64               `json:"expiresAt"`
	Views         []graphDatabaseView `json:"views,omitempty"`
}

// archiveTemplateRepeat is a template's schedule: how many pages it made, for
// one that ends after some, whose pages they are and when the next is due.
type archiveTemplateRepeat struct {
	databaseToolbarTemplateRepeatWire
	Runs         int    `json:"runs,omitzero"`
	MadeBy       string `json:"madeBy,omitempty"`
	NextRunAt    int64  `json:"nextRunAt,omitzero"`
	PausedReason string `json:"pausedReason,omitempty"`
}

// attachWorkspaceExportDatabaseSettings gives an archive's data sources and
// templates what they have beside their lines.
func attachWorkspaceExportDatabaseSettings(app core.App, workspaceID string, items []workspaceExportInventoryItem) error {
	sources, templates := map[string]map[string]any{}, map[string]map[string]any{}
	for _, item := range items {
		switch item.Kind {
		case workspaceExportItemDataSource:
			sources[mapString(item.Value, "id")] = item.Value
		case workspaceExportItemTemplate:
			templates[mapString(item.Value, "id")] = item.Value
		}
	}
	links := newWorkspaceExportGoneLinks(app, workspaceID, true)
	if err := attachWorkspaceExportSprints(app, workspaceID, sources, links); err != nil {
		return err
	}
	if err := attachWorkspaceExportDeletedDatabases(app, workspaceID, sources, links); err != nil {
		return err
	}
	return attachWorkspaceExportTemplateStates(app, workspaceID, templates)
}

func workspaceExportItemIDs(items map[string]map[string]any) string {
	ids := make([]string, 0, len(items))
	for id := range items {
		ids = append(ids, id)
	}
	encoded, _ := json.Marshal(ids)
	return string(encoded)
}

// archiveSprintsOf is a task database's sprints as an archive carries them.
func archiveSprintsOf(stored storedDatabaseSprints) archiveSprints {
	return archiveSprints{
		SprintsDataSourceID: stored.SprintsDataSourceID, BoardPageID: stored.BoardPageID,
		TaskSprintPropertyID: stored.TaskSprintPropertyID, SprintTasksProperty: stored.SprintTasksPropertyID,
		StatusPropertyID: stored.StatusPropertyID, DatesPropertyID: stored.DatesPropertyID, Views: stored.views(),
		Settings: databaseSprintSettingsWire{
			DurationWeeks: stored.DurationWeeks, StartWeekday: stored.StartWeekday,
			IncompleteTasks: stored.IncompleteTasks, Automatic: stored.Automatic, TimeZone: stored.TimeZone,
		},
		Sequence: stored.SprintSequence, NextRolloverAt: stored.NextRolloverAt,
	}
}

// attachWorkspaceExportSprints gives a task database the sprints it runs,
// but those whose Sprints database is out of everyone's sight.
func attachWorkspaceExportSprints(
	app core.App, workspaceID string, sources map[string]map[string]any, links *workspaceExportGoneLinks,
) error {
	if len(sources) == 0 {
		return nil
	}
	running := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[data_source_id]] FROM {{leafen_database_sprints}}
		WHERE [[workspace_id]] = {:workspace} AND [[data_source_id]] IN (SELECT [[value]] FROM json_each({:ids}))
	`).Bind(dbx.Params{"workspace": workspaceID, "ids": workspaceExportItemIDs(sources)}).Column(&running); err != nil {
		return err
	}
	for _, dataSourceID := range running {
		stored, enabled, err := loadDatabaseSprints(app, dataSourceID)
		if err != nil {
			return err
		}
		if seen, err := links.sourceInSight(stored.SprintsDataSourceID); err != nil {
			return err
		} else if !enabled || !seen {
			continue
		}
		value := map[string]any{}
		if err := workspaceExportAsJSON(archiveSprintsOf(stored), &value); err != nil {
			return err
		}
		sources[dataSourceID]["sprints"] = value
	}
	return nil
}

// attachWorkspaceExportDeletedDatabases gives the first data source of a
// database in the trash of deleted databases what the trash keeps of it. One
// deleted for good is out of sight, its lines too (workspaceExportGoneLinks).
func attachWorkspaceExportDeletedDatabases(
	app core.App, workspaceID string, sources map[string]map[string]any, links *workspaceExportGoneLinks,
) error {
	if len(sources) == 0 {
		return nil
	}
	deleted := []struct {
		storedDeletedDatabase
		ParentBlockID string `db:"parent_block_id"`
		DeletedBy     string `db:"deleted_by"`
		FirstSourceID string `db:"first_source_id"`
		LinkedViews   string `db:"linked_views"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[deleted]].[[block_id]], [[deleted]].[[owner]], [[deleted]].[[workspace_id]], [[deleted]].[[page_id]],
			[[deleted]].[[data_source_ids]], [[deleted]].[[block_content]], [[deleted]].[[title]], [[deleted]].[[deleted_at]],
			[[deleted]].[[expires_at]], [[deleted]].[[parent_block_id]], [[deleted]].[[deleted_by]], [[deleted]].[[linked_views]],
			json_extract([[deleted]].[[data_source_ids]], '$[0]') AS [[first_source_id]]
		FROM {{leafen_deleted_databases}} AS [[deleted]]
		WHERE [[deleted]].[[workspace_id]] = {:workspace} AND NOT ` + deletionHeldSQL("[[deleted]].[[block_id]]") + `
			AND json_extract([[deleted]].[[data_source_ids]], '$[0]') IN (SELECT [[value]] FROM json_each({:ids}))
	`).Bind(dbx.Params{"workspace": workspaceID, "ids": workspaceExportItemIDs(sources)}).All(&deleted); err != nil {
		return err
	}
	for _, database := range deleted {
		content := map[string]any{}
		if json.Unmarshal([]byte(database.BlockContent), &content) != nil {
			continue
		}
		// What it links that is out of sight stays out, as on a page.
		next, keep, err := links.database(database.BlockID, content)
		if err != nil {
			return err
		}
		if !keep {
			continue
		}
		if next != nil {
			content = next
		}
		encoded, err := json.Marshal(content)
		if err != nil {
			return err
		}
		value := map[string]any{}
		if err := workspaceExportAsJSON(archiveDeletedDatabase{
			BlockID: database.BlockID, ParentBlockID: database.ParentBlockID, Content: encoded, Title: database.Title,
			DeletedBy: database.DeletedBy, DeletedAt: database.DeletedAt, ExpiresAt: database.ExpiresAt,
			Views: deletedDatabaseArchiveViews(database.LinkedViews, encoded),
		}, &value); err != nil {
			return err
		}
		sources[database.FirstSourceID]["deletedDatabase"] = value
	}
	return nil
}

// attachWorkspaceExportTemplateStates gives a template its schedule and, for
// one in the trash, when it went there and by whom.
func attachWorkspaceExportTemplateStates(app core.App, workspaceID string, templates map[string]map[string]any) error {
	if len(templates) == 0 {
		return nil
	}
	states := []struct {
		TemplateID   string `db:"template_id"`
		DeletedAt    string `db:"deleted_at"`
		DeletedBy    string `db:"deleted_by"`
		RepeatJSON   string `db:"repeat_json"`
		ActorID      string `db:"repeat_actor_id"`
		NextRunAt    int64  `db:"repeat_next_run_at"`
		PausedReason string `db:"repeat_paused_reason"`
		Runs         int    `db:"repeat_runs"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[template_id]], [[deleted_at]], [[deleted_by]], [[repeat_json]], [[repeat_actor_id]], [[repeat_next_run_at]],
			[[repeat_paused_reason]], [[repeat_runs]]
		FROM {{leafen_database_toolbar_template_state}}
		WHERE [[workspace_id]] = {:workspace} AND [[template_id]] IN (SELECT [[value]] FROM json_each({:ids}))
			AND ([[deleted_at]] != '' OR [[repeat_json]] != '')
	`).Bind(dbx.Params{"workspace": workspaceID, "ids": workspaceExportItemIDs(templates)}).All(&states); err != nil {
		return err
	}
	for _, state := range states {
		template := templates[state.TemplateID]
		if state.DeletedAt != "" {
			template["deletedAt"], template["deletedBy"] = state.DeletedAt, state.DeletedBy
		}
		repeat, _, reads := storedDatabaseTemplateRepeat(state.RepeatJSON)
		if !reads {
			continue
		}
		value := map[string]any{}
		if err := workspaceExportAsJSON(archiveTemplateRepeat{
			databaseToolbarTemplateRepeatWire: repeat, Runs: state.Runs, MadeBy: state.ActorID,
			NextRunAt: state.NextRunAt, PausedReason: state.PausedReason,
		}, &value); err != nil {
			return err
		}
		template["repeat"] = value
	}
	return nil
}

// sourceItemInSight says whether an archive's data source, property or
// template is of a data source in sight, and a template not deleted for good
// itself: what waits out its 30 days after that goes into no archive.
func (links *workspaceExportGoneLinks) sourceItemInSight(kind string, value map[string]any) (bool, error) {
	if !links.archive {
		return true, nil
	}
	dataSourceID := mapString(value, "dataSourceId")
	if kind == workspaceExportItemDataSource {
		dataSourceID = mapString(value, "id")
	}
	if seen, err := links.sourceInSight(dataSourceID); err != nil || !seen || kind != workspaceExportItemTemplate {
		return seen, err
	}
	held := false
	err := links.app.DB().NewQuery(`SELECT ` + deletionHeldSQL("{:id}")).Bind(dbx.Params{"id": mapString(value, "id")}).Row(&held)
	return !held, err
}
