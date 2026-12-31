package app

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/delivery"
)

// Desktop push, in Settings → Notifications, is turned on per browser: the
// browser subscribes with the server's VAPID key and the server keeps the
// subscription for the signed-in person (internal/delivery). An official
// phone app subscribes the same way, with an address on the official apps'
// push relay, which the server's administrators may turn off
// (push_relay.go). Only the browser vendors' push services and that relay are
// accepted as endpoints, so a subscription cannot point the server at any
// other host. A phone app names the service it is the app of, and gets that
// service's pushes alone (internal/delivery). A subscription is kept with the
// sign-in that gave it, and goes when that sign-in ends — signed out here or
// elsewhere, expired, cut off by an administrator: nothing is pushed for an
// account to a device no longer signed in to it. A new one given in the same
// sign-in takes the place of the one before for its service, so a phone app
// that lost its own note of what it gave (deleted and installed again, its
// sign-in kept by the system) leaves no address behind.

type webPushStateResponse struct {
	Available bool   `json:"available"`
	PublicKey string `json:"publicKey"`
}

type webPushSubscriptionInput struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256DH string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
	// The mark of the desktop app on the browser's computer, when the app
	// opened it there; that app shows what this browser would be pushed
	// while it runs (desktop_notice_watches.go). None for any other browser.
	Computer string `json:"computer,omitempty"`
	// The service whose pushes an official phone app shows — the
	// documents' "docs", another service's registered name; none for a
	// browser, which shows every service's.
	Service string `json:"service,omitempty"`
	// sessionID is the sign-in the request came in — the server's, never
	// the body's; "" for a call made with a connection's key.
	sessionID string
}

func registerWebPushRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+"/account/web-push", readWebPushState)
	event.Router.PUT(apiRoot+"/account/web-push/subscription", saveWebPushSubscription)
	event.Router.DELETE(apiRoot+"/account/web-push/subscription", deleteWebPushSubscription)
}

// subscription is the browser's subscription as delivery keeps it, with the
// mark of the desktop app on its computer as it gives it now and the sign-in
// it gives it in.
func (input webPushSubscriptionInput) subscription() delivery.Subscription {
	return delivery.Subscription{
		Endpoint: input.Endpoint, P256DH: input.Keys.P256DH, Auth: input.Keys.Auth,
		Computer: desktopComputerMark(input.Computer), Service: input.Service, Session: input.sessionID,
	}
}

func webPushSubscriptionValid(input webPushSubscriptionInput) bool {
	return delivery.ValidSubscription(input.subscription())
}

// saveWebPushSubscriptionFor keeps a browser's subscription for a person in
// the sign-in it came in, moving it from whoever used that browser before
// (Server.Subscribe).
func saveWebPushSubscriptionFor(app core.App, userID string, input webPushSubscriptionInput, now time.Time) error {
	return documentsDeliveryOf(app).server.Subscribe(userID, input.subscription(), now)
}

func readWebPushState(event *core.RequestEvent) error {
	if _, ok := authenticatedUser(event); !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	publicKey, err := documentsDeliveryOf(event.App).server.PushPublicKey()
	if err != nil {
		return apiErrorWithCause(
			event, http.StatusInternalServerError, errorCodeNotificationSettingsFailed,
			"Couldn't prepare push notifications.", "web_push.key", "key", errorCodeNotificationSettingsFailed, err,
		)
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, webPushStateResponse{Available: true, PublicKey: publicKey})
}

