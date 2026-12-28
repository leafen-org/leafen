package delivery

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"leafen.org/leafen/internal/tryapps"
)

// Push to a browser is turned on per browser, by its person: the browser
// subscribes with the server's VAPID key and the server keeps the
// subscription for them, in the accounts' database, whichever service's
// screen they turned it on in — a person's browsers are theirs, not a
// service's. A subscription goes with the sign-in it was given in: one whose
// sign-in ended is forgotten as a push would go to it (Config.SignedIn), and
// a new one given in the same sign-in takes the place of the one before for
// its service. A phone app subscribes the same way, with an address of the
// official apps' push relay (push_relay.go), and names the service it is the
// app of: each official app shows its own service's notices, so a person
// with several of them on one phone hears a notice once, from the app of the
// service it came from; and a browser that gave one service a subscription of
// its own hears that service's by it alone. Only the browser vendors' push services and that
// relay are accepted as endpoints, so a subscription cannot point the server
// at any other host.

const (
	// PushEndpointLimit is the longest endpoint a subscription may name.
	PushEndpointLimit = 2048
	// A person's subscriptions are read this many at a time to send to.
	pushSubscriptionWindow = 50
	// pushTTLSeconds is how long a push service keeps a push for a browser
	// that is away.
	pushTTLSeconds = 86400
	// pushMaxSubscriberFails is how many pushes in a row a browser may fail
	// before its subscription is forgotten.
	pushMaxSubscriberFails = 5
	// PushServiceLimit is the longest service name a subscription may give.
	PushServiceLimit = 32
)

var pushServiceHosts = []string{
	"fcm.googleapis.com", "push.services.mozilla.com", "push.apple.com", "notify.windows.com", PushRelayHost,
}

// Push is what a push says: its title and words, the address it opens, and
// its tag, which a later push of the same tag replaces on the device;
// whether it shows without a sound; and which of the person's devices it is
// for — every one unless the service keeps it to some.
type Push struct {
	Title  string  `json:"title"`
	Body   string  `json:"body"`
	URL    string  `json:"url"`
	Tag    string  `json:"tag"`
	Silent bool    `json:"silent,omitempty"`
	Only   Devices `json:"-"`
}

// Devices are the kinds of a person's devices a push may be kept to: their
// computers (browsers and the desktop apps) or their phones (the official
// apps, on the push relay). AllDevices, the zero value, sends it to every
// device, as a push went before services kept theirs to some.
type Devices int

const (
	AllDevices Devices = iota
	Computers
	Phones
)

// takes says whether a push kept to some devices goes to one, a phone or not.
func (only Devices) takes(phone bool) bool {
	return only == AllDevices || (only == Phones) == phone
}

// Subscription is a browser's push subscription, as the browser gives it.
type Subscription struct {
	Endpoint string
	// P256DH and Auth are the browser's keys a push is encrypted to.
	P256DH, Auth string
	// Computer is the mark of the desktop app on the browser's computer, when
	// the app opened it there; "" for any other browser.
	Computer string
	// Service is the service whose pushes it takes, as the server names it —
	// a phone app's own (the documents' "docs", or a service's registered
	// name); "" takes every service's, as a browser does.
	Service string
	// Session is the sign-in it was given in, which it goes with; "" for
	// none (one given with a connection's key, or kept before subscriptions
	// were kept with their sign-in).
	Session string
}

// PushEndpointAllowed accepts an HTTPS endpoint on a browser push service or
// the official apps' push relay.
func PushEndpointAllowed(raw string) bool {
	return pushServiceOf(raw) != ""
}

// pushServiceOf is the push service an HTTPS endpoint is on, of those
// accepted; "" for any other address.
func pushServiceOf(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || len(raw) > PushEndpointLimit || parsed.Scheme != "https" || parsed.User != nil ||
		(parsed.Port() != "" && parsed.Port() != "443") {
		return ""
	}
	host := strings.ToLower(parsed.Hostname())
	for _, service := range pushServiceHosts {
		if host == service || strings.HasSuffix(host, "."+service) {
			return service
		}
	}
	return ""
}

