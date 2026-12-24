package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/google/uuid"
)

// What an archive carries of a database beside its lines' own fields
// (workspace_export_database_settings.go) comes back as its pages are let out
// of the import, when every database, view, page and template it names is in:
// a task database's sprints, a deleted database's place in the trash, and the
// schedules of its templates and which of them are in the trash. A bundle's
// move into a workspace with pages brings the first and the last the same
// way (notion_bundle_settings.go).

const (
	workspaceImportLeftOutSprints = "sprints"
	workspaceImportLeftOutRepeat  = "repeat"
)

// workspaceImportStagedDatabaseSettings are an imported data source's, by
// their imported names.
type workspaceImportStagedDatabaseSettings struct {
	Sprints *archiveSprints `json:"sprints,omitempty"`
	// SprintsRefused is why its sprints name what the archive doesn't hold.
	SprintsRefused string                                `json:"sprintsRefused,omitempty"`
	Deleted        *archiveDeletedDatabase               `json:"deletedDatabase,omitempty"`
	Templates      []workspaceImportStagedTemplateStatus `json:"templates,omitempty"`
}

// workspaceImportStagedTemplateStatus is an imported template's schedule and
// when it went to the trash, by whom: accounts here, "" for the importer.
type workspaceImportStagedTemplateStatus struct {
	ID        string                 `json:"id"`
	DeletedAt string                 `json:"deletedAt,omitempty"`
	DeletedBy string                 `json:"deletedBy,omitempty"`
	Repeat    *archiveTemplateRepeat `json:"repeat,omitempty"`
	// Unread says the archive gave it a schedule that doesn't read as one.
	Unread bool `json:"unread,omitzero"`
}

func (settings workspaceImportStagedDatabaseSettings) none() bool {
	return settings.Sprints == nil && settings.SprintsRefused == "" && settings.Deleted == nil && len(settings.Templates) == 0
}

// workspaceImportArchiveDatabaseSettings names what an archived data source's
// settings name by the imported ones.
func workspaceImportArchiveDatabaseSettings(db *sql.DB, value archiveDataSourceValue) (workspaceImportStagedDatabaseSettings, error) {
	settings := workspaceImportStagedDatabaseSettings{}
	if len(value.Sprints) > 0 && string(value.Sprints) != "null" {
		sprints := archiveSprints{}
		if json.Unmarshal(value.Sprints, &sprints) != nil {
			settings.SprintsRefused = workspaceImportLeftOutUnread
		} else if named, err := workspaceImportArchiveSprints(db, sprints); err != nil {
			return settings, err
		} else if named == nil {
			settings.SprintsRefused = workspaceImportLeftOutUnread
		} else {
			settings.Sprints = named
		}
	}
	if len(value.DeletedDatabase) > 0 && string(value.DeletedDatabase) != "null" {
		deleted, err := workspaceImportArchiveDeletedDatabase(db, value.DeletedDatabase)
		if err != nil {
			return settings, err
		}
		settings.Deleted = deleted
	}
	templates, err := workspaceImportArchiveTemplateStates(db, value.PageID, value.ID)
	settings.Templates = templates
	return settings, err
}

// workspaceImportArchiveSprints names a task database's sprints by the
// imported ones; nil when the Sprints database or a property they are kept in
// isn't in the archive. A Sprint board or a view that isn't, as one deleted
// since, has no name.
func workspaceImportArchiveSprints(db *sql.DB, sprints archiveSprints) (*archiveSprints, error) {
	for _, name := range []struct {
		id   *string
		kind string
		must bool
	}{
		{&sprints.SprintsDataSourceID, workspaceExportItemDataSource, true},
		{&sprints.TaskSprintPropertyID, workspaceExportItemProperty, true},
		{&sprints.SprintTasksProperty, workspaceExportItemProperty, true},
		{&sprints.StatusPropertyID, workspaceExportItemProperty, true},
		{&sprints.DatesPropertyID, workspaceExportItemProperty, true},
		{&sprints.BoardPageID, workspaceExportItemPage, false},
		{&sprints.Views.Current, workspaceExportItemView, false},
		{&sprints.Views.Planning, workspaceExportItemView, false},
		{&sprints.Views.Backlog, workspaceExportItemView, false},
		{&sprints.Views.All, workspaceExportItemView, false},
		{&sprints.Views.Timeline, workspaceExportItemView, false},
	} {
		target, err := workspaceImportArchiveHeldName(db, name.kind, *name.id)
		if err != nil {
			return nil, err
		}
		if target == "" && name.must {
			return nil, nil
		}
		*name.id = target
	}
	managed := []string{}
	for _, view := range sprints.Views.Managed {
		target, err := workspaceImportArchiveHeldName(db, workspaceExportItemView, view)
		if err != nil {
			return nil, err
		}
		if target != "" {
			managed = append(managed, target)
		}
	}
	sprints.Views.Managed = managed
	return &sprints, nil
}

