package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appturns"
)

// A platform app hears of the changes in its places that its rules ask for
// while it watches (account.AppTables.Watch), as a page plugin's events
// call its worker (app_platform_events.go): a change matched in the
// transaction that makes it waits in leafen_platform_app_events, one event
// however often its page changes meanwhile, and is handed to the app once
// saved, in the order their turns come, five times at most, longer apart
// each time, not counting those it was too busy for. The app's own changes
// don't call it back. The databases elsewhere that its people have it follow
// go through the same queue (platform_app_follows.go).

const (
	// platformAppEventsAtOnce bounds the events handed to one app at once;
	// the platform runs them within its own places for them all.
	platformAppEventsAtOnce = 2
	// An event is handed five times at most, the first wait half a minute
	// and each next twice the last, as a page plugin's call is tried.
	platformAppEventTries     = 5
	platformAppEventRetryBase = 30 * time.Second
	// platformAppEventRest is how long an event waits again after its app
	// couldn't run for it, as the platform's webhooks wait.
	platformAppEventRest = time.Minute
)

// platformAppWatch is what an app asked to hear of and how it is handed.
type platformAppWatch struct {
	rules   []appManifestEvent
	deliver func(ctx context.Context, event account.AppEvent) error
}

// platformAppWatches are the apps watching now, by their id.
var platformAppWatches = struct {
	sync.RWMutex
	byApp map[string]*platformAppWatch
}{byApp: map[string]*platformAppWatch{}}

// platformAppEventWake tells the delivery an event came or an app began to
// watch.
var platformAppEventWake = make(chan struct{}, 1)

func wakePlatformAppEvents() {
	select {
	case platformAppEventWake <- struct{}{}:
	default:
	}
}

func platformAppWatchOf(appID string) *platformAppWatch {
	platformAppWatches.RLock()
	defer platformAppWatches.RUnlock()
	return platformAppWatches.byApp[appID]
}

// watchPlatformApp has an app hear of the changes its rules ask for, in
// place of what it watched before, until stop.
func watchPlatformApp(appID string, rules []account.AppEventRule, deliver func(ctx context.Context, event account.AppEvent) error) func() {
	if _, named := platformAppInstallID(appID); !named || deliver == nil {
		return func() {}
	}
	watch := &platformAppWatch{deliver: deliver}
	for _, rule := range rules {
		watch.rules = append(watch.rules, platformAppEventRule(rule))
	}
	platformAppWatches.Lock()
	platformAppWatches.byApp[appID] = watch
	platformAppWatches.Unlock()
	wakePlatformAppEvents()
	return func() {
		platformAppWatches.Lock()
		defer platformAppWatches.Unlock()
		if platformAppWatches.byApp[appID] == watch {
			delete(platformAppWatches.byApp, appID)
		}
	}
}

