package app

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A scan reads to the end of what its roots hold, however large (2026-12-01:
// a connection that reached one top page read 449 pages and 290 databases
// under it in 23 minutes, with no way to stop), and the person stops it from
// Leafen's import screen or through their agent (leafen_notion_migration_scan
// with stop). A stopped scan ends as failed, by its own code, and nothing is
// planned from it: the person starts again with the pages and databases they
// want as the roots, which the scan reads alone. The step going on is cut
// short and keeps what it read; one that ends after the stop, or after
// anything else ended the scan (its connection removed), leaves it as it is.

// notionMigrationScanSteps holds, by migration, the scan's step going on, to
// cut it short.
var notionMigrationScanSteps sync.Map

// notionMigrationScanStep is a scan step going on, held by pointer: a
// function value can't be compared to let go of its own entry.
type notionMigrationScanStep struct {
	cancel context.CancelFunc
}

// notionMigrationScanStepContext is a scan step's context, which stopping the
// scan cancels; done lets it go.
func notionMigrationScanStepContext(id string) (context.Context, func()) {
	ctx, cancel := context.WithCancel(context.Background())
	step := &notionMigrationScanStep{cancel: cancel}
	notionMigrationScanSteps.Store(id, step)
	return ctx, func() {
		notionMigrationScanSteps.CompareAndDelete(id, step)
		cancel()
	}
}

// stopNotionMigrationScan stops a migration's scan while it is scanning; any
// other migration is answered as it is.
func stopNotionMigrationScan(app core.App, ownerID, workspaceID, id string) (notionMigration, error) {
	stored, err := loadNotionMigration(app, ownerID, workspaceID, id)
	if err != nil {
		return notionMigration{}, err
	}
	if stored.Status == notionMigrationStatusScanning {
		if _, err := app.DB().NewQuery(`
			UPDATE {{leafen_notion_migrations}} SET [[status]]={:failed},[[error_code]]={:code},[[updated_at]]={:now}
			WHERE [[id]]={:id} AND [[status]]={:scanning}
		`).Bind(dbx.Params{
			"failed": notionMigrationStatusFailed, "code": errorCodeNotionMigrationScanStopped,
			"now": time.Now().UTC().UnixMilli(), "id": stored.ID, "scanning": notionMigrationStatusScanning,
		}).Execute(); err != nil {
			return notionMigration{}, err
		}
		if step, going := notionMigrationScanSteps.Load(stored.ID); going {
			step.(*notionMigrationScanStep).cancel()
		}
		if stored, err = loadNotionMigration(app, ownerID, workspaceID, id); err != nil {
			return notionMigration{}, err
		}
	}
	return notionMigrationWire(app, stored)
}

func stopNotionMigrationScanRoute(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	migration, err := stopNotionMigrationScan(event.App, user.Id,
		strings.TrimSpace(event.Request.PathValue("workspaceId")), event.Request.PathValue("migrationId"))
	if err != nil {
		return notionMigrationRouteError(event, err, "scan-stop")
	}
	return event.JSON(http.StatusOK, withNotionMigrationLive(migration))
}

// finishNotionMigration keeps what a scan step read and where the scan is,
// while it is still scanning: a scan stopped or ended meanwhile stays so,
// and is answered as it is.
func finishNotionMigration(
	app core.App, stored storedNotionMigration, counts *notionMigrationCounts, status, errorCode string,
) (notionMigration, error) {
	if counts != nil {
		encoded, err := json.Marshal(notionMigrationSummary{Counts: *counts})
		if err != nil {
			return notionMigration{}, err
		}
		stored.SummaryJSON = string(encoded)
	}
	stored.Status, stored.ErrorCode, stored.UpdatedAt = status, errorCode, time.Now().UTC().UnixMilli()
	result, err := app.DB().NewQuery(`
		UPDATE {{leafen_notion_migrations}} SET [[status]]={:status},
			[[summary_json]]={:summary},[[error_code]]={:errorCode},[[updated_at]]={:updatedAt}
		WHERE [[id]]={:id} AND [[status]]={:scanning}
	`).Bind(dbx.Params{
		"status": stored.Status, "summary": stored.SummaryJSON, "errorCode": stored.ErrorCode,
		"updatedAt": stored.UpdatedAt, "id": stored.ID, "scanning": notionMigrationStatusScanning,
	}).Execute()
	if err != nil {
		return notionMigration{}, err
	}
	if changed, err := result.RowsAffected(); err != nil {
		return notionMigration{}, err
	} else if changed == 0 {
		if stored, err = loadNotionMigration(app, stored.Owner, stored.WorkspaceID, stored.ID); err != nil {
			return notionMigration{}, err
		}
	}
	return notionMigrationWire(app, stored)
}