// workspaceImportArchiveDeletedDatabase is a deleted database by the imported
// names; nil for one whose block doesn't read, whose data sources then come
// back in the trash each on its own (keepOrphanDataSourcesInTrash).
func workspaceImportArchiveDeletedDatabase(db *sql.DB, raw json.RawMessage) (*archiveDeletedDatabase, error) {
	deleted, content := archiveDeletedDatabase{}, any(nil)
	if json.Unmarshal(raw, &deleted) != nil || deleted.BlockID == "" || len(deleted.BlockID) > maxGraphIdentifierLength ||
		deleted.DeletedAt < 0 || deleted.ExpiresAt < 0 || json.Unmarshal(deleted.Content, &content) != nil ||
		validateDatabaseContainerBlockShape(deleted.Content) != nil {
		return nil, nil
	}
	named, err := rewriteWorkspaceImportArchiveValue(db, "", content)
	if err != nil {
		if workspaceImportRefusal(err) != nil {
			return nil, nil
		}
		return nil, err
	}
	if deleted.Content, err = json.Marshal(named); err != nil {
		return nil, workspaceImportInputError()
	}
	if deleted.ParentBlockID, err = workspaceImportArchiveHeldName(db, workspaceExportItemBlock, deleted.ParentBlockID); err != nil {
		return nil, err
	}
	// One staged by a server that gave its block no name takes one of its own.
	name, err := workspaceImportArchiveHeldName(db, workspaceExportItemBlock, deleted.BlockID)
	if err != nil {
		return nil, err
	}
	deleted.BlockID = firstNonempty(name, uuid.NewString())
	if deleted.DeletedBy, err = workspaceImportArchiveAccount(db, deleted.DeletedBy); err != nil {
		return nil, err
	}
	if deleted.Views, err = workspaceImportArchiveDeletedViews(db, deleted.Views); err != nil {
		return nil, err
	}
	return &deleted, nil
}

// workspaceImportArchiveTemplateStates are the schedules of a data source's
// archived templates, and which of them are in the trash.
func workspaceImportArchiveTemplateStates(db *sql.DB, pageID, dataSourceID string) ([]workspaceImportStagedTemplateStatus, error) {
	rows, err := db.Query(`
		SELECT source_id, COALESCE(json_extract(value_json, '$.deletedAt'), ''), COALESCE(json_extract(value_json, '$.deletedBy'), ''),
			CASE json_type(value_json, '$.repeat') WHEN 'null' THEN '' ELSE COALESCE(json_extract(value_json, '$.repeat'), '') END
		FROM entities WHERE kind = ? AND page_id = ? AND json_extract(value_json, '$.dataSourceId') = ?
			AND (COALESCE(json_type(value_json, '$.repeat'), 'null') != 'null' OR COALESCE(json_type(value_json, '$.deletedAt'), 'null') != 'null')
		ORDER BY sequence
	`, workspaceExportItemTemplate, pageID, dataSourceID)
	if err != nil {
		return nil, workspaceImportStorageError(err)
	}
	stored := []workspaceImportStagedTemplateStatus{}
	for rows.Next() {
		status, repeat := workspaceImportStagedTemplateStatus{}, ""
		if rows.Scan(&status.ID, &status.DeletedAt, &status.DeletedBy, &repeat) != nil {
			rows.Close()
			return nil, workspaceImportInputError()
		}
		// One in the trash since no time that reads is there since now: it
		// stays out of the menu either way.
		if status.DeletedAt != "" && !validWorkspaceImportArchivedAt(status.DeletedAt) {
			status.DeletedAt = time.Now().UTC().Format(time.RFC3339Nano)
		}
		schedule := archiveTemplateRepeat{}
		if repeat != "" {
			if status.Unread = json.Unmarshal([]byte(repeat), &schedule) != nil || schedule.Runs < 0; !status.Unread {
				status.Repeat = &schedule
			}
		}
		stored = append(stored, status)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, workspaceImportStorageError(err)
	}
	named := []workspaceImportStagedTemplateStatus{}
	for _, status := range stored {
		target, err := workspaceImportArchiveHeldName(db, workspaceExportItemTemplate, status.ID)
		if err != nil {
			return nil, err
		}
		if target == "" {
			continue
		}
		status.ID = target
		if status.DeletedBy, err = workspaceImportArchiveAccount(db, status.DeletedBy); err != nil {
			return nil, err
		}
		if status.Repeat != nil {
			if status.Repeat.MadeBy, err = workspaceImportArchiveAccount(db, status.Repeat.MadeBy); err != nil {
				return nil, err
			}
		}
		named = append(named, status)
	}
	return named, nil
}