// queuePlatformAppEvent queues a change in a platform app's workspace for
// each rule of the app's that it meets, as queueAppDataEvent does a page
// plugin's.
func queuePlatformAppEvent(app core.App, installID string, input eventWebhookEventInput) error {
	appID, _ := platformAppOfInstall(installID)
	watch := platformAppWatchOf(appID)
	if watch == nil {
		return nil
	}
	tenancy, err := appWorkspaceTenancy(app, installID, input.WorkspaceID)
	if err != nil || tenancy == "" {
		return err
	}
	queued := false
	for _, rule := range watch.rules {
		if !appOneOf(input.Type, rule.Types) {
			continue
		}
		if matches, err := appEventRowMatches(app, installID, tenancy, rule, input); err != nil {
			return err
		} else if !matches {
			continue
		}
		topic := input.Type + ":" + input.EntityID
		var waiting int
		if _, err := queryRow(app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_platform_app_events}} WHERE [[app_id]] = {:app}
			AND [[rule]] = {:rule} AND [[topic]] = {:topic} AND [[status]] = 'waiting'`).
			Bind(dbx.Params{"app": appID, "rule": rule.Key, "topic": topic}), &waiting); err != nil {
			return err
		}
		if waiting > 0 {
			continue
		}
		change, _ := json.Marshal(map[string]any{"type": input.Type, "entityId": input.EntityID, "entityType": input.EntityType,
			"pageId": input.PageID, "actor": input.ActorID, "workspaceId": input.WorkspaceID, "data": input.Data})
		// Its turn comes as it comes; a try that failed sets it later.
		received := time.Now().UnixMilli()
		if _, err := app.DB().Insert(platformAppEventsTable, dbx.Params{
			"id": security.RandomString(20), "app_id": appID, "rule": rule.Key, "topic": topic, "organization_id": appTenancyOrganization(tenancy),
			"change": string(change), "status": "waiting", "next_attempt_at": received, "received_at": received,
		}).Execute(); err != nil {
			app.Logger().Warn("leafen platform app event not queued", "app", appID, "error", err)
			continue
		}
		queued = true
	}
	if queued {
		wakePlatformAppEvents()
	}
	return nil
}

// platformAppEventRow is an event waiting for its app.
type platformAppEventRow struct {
	ID           string `db:"id"`
	AppID        string `db:"app_id"`
	Rule         string `db:"rule"`
	Topic        string `db:"topic"`
	Organization string `db:"organization_id"`
	Change       string `db:"change"`
	Attempts     int    `db:"attempts"`
	ReceivedAt   int64  `db:"received_at"`
}

// deliverWaitingPlatformAppEvents hands the events whose turn has come to
// the apps watching for them, each app its own a few at once (turns), and
// returns while they run: one app's slow or many events hold back no other's.
// An app that doesn't watch now finds its events waiting when it does again.
func deliverWaitingPlatformAppEvents(ctx context.Context, app core.App, now time.Time, turns *appturns.Turns) error {
	platformAppWatches.RLock()
	watching := slices.Sorted(maps.Keys(platformAppWatches.byApp))
	platformAppWatches.RUnlock()
	for _, appID := range watching {
		if ctx.Err() != nil {
			return nil
		}
		if err := deliverPlatformAppEventsTo(ctx, app, appID, now, turns); err != nil {
			return err
		}
	}
	return nil
}

// deliverPlatformAppEventsTo hands one app its events whose turn has come,
// the earliest turn first, up to its free turns: read along the
// app's own index of turns (idx_leafen_platform_app_events_app_turn), so a
// look reads as many events as it hands, however many wait.
func deliverPlatformAppEventsTo(ctx context.Context, app core.App, appID string, now time.Time, turns *appturns.Turns) error {
	free, watch := turns.Free(appID), platformAppWatchOf(appID)
	if free <= 0 || watch == nil {
		return nil
	}
	rows := []platformAppEventRow{}
	if err := app.DB().NewQuery(`SELECT [[id]], [[app_id]], [[rule]], [[topic]], [[organization_id]], [[change]], [[attempts]], [[received_at]]
		FROM {{leafen_platform_app_events}} WHERE [[app_id]] = {:app} AND [[status]] = 'waiting' AND [[next_attempt_at]] <= {:now}
		ORDER BY [[next_attempt_at]], [[received_at]] LIMIT {:limit}`).Bind(dbx.Params{"app": appID, "now": now.UnixMilli(), "limit": free}).All(&rows); err != nil {
		return err
	}
	for _, row := range rows {
		if !slices.ContainsFunc(watch.rules, func(rule appManifestEvent) bool { return rule.Key == row.Rule }) {
			// The rule is no longer the app's: nothing hears it.
			if _, err := app.DB().Delete(platformAppEventsTable, dbx.HashExp{"id": row.ID, "status": "waiting"}).Execute(); err != nil {
				return err
			}
			// One less than it had turns for: the rest are looked for again.
			wakePlatformAppEvents()
			continue
		}
		end, begun := turns.Begin(appID)
		if !begun {
			return nil
		}
		claimed, err := app.DB().NewQuery(`UPDATE {{leafen_platform_app_events}} SET [[status]] = 'running'
			WHERE [[id]] = {:id} AND [[status]] = 'waiting'`).Bind(dbx.Params{"id": row.ID}).Execute()
		if err != nil {
			end()
			return err
		}
		if count, _ := claimed.RowsAffected(); count != 1 {
			end()
			continue
		}
		go func() {
			handed := guardedError(app, "platform app event "+row.Rule, func() error {
				return handPlatformAppEvent(ctx, app, watch, row)
			})
			notePlatformAppEventHanded(ctx, app, row, handed)
			end()
			// The app's next waits for this turn.
			wakePlatformAppEvents()
		}()
	}
	return nil
}

// notePlatformAppEventHanded takes away an event its app took, and has one
// it failed wait longer each time, five tries in all; the server stopping,
// or the app not run for it at all, is no try.
func notePlatformAppEventHanded(ctx context.Context, app core.App, row platformAppEventRow, handed error) {
	attempts := row.Attempts + 1
	var err error
	switch {
	case handed == nil:
		_, err = app.DB().Delete(platformAppEventsTable, dbx.HashExp{"id": row.ID}).Execute()
	case ctx.Err() != nil:
		_, err = app.DB().Update(platformAppEventsTable, dbx.Params{"status": "waiting"}, dbx.HashExp{"id": row.ID}).Execute()
	case errors.Is(handed, account.ErrAppNotRun):
		_, err = app.DB().Update(platformAppEventsTable, dbx.Params{"status": "waiting",
			"next_attempt_at": time.Now().Add(platformAppEventRest).UnixMilli()}, dbx.HashExp{"id": row.ID}).Execute()
	case attempts >= platformAppEventTries:
		app.Logger().Warn("leafen platform app event dropped after its last try", "app", row.AppID, "rule", row.Rule, "error", handed)
		_, err = app.DB().Delete(platformAppEventsTable, dbx.HashExp{"id": row.ID}).Execute()
	default:
		_, err = app.DB().Update(platformAppEventsTable, dbx.Params{"status": "waiting", "attempts": attempts,
			"next_attempt_at": time.Now().Add(platformAppEventRetryBase << (attempts - 1)).UnixMilli()}, dbx.HashExp{"id": row.ID}).Execute()
	}
	if err != nil {
		app.Logger().Warn("leafen platform app event not noted", "app", row.AppID, "error", err)
	}
}

// settlePlatformAppEvents has the events the last server stopped amid
// handing wait again.
func settlePlatformAppEvents(app core.App) error {
	_, err := app.DB().NewQuery(`UPDATE {{leafen_platform_app_events}} SET [[status]] = 'waiting' WHERE [[status]] = 'running'`).Execute()
	return err
}

// platformAppPurgeWake tells the delivery an app's places wait to be deleted.
var platformAppPurgeWake = make(chan struct{}, 1)

// endPlatformApp takes everyone out of an app's places and drops what waits
// for it; without keep, its workspaces go for good as its account deletes
// them, behind and a sweep at a time (purgeEndingPlatformApps), but for one
// a legal hold keeps.
func endPlatformApp(ctx context.Context, app core.App, appID string, keep bool) error {
	installID, named := platformAppInstallID(appID)
	if !named {
		return errors.New("name the app")
	}
	platformAppWatches.Lock()
	delete(platformAppWatches.byApp, appID)
	platformAppWatches.Unlock()
	platformAppFollows.Lock()
	delete(platformAppFollows.byApp, appID)
	platformAppFollows.Unlock()
	if _, err := app.DB().Delete(platformAppEventsTable, dbx.HashExp{"app_id": appID, "status": "waiting"}).Execute(); err != nil {
		return err
	}
	workspaces, err := loadAppWorkspaces(app, installID)
	if err != nil {
		return err
	}
	for _, workspace := range workspaces {
		members := []string{}
		if err := app.DB().NewQuery(`SELECT [[user_id]] FROM {{leafen_workspace_memberships}}
			WHERE [[workspace_id]] = {:workspace} AND [[user_id]] != {:account}`).
			Bind(dbx.Params{"workspace": workspace.WorkspaceID, "account": workspace.AccountID}).WithContext(ctx).Column(&members); err != nil {
			return err
		}
		if err := leaveAppWorkspace(app, workspace, members); err != nil {
			return err
		}
	}
	if keep {
		return nil
	}
	held := 0
	for _, workspace := range workspaces {
		if organizationID := appTenancyOrganization(workspace.TenancyKey); organizationID != "" &&
			errors.Is(assertNoActiveLegalHoldForPermanentDelete(app, organizationID,
				legalHoldDeletionTarget{WorkspaceID: workspace.WorkspaceID, EntireWorkspace: true}), errLegalHoldPreventsPermanentDelete) {
			held++
			continue
		}
		if _, err := app.DB().Update(appWorkspacesTable, dbx.Params{"setup_state": platformAppEnding},
			dbx.HashExp{"workspace_id": workspace.WorkspaceID}).Execute(); err != nil {
			return err
		}
	}
	// The deleting goes on behind, as a trashed page plugin's does.
	select {
	case platformAppPurgeWake <- struct{}{}:
	default:
	}
	if held > 0 {
		return fmt.Errorf("a legal hold keeps the app's workspace in %d organizations: it stays until the hold ends", held)
	}
	return nil
}

// purgeEndingPlatformApps goes on deleting the places of apps ended for
// good — those of one app, or of all with installID "" — each for a sweep's
// while; what a place made goes with it once its workspace has.
func purgeEndingPlatformApps(app core.App, installID string) error {
	ending := []storedAppWorkspace{}
	if err := app.DB().NewQuery(`SELECT [[install_id]], [[tenancy_key]], [[workspace_id]], [[account_id]] FROM {{leafen_app_workspaces}}
		WHERE [[setup_state]] = {:ending} AND [[install_id]] LIKE 'platform:%' AND ({:install} = '' OR [[install_id]] = {:install})
		ORDER BY [[install_id]], [[tenancy_key]]`).Bind(dbx.Params{"ending": platformAppEnding, "install": installID}).All(&ending); err != nil {
		return err
	}
	var rooms workspaceRoomInvalidator
	if invalidator, _ := app.Store().Get(ygoRoomAuthorizationStoreKey).(*ygoRoomAuthorization); invalidator != nil {
		rooms = invalidator
	}
	failures := []error{}
	for _, workspace := range ending {
		finished, err := purgeAppWorkspace(app, rooms, workspace)
		if err == nil && finished {
			_, err = app.DB().Delete(appDataTable, dbx.HashExp{"install_id": workspace.InstallID, "tenancy_key": workspace.TenancyKey}).Execute()
		}
		// People's own tables were made in it too (platform_app_person_tables.go).
		if err == nil && finished {
			_, err = app.DB().Delete("leafen_app_person_data", dbx.HashExp{"install_id": workspace.InstallID, "tenancy_key": workspace.TenancyKey}).Execute()
		}
		if err == nil && finished {
			_, err = app.DB().Delete(appWorkspacesTable, dbx.HashExp{"workspace_id": workspace.WorkspaceID}).Execute()
		}
		if err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}
