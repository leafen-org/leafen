package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/store"
)

// What apps hear, delivered: each event sent to its app's address, signed,
// again later when it wasn't taken, and an address checked before it is
// taken as one.

// deliver has every app something waits for told it, each app on its own
// (tellOne): one that answers slowly, or not at all, keeps nobody else's
// events waiting.
func (apps *apps) deliver(ctx context.Context) {
	data := apps.web.service.Data()
	if data == nil {
		return
	}
	installed, err := apps.installed(ctx)
	if err != nil || len(installed) == 0 {
		return
	}
	waiting, err := data.DueInstallations(ctx, apps.web.now())
	if err != nil {
		return
	}
	for _, installation := range waiting {
		if again := apps.toTell(installation); again != nil {
			apps.web.loops.run("messenger app told", func() { apps.tellOne(ctx, data, installation, again) })
		}
	}
}

// toTell is the signal an installation's telling is begun with, nil where it
// is being told already: that one is signalled more waits for it.
func (apps *apps) toTell(installation string) chan struct{} {
	apps.mu.Lock()
	defer apps.mu.Unlock()
	if again := apps.telling[installation]; again != nil {
		select {
		case again <- struct{}{}:
		default:
		}
		return nil
	}
	again := make(chan struct{}, 1)
	apps.telling[installation] = again
	return again
}

// toldAll ends an installation's telling, unless more came for it since it
// was last looked for (again) and nothing stopped it (stopped).
func (apps *apps) toldAll(installation string, again <-chan struct{}, stopped bool) bool {
	apps.mu.Lock()
	defer apps.mu.Unlock()
	if !stopped {
		select {
		case <-again:
			return false
		default:
		}
	}
	delete(apps.telling, installation)
	return true
}

// tellOne tells one installation what waits for it until nothing does, each
// thing once the one before was answered, or wasn't in the time an app has:
// what an app hears keeps its order.
func (apps *apps) tellOne(ctx context.Context, data *store.Store, installation string, again <-chan struct{}) {
	for {
		stopped := apps.tellDue(ctx, data, installation)
		if apps.toldAll(installation, again, stopped) {
			return
		}
	}
}

// tellDue tells an installation what is due until nothing is; it stops
// before that, saying so, when the file can't be read or written, or the
// messenger is to begin nothing more.
func (apps *apps) tellDue(ctx context.Context, data *store.Store, installation string) (stopped bool) {
	for {
		due, err := data.DueDeliveries(ctx, installation, apps.web.now(), 50)
		if err != nil {
			return true
		}
		if len(due) == 0 {
			return false
		}
		for _, delivery := range due {
			select {
			case <-apps.web.loops.over():
				return true
			default:
			}
			if apps.settle(ctx, data, delivery) != nil {
				return true
			}
		}
	}
}

// settle tells an app one thing and writes down how it went: told, to be
// told again later, or given up.
func (apps *apps) settle(ctx context.Context, data *store.Store, delivery store.Delivery) error {
	installed, err := apps.installed(ctx)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(installed, func(one heardBy) bool { return one.installation.ID == delivery.Installation })
	why := "app_gone"
	if delivery.Unread != nil {
		guard.Failed("app told with a token", delivery.Unread)
		why = unreadable
	} else if at >= 0 {
		if why, err = apps.pushInTurn(ctx, installed[at], delivery); err != nil {
			return err
		}
	}
	next, step := int64(0), ""
	if why != "" {
		var told struct {
			Event struct {
				Type      string `json:"type"`
				Execution string `json:"function_execution_id"`
			} `json:"event"`
		}
		delayed := false
		if json.Unmarshal(delivery.Payload, &told) == nil && told.Event.Type == "function_executed" {
			step = told.Event.Execution
		} else if at >= 0 {
			delayed, _ = data.DelayedEvents(ctx, installed[at].app.ID)
		}
		if wait := retryAfter(delivery.Attempts, delayed); at >= 0 && wait > 0 {
			next = apps.web.now().Add(wait).UnixMilli()
		}
	}
	if err := data.Write(ctx, func(writer *store.Writer) error { return writer.SettleDelivery(delivery.ID, why == "", next, why) }); err != nil {
		return err
	}
	// A step's app never told, its step fails now, not a day later.
	if step != "" && next == 0 {
		apps.web.workflows.failedTelling(ctx, data, step, why)
	}
	return nil
}