// ValidPushService says whether a subscription may name a service: none,
// or a lowercase name — letters, digits and dashes, starting with a letter.
func ValidPushService(service string) bool {
	if len(service) > PushServiceLimit {
		return false
	}
	for index, letter := range service {
		switch {
		case letter >= 'a' && letter <= 'z':
		case index > 0 && (letter >= '0' && letter <= '9' || letter == '-'):
		default:
			return false
		}
	}
	return true
}

// ValidSubscription says whether a subscription's keys are a browser's, its
// endpoint an accepted push service and the service it names one it may.
func ValidSubscription(subscription Subscription) bool {
	if !ValidPushService(subscription.Service) {
		return false
	}
	receiver, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(subscription.P256DH, "="))
	if err != nil || len(receiver) != 65 || receiver[0] != 4 {
		return false
	}
	secret, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(subscription.Auth, "="))
	if err != nil || len(secret) != 16 {
		return false
	}
	return PushEndpointAllowed(subscription.Endpoint)
}

func subscriptionID(endpoint string) string {
	digest := sha256.Sum256([]byte("web-push-subscription\x00" + endpoint))
	return hex.EncodeToString(digest[:16])
}

// PushPublicKey is the key browsers subscribe with, base64url encoded; the
// server's key is made on first use.
func (server *Server) PushPublicKey() (string, error) {
	key, err := server.pushKey()
	if err != nil {
		return "", err
	}
	return pushPublicKey(key)
}

func (server *Server) pushKey() (*ecdsa.PrivateKey, error) {
	return pushKey(server.config.KeyDir)
}

// PushKeyDir is the folder a server keeps its push key in, in its data
// folder.
func PushKeyDir(dataDir string) string {
	return filepath.Join(dataDir, "web_push")
}

// Subscribe keeps a browser's subscription for a person, moving it from
// whoever used that browser before, with the mark of the desktop app on its
// computer, the service it takes pushes of and the sign-in it comes in as it
// gives them now. Every device keeps its subscription until it turns it off,
// its sign-in ends or its push service says it is gone. One sign-in holds one
// subscription a service: what it gave before goes — a phone app that lost
// its own note of the address it gave, deleted and installed again with its
// sign-in kept by the system, leaves none behind. One to the official apps'
// push relay is refused with ErrPushRelayOff while it is off.
func (server *Server) Subscribe(userID string, subscription Subscription, now time.Time) error {
	if err := server.relayRefuses(context.Background(), subscription.Endpoint); err != nil {
		return err
	}
	return server.config.Devices.RunInTransaction(func(store Store) error {
		params := dbx.Params{
			"id": subscriptionID(subscription.Endpoint), "userId": userID, "endpoint": subscription.Endpoint,
			"p256dh": subscription.P256DH, "auth": subscription.Auth, "computer": subscription.Computer,
			"service": subscription.Service, "session": subscription.Session, "now": now.UnixMilli(),
		}
		if subscription.Session != "" {
			if _, err := store.DB().NewQuery(`
				DELETE FROM {{leafen_web_push_subscriptions}} WHERE [[user_id]] = {:userId}
					AND [[session_id]] = {:session} AND [[service]] = {:service} AND [[endpoint]] <> {:endpoint}
			`).Bind(params).Execute(); err != nil {
				return err
			}
		}
		_, err := store.DB().NewQuery(`
			INSERT INTO {{leafen_web_push_subscriptions}}
				([[id]], [[user_id]], [[endpoint]], [[p256dh]], [[auth]], [[computer]], [[service]], [[session_id]],
					[[failures]], [[created_at]], [[updated_at]])
			VALUES ({:id}, {:userId}, {:endpoint}, {:p256dh}, {:auth}, {:computer}, {:service}, {:session}, 0, {:now}, {:now})
			ON CONFLICT ([[endpoint]]) DO UPDATE SET
				[[user_id]] = excluded.[[user_id]], [[p256dh]] = excluded.[[p256dh]], [[auth]] = excluded.[[auth]],
				[[computer]] = excluded.[[computer]], [[service]] = excluded.[[service]],
				[[session_id]] = excluded.[[session_id]], [[failures]] = 0, [[updated_at]] = excluded.[[updated_at]]
		`).Bind(params).Execute()
		return err
	})
}

