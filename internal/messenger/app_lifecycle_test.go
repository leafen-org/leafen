package messenger

import (
	"testing"
	"time"
)

const watcherManifest = `
display_information:
  name: Watcher
features:
  bot_user:
    display_name: watcher
oauth_config:
  scopes:
    bot: [chat:write]
    user: [admin.apps:read]
settings:
  socket_mode_enabled: true
  event_subscriptions:
    bot_events: [app_installed]
    user_events: [app_deleted]
`

// The organization's other apps hear one installed (by their bot) and
// deleted (for a person with admin.apps:read), as Slack's org-wide apps.
func TestAppInstalledAndDeleted(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin = "admin00000000001"
	watcher := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": watcherManifest}), "create the watcher")["app_id"].(string)
	ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": watcher}), "install the watcher")
	own, _ := ok(t, call(t, routes, admin, "apps.tokens.create", map[string]string{"app_id": watcher}), "apps.tokens.create")["app_token"].(string)
	listening := connect(t, routes, own, func(map[string]any) any { return nil })
	app, _, _ := installedBot(t, routes, admin)
	heard := func(kind string) map[string]any {
		deadline := time.After(5 * time.Second)
		for {
			select {
			case told := <-listening.told:
				payload, _ := told["payload"].(map[string]any)
				if event, _ := payload["event"].(map[string]any); event["type"] == kind {
					return event
				}
			case <-deadline:
				t.Fatalf("the watcher never heard %s", kind)
			}
		}
	}
	if event := heard("app_installed"); event["app_id"] != app || event["app_name"] != "Deploy Bot" || event["user_id"] == nil || event["team_id"] == nil {
		t.Fatalf("app_installed: %v", event)
	}
	ok(t, call(t, routes, admin, "apps.manifest.delete", map[string]string{"app_id": app}), "delete the bot")
	if event := heard("app_deleted"); event["app_id"] != app || event["user_id"] != nil {
		t.Fatalf("app_deleted: %v", event)
	}
}
