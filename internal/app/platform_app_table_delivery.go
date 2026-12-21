//go:build !leafen_noapps

package app

import (
	"context"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/appturns"
)

// startPlatformAppEventDelivery hands the platform's apps the events that
// wait for them as they come, and goes on deleting the places of apps ended
// for good as they end, once at start and every hour — a minute after one
// that failed — until the server stops. The events the last server stopped
// amid handing wait again.
func startPlatformAppEventDelivery(app core.App, background *appPlatformBackground) {
	background.run(func(ctx context.Context) {
		if err := settlePlatformAppEvents(app); err != nil {
			app.Logger().Warn("leafen platform app events not settled", "error", err)
		}
		ticker := time.NewTicker(appExecutorInterval)
		defer ticker.Stop()
		// What is being handed as the server stops is noted before this returns.
		turns := appturns.New(platformAppEventsAtOnce)
		defer turns.Wait()
		nextPurge := time.Time{}
		for {
			// Held while the server holds its work (server_work_held.go), as the page plugins' calls are.
			if !serverWorkHeld(app) {
				if err := deliverWaitingPlatformAppEvents(ctx, app, time.Now(), turns); err != nil && ctx.Err() == nil {
					app.Logger().Warn("leafen platform app events not handed", "error", err)
				}
				if !time.Now().Before(nextPurge) {
					// One the workspace's own work held back — its people
					// just taken out, say — goes on in a minute.
					nextPurge = time.Now().Add(time.Hour)
					if err := purgeEndingPlatformApps(app, ""); err != nil && ctx.Err() == nil {
						nextPurge = time.Now().Add(time.Minute)
						app.Logger().Warn("leafen platform app places not deleted", "error", err)
					}
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			case <-platformAppEventWake:
			case <-platformAppPurgeWake:
				nextPurge = time.Time{}
			}
		}
	})
}
