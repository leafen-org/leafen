package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/delivery"
)

// Someone put in a workspace of a service's with nothing to accept
// (account.Checks.TellAdded) hears of it as of Leafen's own notices, wherever
// they are on the server: a line of their inbox naming who did it and the
// workspace, which opens it there, and its mail and push as their settings
// say. The service's own screens tell only who opens them. On a phone with
// the service's own app the service tells them by it, and the pages' app is
// left out, so one phone hears of it once.

const (
	// messengerAddedActivityPrefix starts the notice of someone putting the
	// person in a workspace of the messenger's, the one service with
	// workspaces to be put in, and messengerGroupedActivityPrefix of no one
	// having: a company group they are in is connected to it.
	messengerAddedActivityPrefix   = "messenger-added:"
	messengerGroupedActivityPrefix = "messenger-added-by-group:"
)

// addedNoticeService is the service whose workspace a notice says its person
// was put in, "" for any other notice.
func addedNoticeService(activityKey string) string {
	if strings.HasPrefix(activityKey, messengerAddedActivityPrefix) || strings.HasPrefix(activityKey, messengerGroupedActivityPrefix) {
		return messengerServiceName
	}
	return ""
}

// tellServiceAdded puts the notice in the inbox of each of the people named,
// once for its key.
func tellServiceAdded(ctx context.Context, app core.App, people []string, notice account.AddedNotice) error {
	if notice.Service != messengerServiceName || notice.Key == "" || !strings.HasPrefix(notice.Target, "/") {
		return errors.New("a notice of being added names a service with workspaces, its key and where it opens")
	}
	now, activity := time.Now().UnixMilli(), messengerAddedActivityPrefix+notice.Key
	if notice.Actor == "" {
		activity = messengerGroupedActivityPrefix + notice.Key
	}
	projections := make([]productNotificationProjection, 0, len(people))
	for _, person := range people {
		inbox, err := personNoticeInbox(app, person, "")
		if err != nil {
			return err
		}
		projections = append(projections, productNotificationProjection{
			ID: appNoticeID("service-added", activity, person), EventID: appNoticeID("service-added-event", activity),
			WorkspaceID: inbox, UserID: person, ActivityKey: activity, Kind: "system", ActorID: notice.Actor,
			PageID: agentNoticePagePrefix + "service-added", Title: notice.Name, Target: notice.Target, OccurredAt: now, Personal: true,
		})
	}
	if len(projections) == 0 {
		return nil
	}
	_, err := upsertProductNotifications(ctx, app, projections, now)
	return err
}

// leftToServicePhone keeps a push of such a notice to the person's computers
// where the service tells their phone itself.
func leftToServicePhone(ctx context.Context, app core.App, userID, activityKey string, push delivery.Push) (delivery.Push, error) {
	service := addedNoticeService(activityKey)
	if service == "" {
		return push, nil
	}
	own, err := documentsDeliveryOf(app).server.HasPhone(ctx, userID, service)
	if own {
		push.Only = delivery.Computers
	}
	return push, err
}
