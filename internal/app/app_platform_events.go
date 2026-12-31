package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

// An app's schedules and data events (docs/app-platform.md 11) wait in the
// same queue as its hooks' calls, each marked with its kind: a change in the
// app's workspace that an `events` entry names, or a schedule's turn. The
// app's own changes don't call it back, nor do those in a person's own
// pages there (app_platform_event_private_pages.go), and a page changed
// again while its event still waits stays one event.

const (
	appQueueHook     = "hook"
	appQueueEvent    = "event"
	appQueueSchedule = "schedule"
)

// appDataWorkspace is which app a workspace is and whose, as a content change
// asks it once (write_lookup_memo.go).
type appDataWorkspace struct {
	InstallID string `db:"app_install_id"`
	Owner     string `db:"workspace_owner"`
}

type appWorkspaceKey string

// recordAppDataEvent queues a change in an app's workspace for each of the
// app's `events` entries that names its kind. A read it decides on that
// failed queues none and says so in the log, as a queueing that failed does.
func recordAppDataEvent(app core.App, input eventWebhookEventInput) {
	if err := queueAppDataEvent(app, input); err != nil {
		app.Logger().Warn("leafen app event not queued", "workspace", input.WorkspaceID, "error", err)
	}
}

// appDataWorkspaceOf is which app a workspace is, and whose.
func appDataWorkspaceOf(app core.App, workspaceID string) (appDataWorkspace, error) {
	return writeLookup(app, appWorkspaceKey(workspaceID), func() (appDataWorkspace, error) {
		workspace := appDataWorkspace{}
		err := app.DB().NewQuery(`SELECT [[app_install_id]], [[workspace_owner]] FROM {{leafen_workspaces}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": workspaceID}).One(&workspace)
		return workspace, err
	})
}

func queueAppDataEvent(app core.App, input eventWebhookEventInput) error {
	workspace, err := appDataWorkspaceOf(app, input.WorkspaceID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if workspace.InstallID == "" || input.ActorID == workspace.Owner {
		return nil
	}
	// Its account, the workspace's owner, hears nothing of a person's own
	// pages there (app_platform_event_private_pages.go).
	if private, err := appEventPagePrivate(app, workspace.Owner, input); err != nil || private {
		return err
	}
	// An app of the platform hears its own way (platform_app_table_events.go).
	if _, platform := platformAppOfInstall(workspace.InstallID); platform {
		return queuePlatformAppEvent(app, workspace.InstallID, input)
	}
	install, err := loadAppInstall(app, workspace.InstallID)
	if errors.Is(err, errAppInstallNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if install.Status != "active" || install.RemovedAt != 0 {
		return nil
	}
	_, manifest, err := loadAppPackage(app, install.PackageHash)
	if err != nil {
		return err
	}
	tenancy, err := appWorkspaceTenancy(app, install.ID, input.WorkspaceID)
	if err != nil {
		return err
	}
	// Where it is turned off it hears of nothing (app_platform_turned_off.go).
	if on, err := appOnIn(app, install.ID, tenancy); err != nil || !on {
		return err
	}
	for _, event := range manifest.Events {
		if !appOneOf(input.Type, event.Types) {
			continue
		}
		if matches, err := appEventRowMatches(app, install.ID, tenancy, event, input); err != nil {
			return err
		} else if !matches {
			continue
		}
		topic := input.Type + ":" + input.EntityID
		var waiting int
		if _, err := queryRow(app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_app_hook_events}} WHERE [[install_id]] = {:install} AND [[kind]] = 'event'
			AND [[hook]] = {:key} AND [[topic]] = {:topic} AND [[status]] = 'waiting'`).
			Bind(dbx.Params{"install": install.ID, "key": event.Key, "topic": topic}), &waiting); err != nil {
			return err
		}
		if waiting > 0 {
			continue
		}
		body, _ := json.Marshal(map[string]any{"type": input.Type, "entityId": input.EntityID, "entityType": input.EntityType,
			"pageId": input.PageID, "actor": input.ActorID, "workspaceId": input.WorkspaceID, "data": input.Data})
		if _, err := app.DB().Insert(appHookEventsTable, dbx.Params{
			"id": security.RandomString(20), "install_id": install.ID, "hook": event.Key, "delivery": "", "content_type": "application/json",
			"body": body, "status": "waiting", "received_at": time.Now().UnixMilli(), "kind": appQueueEvent, "topic": topic,
		}).Execute(); err != nil {
			app.Logger().Warn("leafen app event not queued", "install", install.ID, "error", err)
			continue
		}
		wakeAppCalls()
	}
	return nil
}