func saveWebPushSubscription(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	input := webPushSubscriptionInput{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeNotificationSettingsInvalid, refusalMessage("Check the push notification subscription.", bodyRefusalReason("push subscription", err)))
	}
	input.sessionID = currentBrowserSessionID(event)
	if strings.TrimSpace(input.Endpoint) == "" {
		return refuseMissingInput(event, errorCodeNotificationSettingsInvalid, "endpoint", "the push service address the browser's subscription gives.")
	}
	if input.Keys.P256DH == "" || input.Keys.Auth == "" {
		return refuseMissingInput(event, errorCodeNotificationSettingsInvalid, "keys", "p256dh and auth, as the browser's subscription gives them.")
	}
	if !webPushSubscriptionValid(input) {
		return apiError(event, http.StatusBadRequest, errorCodeNotificationSettingsInvalid, refusalMessage("Check the push notification subscription.",
			"endpoint is the https address of the browser's push service, and keys its p256dh and auth, as the browser's subscription gives them"))
	}
	if held, err := heldBeforeOutside(event, goesToWebhook(input.Endpoint)); held {
		return err
	}
	now := time.Now().UTC()
	if err := saveWebPushSubscriptionFor(event.App, user.Id, input, now); errors.Is(err, delivery.ErrPushRelayOff) {
		return apiError(event, http.StatusForbidden, errorCodePushRelayOff,
			"This server's administrator turned off push to the official phone apps.")
	} else if err != nil {
		return apiErrorWithCause(
			event, http.StatusInternalServerError, errorCodeNotificationSettingsFailed,
			"Couldn't turn on push notifications.", "web_push.subscription", "storage-write",
			errorCodeNotificationSettingsFailed, err,
		)
	}
	// A page asking from the computer a desktop app's mark names: that
	// computer doesn't sleep (desktop_notice_asleep.go).
	desktopNoticeWatchesOf(event.App).awake(user.Id, desktopComputerMark(input.Computer), now)
	return event.NoContent(http.StatusNoContent)
}

func deleteWebPushSubscription(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	input := webPushSubscriptionInput{}
	if err := event.BindBody(&input); err != nil || input.Endpoint == "" || len(input.Endpoint) > delivery.PushEndpointLimit {
		return apiError(event, http.StatusBadRequest, errorCodeNotificationSettingsInvalid, refusalMessage("Check the push notification subscription.",
			firstNonempty(requestBodyProblem("push subscription", err), "endpoint is the one the subscription was sent with")))
	}
	if err := documentsDeliveryOf(event.App).server.Unsubscribe(user.Id, input.Endpoint); err != nil {
		return apiErrorWithCause(
			event, http.StatusInternalServerError, errorCodeNotificationSettingsFailed,
			"Couldn't turn off push notifications.", "web_push.subscription", "storage-delete",
			errorCodeNotificationSettingsFailed, err,
		)
	}
	return event.NoContent(http.StatusNoContent)
}

// A subscription keeps the service it takes pushes of; one kept before, and
// every browser's, names none and takes every service's.
const webPushSubscriptionServiceSQL = `ALTER TABLE {{leafen_web_push_subscriptions}} ADD COLUMN [[service]]
	TEXT NOT NULL DEFAULT '' CHECK (length([[service]]) <= 32)`

func ensureNativeWebPushServiceSchema(app core.App) error {
	if _, err := app.DB().NewQuery(webPushSubscriptionServiceSQL).Execute(); err != nil {
		return err
	}
	return validateNativeWebPushServiceSchema(app)
}

func validateNativeWebPushServiceSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_web_push_subscriptions')
		WHERE [[name]] = 'service' AND [[notnull]] = 1 AND [[dflt_value]] = ''''''`).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}

// A subscription keeps the sign-in it was given in, to go with it; one kept
// before, and one a connection's key gave, names none.
const webPushSubscriptionSessionSQL = `ALTER TABLE {{leafen_web_push_subscriptions}} ADD COLUMN [[session_id]]
	TEXT NOT NULL DEFAULT '' CHECK (length([[session_id]]) <= 64)`

func ensureNativeWebPushSessionSchema(app core.App) error {
	if _, err := app.DB().NewQuery(webPushSubscriptionSessionSQL).Execute(); err != nil {
		return err
	}
	return validateNativeWebPushSessionSchema(app)
}

func validateNativeWebPushSessionSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_web_push_subscriptions')
		WHERE [[name]] = 'session_id' AND [[notnull]] = 1 AND [[dflt_value]] = ''''''`).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}

// webPushSignInOpen says whether the sign-in a subscription was given in
// still signs its person in, by the one read every surface admits a sign-in
// through (openAuthSession); a subscription given in none goes on.
func webPushSignInOpen(app core.App, userID, sessionID string) (bool, error) {
	if sessionID == "" {
		return true, nil
	}
	err := openAuthSession(app, sessionID, userID)
	if errors.Is(err, errAuthSessionInvalid) {
		return false, nil
	}
	return err == nil, err
}
