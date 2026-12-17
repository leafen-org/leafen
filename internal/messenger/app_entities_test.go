package messenger

import (
	"sync"
	"testing"
	"time"

	"leafen.org/leafen/internal/messenger/realtime"
)

const trackerManifest = `{
	"display_information": {"name": "Tracker"},
	"features": {"bot_user": {"display_name": "Tracker"}, "unfurl_domains": ["tracker.test"]},
	"oauth_config": {"scopes": {"bot": ["chat:write", "links:read", "links:write", "channels:read"]}},
	"settings": {"socket_mode_enabled": true, "interactivity": {"is_enabled": true},
		"event_subscriptions": {"bot_events": ["link_shared", "entity_details_requested", "entity_comments_requested"]}}}`

// A Work Object: an app unfurls its link as an entity; opened, the app is
// asked for its details and comments and its answers reach the screen that
// asked; one not of the message, or a trigger not its own, is refused.
func TestWorkObjects(t *testing.T) {
	routes, service, _ := listServer(t)
	const admin = "admin00000000001"
	var mu sync.Mutex
	heard := map[string]realtime.Event{}
	before := service.web.live.Heard
	service.web.live.Heard = func(event realtime.Event) {
		if kind, _ := event["type"].(string); kind == "entity_details" || kind == "entity_comments" {
			mu.Lock()
			heard[kind] = event
			mu.Unlock()
		}
		if before != nil {
			before(event)
		}
	}
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": trackerManifest}), "create")["app_id"].(string)
	bot := ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "install")["bot_token"].(string)
	own := ok(t, call(t, routes, admin, "apps.tokens.create", map[string]string{"app_id": app}), "own token")["app_token"].(string)
	tracker := connect(t, routes, own, func(map[string]any) any { return nil })
	plans := channelOf(t, routes, admin, "plans")
	ts := ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "See <https://tracker.test/7>"}), "a link")["ts"].(string)
	for told := tracker.next(t, "events_api")["event"].(map[string]any); told["type"] != "link_shared"; told = tracker.next(t, "events_api")["event"].(map[string]any) {
	}
	entity := map[string]any{"app_unfurl_url": "https://tracker.test/7", "url": "https://tracker.test/tickets/7", "external_ref": map[string]any{"id": "7", "type": "ticket"},
		"entity_type": "slack#/entities/task", "entity_payload": map[string]any{"attributes": map[string]any{"title": map[string]any{"text": "Synthetic ticket 7"}},
			"fields": map[string]any{"status": map[string]any{"value": "Open", "tag_color": "blue"}}}}
	bad := map[string]any{"app_unfurl_url": "https://tracker.test/7", "entity_type": "slack#/entities/nothing", "external_ref": map[string]any{"id": "7"}}
	if got := asToken(t, routes, bot, "chat.unfurl", map[string]any{"channel": plans, "ts": ts, "metadata": map[string]any{"entities": []any{bad}}}); got["error"] != "invalid_metadata" {
		t.Fatalf("an entity of no kind: %v", got)
	}
	ok(t, asToken(t, routes, bot, "chat.unfurl", map[string]any{"channel": plans, "ts": ts, "metadata": map[string]any{"entities": []any{entity}}}), "unfurl as an entity")
	opened := ok(t, call(t, routes, admin, "entities.open", map[string]string{"channel": plans, "ts": ts, "url": "https://tracker.test/7", "request": "r1"}), "open")
	if opened["asked"] != true || opened["entity"].(map[string]any)["entity_type"] != "slack#/entities/task" {
		t.Fatalf("opened: %v", opened)
	}
	asked := tracker.next(t, "events_api")["event"].(map[string]any)
	if asked["type"] != "entity_details_requested" || asked["entity_url"] != "https://tracker.test/tickets/7" || asked["trigger_id"] == nil || asked["channel"] != plans {
		t.Fatalf("asked: %v", asked)
	}
	if got := asToken(t, routes, bot, "entity.presentDetails", map[string]any{"trigger_id": "1.nothing"}); got["error"] != "invalid_trigger_id" {
		t.Fatalf("a trigger of nothing: %v", got)
	}
	ok(t, asToken(t, routes, bot, "entity.presentDetails", map[string]any{"trigger_id": asked["trigger_id"],
		"metadata": map[string]any{"entity_type": "slack#/entities/task", "url": "https://tracker.test/tickets/7", "external_ref": map[string]any{"id": "7"},
			"entity_payload": map[string]any{"attributes": map[string]any{"title": map[string]any{"text": "Synthetic ticket 7"}}}}}), "present details")
	ok(t, call(t, routes, admin, "entities.comments", map[string]string{"channel": plans, "ts": ts, "url": "https://tracker.test/7", "request": "r2"}), "comments")
	asked = tracker.next(t, "events_api")["event"].(map[string]any)
	if asked["type"] != "entity_comments_requested" {
		t.Fatalf("asked for comments: %v", asked)
	}
	if got := asToken(t, routes, bot, "entity.presentComments", map[string]any{"trigger_id": asked["trigger_id"], "comments": []any{map[string]any{"id": "c1", "can_delete": true}}}); got["error"] != "missing_delete_action_id" {
		t.Fatalf("a comment deleted by nothing: %v", got)
	}
	until(t, "the details on the screen", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return heard["entity_details"]["request"] == "r1"
	})
	if got := call(t, routes, admin, "entities.open", map[string]string{"channel": plans, "ts": ts, "url": "https://tracker.test/8"}); got["error"] != "entity_not_found" {
		t.Fatalf("no such entity: %v", got)
	}
	_ = time.Second
}