// workspaceImportSettingsPlace is the data source settings are written on,
// for whom, and whether the workspace moved here whole from another server,
// keeping its IDs, rather than being copied from a file.
type workspaceImportSettingsPlace struct {
	authorization workspaceAuthorization
	sourceID      string
	pageID        string
	moved         bool
	now           time.Time
}

// publishWorkspaceArchiveDatabaseSettings writes a data source's held
// settings and returns what of them couldn't be.
func publishWorkspaceArchiveDatabaseSettings(
	txApp core.App, place workspaceImportSettingsPlace, settings workspaceImportStagedDatabaseSettings,
) ([]workspaceImportLeftOut, error) {
	left := []workspaceImportLeftOut{}
	refused := settings.SprintsRefused
	if settings.Sprints != nil {
		var err error
		if refused, err = publishWorkspaceArchiveSprints(txApp, place, *settings.Sprints); err != nil {
			return nil, err
		}
	}
	if refused != "" {
		left = append(left, workspaceImportLeftOut{PageID: place.pageID, ID: place.sourceID, What: workspaceImportLeftOutSprints, Why: refused})
	}
	if settings.Deleted != nil {
		if err := publishWorkspaceArchiveDeletedDatabase(txApp, place, *settings.Deleted); err != nil {
			return nil, err
		}
	}
	for _, status := range settings.Templates {
		refused, err := publishWorkspaceArchiveTemplateStatus(txApp, place, status)
		if err != nil {
			return nil, err
		}
		if refused != "" {
			left = append(left, workspaceImportLeftOut{PageID: place.pageID, ID: status.ID, What: workspaceImportLeftOutRepeat, Why: refused})
		}
	}
	return left, nil
}