// Unsubscribe forgets a person's browser's subscription.
func (server *Server) Unsubscribe(userID, endpoint string) error {
	_, err := server.config.Devices.DB().NewQuery(`
		DELETE FROM {{leafen_web_push_subscriptions}} WHERE [[user_id]] = {:userId} AND [[endpoint]] = {:endpoint}
	`).Bind(dbx.Params{"userId": userID, "endpoint": endpoint}).Execute()
	return err
}

// subscribed says whether a person turned push on in some browser, or has a
// phone app of the service given — or a phone the relay reaches — read in
// the store given — the transaction a caller queues in — or, nil, the
// accounts' own.
func (server *Server) subscribed(ctx context.Context, in Store, userID, service string) (bool, error) {
	if in == nil {
		in = server.config.Devices
	}
	var has bool
	err := in.DB().NewQuery(`
		SELECT EXISTS (SELECT 1 FROM {{leafen_web_push_subscriptions}}
			WHERE [[user_id]] = {:userId} AND ([[service]] = '' OR [[service]] = {:service}))
	`).WithContext(ctx).Bind(dbx.Params{"userId": userID, "service": service}).Row(&has)
	if err != nil || has || server.config.Relay == nil {
		return has, err
	}
	return server.config.Relay.Reaches(ctx, userID)
}

// HasPhone says whether a person has a phone, on the official apps' relay,
// with the app of the service given signed in: whoever tells them something
// of the service's by another service's pushes leaves that phone to it.
func (server *Server) HasPhone(ctx context.Context, userID, service string) (bool, error) {
	devices := []storedSubscription{}
	if err := server.config.Devices.DB().NewQuery(`
		SELECT ` + storedSubscriptionColumns + ` FROM {{leafen_web_push_subscriptions}} AS [[any]]
		WHERE [[any]].[[user_id]] = {:userId} AND [[any]].[[service]] = {:service} AND {:service} <> ''
	`).WithContext(ctx).Bind(dbx.Params{"userId": userID, "service": service}).All(&devices); err != nil {
		return false, err
	}
	for _, device := range devices {
		if !PushRelayEndpoint(device.Endpoint) {
			continue
		}
		if device.Session == "" || server.config.SignedIn == nil {
			return true, nil
		}
		if signedIn, err := server.config.SignedIn(ctx, userID, device.Session); err != nil || signedIn {
			return signedIn, err
		}
	}
	return false, nil
}

type storedSubscription struct {
	ID       string `db:"id"`
	Endpoint string `db:"endpoint"`
	P256DH   string `db:"p256dh"`
	Auth     string `db:"auth"`
	Failures int    `db:"failures"`
	Computer string `db:"computer"`
	Service  string `db:"service"`
	Session  string `db:"session_id"`
}

const storedSubscriptionColumns = `[[any]].[[id]], [[any]].[[endpoint]], [[any]].[[p256dh]], [[any]].[[auth]], [[any]].[[failures]],
	[[any]].[[computer]], [[any]].[[service]], [[any]].[[session_id]]`

