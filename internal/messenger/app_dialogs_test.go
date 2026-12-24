package messenger

import (
	"sync"
	"testing"

	"leafen.org/leafen/internal/messenger/realtime"
)

// A dialog, the Web API's older window: opened by a command's trigger on the
// screen that ran it, refused when it is not one; submitted, the app hears
// dialog_submission and its errors keep the window; cancelled, it hears
// dialog_cancellation as it asked.
func TestDialogs(t *testing.T) {
	routes, service, _ := listServer(t)
	const admin = "admin00000000001"
	var mu sync.Mutex
	var opened realtime.Event
	before := service.web.live.Heard
	service.web.live.Heard = func(event realtime.Event) {
		if event["type"] == "dialog_open" {
			mu.Lock()
			opened = event
			mu.Unlock()
		}
		if before != nil {
			before(event)
		}
	}
	channel := channelOf(t, routes, admin, "deploys")
	_, token, own := installedBot(t, routes, admin)
	triggers := make(chan string, 4)
	app := connect(t, routes, own, func(told map[string]any) any {
		payload, _ := told["payload"].(map[string]any)
		switch {
		case told["type"] == "slash_commands":
			triggers <- payload["trigger_id"].(string)
			return map[string]any{}
		case payload["type"] == "dialog_submission" && payload["submission"].(map[string]any)["why"] == "no":
			return map[string]any{"errors": []any{map[string]any{"name": "why", "error": "Say more"}}}
		}
		return nil
	})
	dialog := map[string]any{"callback_id": "why", "title": "Why", "notify_on_cancel": true, "state": "s1",
		"elements": []any{map[string]any{"type": "textarea", "label": "Why", "name": "why"}}}
	if got := asToken(t, routes, token, "dialog.open", map[string]any{"trigger_id": "1.nothing", "dialog": dialog}); got["error"] != "invalid_trigger" {
		t.Fatalf("no trigger: %v", got)
	}
	if got := asToken(t, routes, token, "dialog.open", map[string]any{"trigger_id": "1.nothing", "dialog": map[string]any{"title": "Far too long for a dialog's title"}}); got["error"] != "validation_errors" {
		t.Fatalf("a dialog that is none: %v", got)
	}
	ok(t, call(t, routes, admin, "apps.commands.run", map[string]string{"channel": channel, "command": "/deploy", "text": "x"}), "command")
	ok(t, asToken(t, routes, token, "dialog.open", map[string]any{"trigger_id": <-triggers, "dialog": dialog}), "open")
	until(t, "the dialog on the screen", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return opened != nil
	})
	id := opened["dialog_id"].(string)
	said := ok(t, call(t, routes, admin, "apps.dialogs.submit", map[string]string{"dialog_id": id, "submission": `{"why":"no"}`}), "submit wrong")
	if errs, _ := said["errors"].([]any); len(errs) != 1 {
		t.Fatalf("its errors: %v", said)
	}
	if told := app.next(t, "interactive"); told["type"] != "dialog_submission" || told["callback_id"] != "why" || told["state"] != "s1" {
		t.Fatalf("submitted: %v", told)
	}
	ok(t, call(t, routes, admin, "apps.dialogs.cancel", map[string]string{"dialog_id": id}), "cancel")
	if told := app.next(t, "interactive"); told["type"] != "dialog_cancellation" {
		t.Fatalf("cancelled: %v", told)
	}
	if got := call(t, routes, admin, "apps.dialogs.submit", map[string]string{"dialog_id": id, "submission": "{}"}); got["error"] != "dialog_not_found" {
		t.Fatalf("one closed: %v", got)
	}
}