// publishWorkspaceArchiveSprints runs a task database's sprints on: with the
// sprints it had, the next completing when it was due. It answers why they
// can't, with nothing written.
func publishWorkspaceArchiveSprints(txApp core.App, place workspaceImportSettingsPlace, sprints archiveSprints) (string, error) {
	settings, err := normalizeDatabaseSprintSettings(sprints.Settings)
	if err != nil || sprints.Sequence < 0 || sprints.NextRolloverAt < 0 {
		return firstNonempty(refusalReason(err), workspaceImportLeftOutUnread), nil
	}
	for _, property := range []struct{ source, id, kind string }{
		{place.sourceID, sprints.TaskSprintPropertyID, graphValueTypeRelation},
		{sprints.SprintsDataSourceID, sprints.SprintTasksProperty, graphValueTypeRelation},
		{sprints.SprintsDataSourceID, sprints.StatusPropertyID, graphValueTypeStatus},
		{sprints.SprintsDataSourceID, sprints.DatesPropertyID, graphValueTypeDate},
	} {
		if owned, err := workspaceArchiveSourceProperty(txApp, property.source, property.id, property.kind); err != nil {
			return "", err
		} else if !owned {
			return "A property its sprints are kept in isn't there", nil
		}
	}
	sprintsPageID, boardPageID := "", ""
	if _, err := queryRow(txApp.DB().NewQuery(`
		SELECT [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id} AND [[workspace_id]] = {:workspace}
	`).Bind(dbx.Params{"id": sprints.SprintsDataSourceID, "workspace": place.authorization.WorkspaceID}), &sprintsPageID); err != nil {
		return "", err
	}
	if sprintsPageID == "" {
		return "Its Sprints database isn't in the workspace", nil
	}
	if _, err := queryRow(txApp.DB().NewQuery(`SELECT [[id]] FROM {{leafen_pages}} WHERE [[id]] = {:id} AND [[workspace]] = {:workspace}`).
		Bind(dbx.Params{"id": sprints.BoardPageID, "workspace": place.authorization.WorkspaceID}), &boardPageID); err != nil {
		return "", err
	}
	views, err := json.Marshal(sprints.Views)
	if err != nil {
		return "", err
	}
	rollover := sprints.NextRolloverAt
	if !settings.Automatic {
		rollover = 0
	}
	// Sprints on here already, of a move that runs again, stay as they are.
	_, err = txApp.DB().NewQuery(`
		INSERT INTO {{leafen_database_sprints}}
			([[data_source_id]], [[owner]], [[workspace_id]], [[page_id]], [[sprints_page_id]], [[board_page_id]],
			 [[sprints_data_source_id]], [[task_sprint_property_id]], [[sprint_tasks_property_id]],
			 [[sprint_status_property_id]], [[sprint_dates_property_id]], [[views_json]], [[duration_weeks]],
			 [[start_weekday]], [[incomplete_tasks]], [[automatic]], [[time_zone]], [[sprint_sequence]],
			 [[next_rollover_at]], [[revision]], [[last_request_id]], [[created_at]], [[updated_at]])
		VALUES ({:source}, {:owner}, {:workspace}, {:page}, {:sprintsPage}, {:boardPage}, {:sprints}, {:taskSprint}, {:sprintTasks},
			{:status}, {:dates}, {:views}, {:weeks}, {:weekday}, {:incomplete}, {:automatic}, {:zone}, {:sequence}, {:rollover}, 1, '', {:now}, {:now})
		ON CONFLICT ([[data_source_id]]) DO NOTHING
	`).Bind(dbx.Params{
		"source": place.sourceID, "owner": place.authorization.OwnerID, "workspace": place.authorization.WorkspaceID, "page": place.pageID,
		"sprintsPage": sprintsPageID, "boardPage": boardPageID, "sprints": sprints.SprintsDataSourceID,
		"taskSprint": sprints.TaskSprintPropertyID, "sprintTasks": sprints.SprintTasksProperty,
		"status": sprints.StatusPropertyID, "dates": sprints.DatesPropertyID, "views": string(views),
		"weeks": settings.DurationWeeks, "weekday": settings.StartWeekday, "incomplete": settings.IncompleteTasks,
		"automatic": settings.Automatic, "zone": settings.TimeZone, "sequence": sprints.Sequence, "rollover": rollover,
		"now": place.now.UnixMilli(),
	}).Execute()
	return "", err
}