// subscriptions are a person's browsers after one, a window at a time, with
// their phone apps of the service given: a phone app of another service
// shows that service's pushes alone. A browser that took a subscription for
// the service itself beside one for every service's, in the one sign-in,
// shows the service's pushes by the first alone, so a notice shows once.
func (server *Server) subscriptions(ctx context.Context, userID, service, after string) ([]storedSubscription, error) {
	subscriptions := []storedSubscription{}
	err := server.config.Devices.DB().NewQuery(`
		SELECT ` + storedSubscriptionColumns + ` FROM {{leafen_web_push_subscriptions}} AS [[any]]
		WHERE [[any]].[[user_id]] = {:userId} AND [[any]].[[id]] > {:after} AND ([[any]].[[service]] = {:service}
			OR [[any]].[[service]] = '' AND NOT EXISTS (SELECT 1 FROM {{leafen_web_push_subscriptions}} AS [[own]]
				WHERE [[own]].[[user_id]] = {:userId} AND [[own]].[[service]] = {:service}
					AND [[own]].[[session_id]] = [[any]].[[session_id]] AND [[own]].[[session_id]] <> ''))
		ORDER BY [[any]].[[id]] LIMIT {:limit}
	`).WithContext(ctx).Bind(dbx.Params{
		"userId": userID, "service": service, "after": after, "limit": pushSubscriptionWindow,
	}).All(&subscriptions)
	return subscriptions, err
}

// standingIn are the subscriptions for every service's pushes given in a
// sign-in: what its browser takes a service's by once the service's own is
// gone.
func (server *Server) standingIn(ctx context.Context, userID, session string) ([]storedSubscription, error) {
	subscriptions := []storedSubscription{}
	err := server.config.Devices.DB().NewQuery(`
		SELECT ` + storedSubscriptionColumns + ` FROM {{leafen_web_push_subscriptions}} AS [[any]]
		WHERE [[any]].[[user_id]] = {:userId} AND [[any]].[[service]] = '' AND [[any]].[[session_id]] = {:session}
	`).WithContext(ctx).Bind(dbx.Params{"userId": userID, "session": session}).All(&subscriptions)
	return subscriptions, err
}

func (server *Server) subscriptionFailed(ctx context.Context, id string, failures int) error {
	_, err := server.config.Devices.DB().NewQuery(`
		UPDATE {{leafen_web_push_subscriptions}} SET [[failures]] = {:failures} WHERE [[id]] = {:id}
	`).WithContext(ctx).Bind(dbx.Params{"id": id, "failures": failures}).Execute()
	return err
}

func (server *Server) forgetSubscription(ctx context.Context, id string) error {
	_, err := server.config.Devices.DB().NewQuery(`DELETE FROM {{leafen_web_push_subscriptions}} WHERE [[id]] = {:id}`).
		WithContext(ctx).Bind(dbx.Params{"id": id}).Execute()
	return err
}

// sendPush sends one encrypted push to one browser and is the status its push
// service answered; a subscription that can't be pushed to — an endpoint not
// allowed, keys that aren't a browser's, a payload too long — reads as gone.
func (server *Server) sendPush(
	ctx context.Context, key *ecdsa.PrivateKey, subscription storedSubscription, payload []byte, now time.Time,
) (int, error) {
	if !server.config.PushEndpoints(subscription.Endpoint) {
		return http.StatusGone, nil
	}
	if here := tryapps.Here(); here != nil {
		here.Keep(tryapps.Push, subscription.Endpoint, payload)
		return http.StatusCreated, nil
	}
	endpoint, err := url.Parse(subscription.Endpoint)
	if err != nil {
		return http.StatusGone, nil
	}
	body, err := encryptPush(subscription.P256DH, subscription.Auth, payload)
	if err != nil {
		return http.StatusGone, nil
	}
	subject := "mailto:notifications@leafen.invalid"
	if server.config.Origin != nil {
		if origin := server.config.Origin(); origin != "" {
			subject = origin
		}
	}
	authorization, err := pushAuthorization(key, endpoint.Scheme+"://"+endpoint.Host, subject, now)
	if err != nil {
		return 0, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, subscription.Endpoint, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	request.Header.Set("Authorization", authorization)
	request.Header.Set("Content-Encoding", "aes128gcm")
	request.Header.Set("Content-Type", "application/octet-stream")
	request.Header.Set("TTL", strconv.Itoa(pushTTLSeconds))
	request.Header.Set("Urgency", "normal")
	response, err := server.config.Push.Do(request)
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 16<<10))
	return response.StatusCode, nil
}