// Requests to apps' addresses are made so many at a time, however many apps
// there are; those whose last one went unanswered share a few places of their
// own, so that addresses that take an app's whole time to say nothing never
// leave an app that answers without one. An app on a connection it opened
// takes none.
const (
	mostRequests   = 24
	mostUnanswered = 8
)

// pushInTurn is push once there is a place for a request to the app's
// address; an error is of a messenger that ends before.
func (apps *apps) pushInTurn(ctx context.Context, one heardBy, delivery store.Delivery) (string, error) {
	if one.app.Socket {
		return apps.push(ctx, one, delivery), nil
	}
	id := one.installation.ID
	apps.mu.Lock()
	places := apps.places
	if apps.unanswered[id] {
		places = apps.fewPlaces
	}
	apps.mu.Unlock()
	select {
	case places <- struct{}{}:
	case <-apps.web.loops.over():
		return "", errEnding
	case <-ctx.Done():
		return "", ctx.Err()
	}
	defer func() { <-places }()
	why := apps.push(ctx, one, delivery)
	apps.mu.Lock()
	defer apps.mu.Unlock()
	if why == "http_timeout" || why == "connection_failed" {
		apps.unanswered[id] = true
	} else {
		delete(apps.unanswered, id)
	}
	return why, nil
}

var errEnding = errors.New("messenger: begins nothing more")

// delayedTries are how many more times, an hour apart, an app with
// Delayed Events on is told what it missed after its first tries: for a day.
const delayedTries = 24

// retryAfter is how long after a try that failed the next comes, 0 for
// none: the Events API's first tries, then hourly for a day when Delayed Events
// is on — a step's event alone keeps to the first tries, its step failing.
func retryAfter(attempts int, delayed bool) time.Duration {
	switch {
	case attempts < len(retries):
		return retries[attempts]
	case delayed && attempts < len(retries)+delayedTries:
		return time.Hour
	}
	return 0
}

// push tells an app one thing: why it didn't take it, "" when it did.
func (apps *apps) push(ctx context.Context, one heardBy, delivery store.Delivery) string {
	if one.app.Socket {
		envelope := map[string]any{"type": "events_api", "payload": delivery.Payload, "accepts_response_payload": false, "retry_attempt": delivery.Attempts, "retry_reason": delivery.LastError}
		if _, err := apps.ask(ctx, one.app.ID, envelope); err != nil {
			return "timeout"
		}
		return ""
	}
	if one.app.VerifiedURL != one.manifest.Settings.Events.URL {
		if why := apps.verify(ctx, one.app, one.manifest.Settings.Events.URL); why != "" {
			return why
		}
	}
	more := http.Header{}
	if delivery.Attempts > 0 {
		more.Set("X-Slack-Retry-Num", strconv.Itoa(delivery.Attempts))
		more.Set("X-Slack-Retry-Reason", delivery.LastError)
	}
	answer, err := apps.web.request(ctx, one.app, one.manifest.Settings.Events.URL, "application/json", delivery.Payload, more)
	switch {
	case errors.Is(err, store.ErrSealed):
		guard.Failed("an app's signing secret", err)
		return unreadable
	case err != nil && ctx.Err() == nil && strings.Contains(err.Error(), "Timeout"):
		return "http_timeout"
	case err != nil:
		return "connection_failed"
	case answer.status < 200 || answer.status > 299:
		// An app may say it wants no more tries.
		if answer.header.Get("X-Slack-No-Retry") == "1" {
			return ""
		}
		return "http_error"
	}
	return ""
}

// verify asks an address whether it is the app's, as the Events API does: it
// answers the challenge it is sent. Why it isn't, "" when it is.
func (apps *apps) verify(ctx context.Context, app store.App, address string) string {
	challenge := newSecret("", 24)
	body, _ := json.Marshal(map[string]any{"token": app.ClientID, "challenge": challenge, "type": "url_verification"})
	answer, err := apps.web.request(ctx, app, address, "application/json", body, nil)
	if errors.Is(err, store.ErrSealed) {
		guard.Failed("an app's signing secret", err)
		return unreadable
	} else if err != nil {
		return "connection_failed"
	}
	var said struct {
		Challenge string `json:"challenge"`
	}
	if answer.status != http.StatusOK || strings.TrimSpace(string(answer.body)) != challenge && (json.Unmarshal(answer.body, &said) != nil || said.Challenge != challenge) {
		return "challenge_failed"
	}
	data := apps.web.service.Data()
	if err := data.Write(ctx, func(writer *store.Writer) error { return writer.VerifyApp(app.ID, address) }); err != nil {
		return "internal_error"
	}
	apps.forget()
	return ""
}