// publishWorkspaceArchiveDeletedDatabase puts a deleted database in the
// trash, for as long as it had there, its block under its imported name: the
// ID it had in a workspace that moved whole, a new one in a copy.
func publishWorkspaceArchiveDeletedDatabase(txApp core.App, place workspaceImportSettingsPlace, deleted archiveDeletedDatabase) error {
	content, err := parseDatabaseContainerBlockContent(deleted.Content)
	if err != nil || content.LinkedDatabaseSource || content.SourceContainerID != "" || len(content.dataSourceIDs()) == 0 {
		return nil
	}
	members, err := json.Marshal(content.dataSourceIDs())
	if err != nil {
		return err
	}
	// Each of its data sources is on its page and in no database.
	var free int
	if err := txApp.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_data_sources}} AS [[source]]
		WHERE [[source]].[[id]] IN (SELECT [[value]] FROM json_each({:members})) AND [[source]].[[page_id]] = {:page}
			AND [[source]].[[workspace_id]] = {:workspace} AND NOT EXISTS (SELECT 1 FROM {{leafen_database_container_sources}} AS [[member]]
				WHERE [[member]].[[data_source_id]] = [[source]].[[id]] AND [[member]].[[source_container_id]] = '')
	`).Bind(dbx.Params{"members": string(members), "page": place.pageID, "workspace": place.authorization.WorkspaceID}).Row(&free); err != nil {
		return err
	}
	if free != len(content.dataSourceIDs()) {
		return nil
	}
	views, err := json.Marshal(append([]graphDatabaseView{}, deleted.Views...))
	if err != nil {
		return err
	}
	_, err = txApp.DB().NewQuery(`
		INSERT OR IGNORE INTO {{leafen_deleted_databases}}
			([[block_id]], [[owner]], [[workspace_id]], [[page_id]], [[parent_block_id]], [[data_source_ids]], [[block_content]],
			 [[title]], [[deleted_by]], [[deleted_at]], [[expires_at]], [[linked_views]])
		VALUES ({:block}, {:owner}, {:workspace}, {:page}, {:parent}, {:members}, {:content}, {:title}, {:by}, {:at}, {:expires}, {:views})
	`).Bind(dbx.Params{
		"block": deleted.BlockID, "owner": place.authorization.OwnerID, "workspace": place.authorization.WorkspaceID, "page": place.pageID,
		"parent": deleted.ParentBlockID, "members": string(members), "content": string(deleted.Content), "title": deleted.Title,
		"by": firstNonempty(deleted.DeletedBy, place.authorization.PrincipalID), "at": deleted.DeletedAt, "expires": deleted.ExpiresAt,
		"views": string(views),
	}).Execute()
	return err
}

// publishWorkspaceArchiveTemplateStatus gives a template its schedule and its
// place in the trash. A schedule goes on as an automation's does
// (insertWorkspaceImportAutomationRecord): its pages are the importer's, or
// their person's in a workspace that moved, and the next comes at its first
// time from now, so a day whose page the archive holds gets no second one. A
// workspace that moved has the page due while it was on its way too: the old
// server, which takes no changes from the start of the move, made none. It
// answers why the template has no schedule when the archive's doesn't read.
func publishWorkspaceArchiveTemplateStatus(
	txApp core.App, place workspaceImportSettingsPlace, status workspaceImportStagedTemplateStatus,
) (string, error) {
	var held int
	if err := txApp.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_database_templates}} WHERE [[id]] = {:id} AND [[data_source_id]] = {:source}`).
		Bind(dbx.Params{"id": status.ID, "source": place.sourceID}).Row(&held); err != nil || held == 0 {
		return "", err
	}
	refused := ""
	if status.Unread {
		refused = workspaceImportLeftOutUnread
	}
	deletedBy, repeatJSON, actorID, paused, runs, nextRunAt := "", "", "", "", 0, int64(0)
	if status.DeletedAt != "" {
		deletedBy = firstNonempty(status.DeletedBy, place.authorization.PrincipalID)
	}
	if status.Repeat != nil {
		repeat, _, err := normalizedDatabaseTemplateRepeat(status.Repeat.databaseToolbarTemplateRepeatWire)
		if err != nil {
			refused = firstNonempty(refusalReason(err), workspaceImportLeftOutUnread)
		} else {
			encoded, err := json.Marshal(repeat)
			if err != nil {
				return "", err
			}
			repeatJSON, runs = string(encoded), status.Repeat.Runs
			actorID = firstNonempty(status.Repeat.MadeBy, place.authorization.PrincipalID)
			if reason := strings.TrimSpace(status.Repeat.PausedReason); reason != "" {
				paused = databaseTemplateRepeatPausedAccess
				if reason == databaseTemplateRepeatPausedInvalid {
					paused = reason
				}
			}
			if paused == "" && status.DeletedAt == "" {
				nextRunAt = databaseTemplateRepeatNextRunAt(repeatJSON, runs, place.now.UTC())
				if due := status.Repeat.NextRunAt; place.moved && due > 0 && due <= place.now.UnixMilli() {
					nextRunAt = due
				}
			}
		}
	}
	if status.DeletedAt == "" && repeatJSON == "" {
		return refused, nil
	}
	_, err := txApp.DB().NewQuery(`
		INSERT INTO {{leafen_database_toolbar_template_state}}
			([[template_id]], [[workspace_id]], [[authority_revision]], [[deleted_at]], [[deleted_by]], [[repeat_json]],
			 [[repeat_actor_id]], [[repeat_next_run_at]], [[repeat_paused_reason]], [[repeat_runs]])
		VALUES ({:id}, {:workspace}, 1, {:deletedAt}, {:deletedBy}, {:repeat}, {:actor}, {:next}, {:paused}, {:runs})
		ON CONFLICT ([[template_id]]) DO UPDATE SET [[authority_revision]] = [[authority_revision]] + 1,
			[[deleted_at]] = excluded.[[deleted_at]], [[deleted_by]] = excluded.[[deleted_by]], [[repeat_json]] = excluded.[[repeat_json]],
			[[repeat_actor_id]] = excluded.[[repeat_actor_id]], [[repeat_next_run_at]] = excluded.[[repeat_next_run_at]],
			[[repeat_paused_reason]] = excluded.[[repeat_paused_reason]], [[repeat_runs]] = excluded.[[repeat_runs]]
	`).Bind(dbx.Params{
		"id": status.ID, "workspace": place.authorization.WorkspaceID, "deletedAt": status.DeletedAt, "deletedBy": deletedBy,
		"repeat": repeatJSON, "actor": actorID, "next": nextRunAt, "paused": paused, "runs": runs,
	}).Execute()
	return refused, err
}
