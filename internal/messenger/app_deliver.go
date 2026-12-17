package messenger

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"

	"leafen.org/leafen/internal/messenger/store"
)

// What apps hear, delivered: each event sent to its app's address, signed,
// again later when it wasn't taken, and an address checked before it is
// taken as one.

// deliver tells apps what waits to be told them, each app its own in order
// beside the others.
func (apps *apps) deliver(ctx context.Context) {
	data := apps.web.service.Data()
	if data == nil {
		return
	}
	installed, err := apps.installed(ctx)
	if err != nil || len(installed) == 0 {
		return
	}
	due, err := data.DueDeliveries(ctx, apps.web.now(), 200)
	if err != nil || len(due) == 0 {
		return
	}
	waiting := map[string][]store.Delivery{}
	for _, one := range due {
		waiting[one.Installation] = append(waiting[one.Installation], one)
	}
	var all sync.WaitGroup
	for installation, list := range waiting {
		at := slices.IndexFunc(installed, func(one heardBy) bool { return one.installation.ID == installation })
		all.Go(func() {
			for _, delivery := range list {
				why := "app_gone"
				if at >= 0 {
					why = apps.push(ctx, installed[at], delivery)
				}
				next := int64(0)
				if why != "" && at >= 0 && delivery.Attempts < len(retries) {
					next = apps.web.now().Add(retries[delivery.Attempts]).UnixMilli()
				}
				_ = data.Write(ctx, func(writer *store.Writer) error { return writer.SettleDelivery(delivery.ID, why == "", next, why) })
				// A step's app never told, its step fails now, not a day later.
				if why != "" && next == 0 {
					var told struct {
						Event struct {
							Type      string `json:"type"`
							Execution string `json:"function_execution_id"`
						} `json:"event"`
					}
					if json.Unmarshal(delivery.Payload, &told) == nil && told.Event.Type == "function_executed" {
						apps.web.workflows.failedTelling(ctx, data, told.Event.Execution, why)
					}
				}
			}
		})
	}
	all.Wait()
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

// verify asks an address whether it is the app's, as Slack does: it
// answers the challenge it is sent. Why it isn't, "" when it is.
func (apps *apps) verify(ctx context.Context, app store.App, address string) string {
	challenge := newSecret("", 24)
	body, _ := json.Marshal(map[string]any{"token": app.ClientID, "challenge": challenge, "type": "url_verification"})
	answer, err := apps.web.request(ctx, app, address, "application/json", body, nil)
	if err != nil {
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
