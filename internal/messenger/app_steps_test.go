package messenger

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// TestAppStep has an app do a step of a workflow: it is told what the step
// says by its types, asks someone with a button of its own, and what it
// gives goes on to the steps after it; a step it couldn't do ends the run
// with why.
func TestAppStep(t *testing.T) {
	routes, service, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	channel := channelOf(t, routes, admin, "orders")
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": channel}), "join")
	manifest := `{"display_information":{"name":"Stock"},"features":{"bot_user":{"display_name":"Stock"}},"oauth_config":{"scopes":{"bot":["chat:write","chat:write.public"]}},
		"settings":{"socket_mode_enabled":true,"interactivity":{"is_enabled":true},"event_subscriptions":{"bot_events":["function_executed"]}},
		"functions":{"count":{"title":"Count stock","input_parameters":{"who":{"type":"slack#/types/user_id","title":"Who","is_required":true},"many":{"type":"integer","title":"How many"}},
		"output_parameters":{"left":{"type":"integer","title":"Left","is_required":true}}}}}`
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": manifest}), "create")["app_id"].(string)
	ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "install")
	own := ok(t, call(t, routes, admin, "apps.tokens.create", map[string]string{"app_id": app}), "token")["app_token"].(string)
	stock := connect(t, routes, own, func(map[string]any) any { return nil })

	offered := ok(t, call(t, routes, admin, "apps.list", nil), "list")["steps"].([]any)
	if len(offered) != 1 || len(offered[0].(map[string]any)["input_parameters"].([]any)) != 2 || offered[0].(map[string]any)["input_parameters"].([]any)[0].(map[string]any)["name"] != "who" {
		t.Fatalf("the steps of apps: %v", offered)
	}
	kind := offered[0].(map[string]any)["type"].(string)
	if made := ok(t, call(t, routes, admin, "workflows.create", map[string]string{"title": "Short",
		"definition": manifestText(map[string]any{"trigger": map[string]any{"type": "link"}, "steps": []any{step("stock", kind, nil)}})}), "create")["workflow_id"].(string); call(t, routes, admin, "workflows.publish", map[string]string{"workflow_id": made})["error"] != "invalid_workflow" {
		t.Fatal("published without what the app has to be told")
	}
	workflow, published := workflowOf(t, routes, admin, "Stock", map[string]any{"type": "link"},
		step("stock", kind, map[string]any{"who": "{{trigger.user}}", "many": "3"}),
		step("say", "send_channel", map[string]any{"channel": channel, "message": words("{{stock.left}} left")}))
	link := strings.TrimPrefix(published["link"].(string), "/messenger/shortcuts/")

	// Done: what it gives is in the next step's words.
	ok(t, call(t, routes, member, "workflows.triggers.trip", map[string]string{"link": link, "channel": channel}), "trip")
	told := stock.next(t, "events_api")["event"].(map[string]any)
	inputs, token := told["inputs"].(map[string]any), told["bot_access_token"].(string)
	if told["type"] != "function_executed" || told["function"].(map[string]any)["callback_id"] != "count" || inputs["who"] != ids[member] || inputs["many"] != float64(3) {
		t.Fatalf("what it was told: %v", told)
	}
	asked := ok(t, asToken(t, routes, token, "chat.postMessage", map[string]any{"channel": channel, "text": "Sure?", "blocks": []any{map[string]any{"type": "actions", "block_id": "b",
		"elements": []any{map[string]any{"type": "button", "action_id": "yes", "text": map[string]any{"type": "plain_text", "text": "Yes"}}}}}}), "ask")["ts"].(string)
	ok(t, call(t, routes, member, "apps.actions.run", map[string]string{"channel": channel, "ts": asked, "action": `{"block_id":"b","action_id":"yes"}`}), "press")
	pressed := stock.next(t, "interactive")
	if pressed["function_data"].(map[string]any)["execution_id"] != told["function_execution_id"] || pressed["bot_access_token"] == "" {
		t.Fatalf("what it was told of the press: %v", pressed)
	}
	done := map[string]any{"function_execution_id": told["function_execution_id"], "outputs": map[string]any{"left": 7}}
	if got := asToken(t, routes, token, "functions.completeSuccess", map[string]any{"function_execution_id": told["function_execution_id"], "outputs": map[string]any{}}); got["error"] != "parameter_validation_failed" {
		t.Fatalf("done without what it must give: %v", got)
	}
	ok(t, asToken(t, routes, token, "functions.completeSuccess", done), "done")
	until(t, "the next step", func() bool { return has(textsIn(t, routes, admin, channel), "7 left") })
	if got := asToken(t, routes, token, "functions.completeSuccess", done); got["ok"] == true {
		t.Fatalf("its token works after the step is done: %v", got)
	}

	// It couldn't: the run ends with its words.
	ok(t, call(t, routes, member, "workflows.triggers.trip", map[string]string{"link": link, "channel": channel}), "trip again")
	again := stock.next(t, "events_api")["event"].(map[string]any)
	ok(t, asToken(t, routes, again["bot_access_token"].(string), "functions.completeError", map[string]any{"function_execution_id": again["function_execution_id"], "error": "No shelf"}), "couldn't")
	until(t, "the end", func() bool {
		for _, one := range runsOf(t, routes, admin, workflow) {
			if run := one.(map[string]any); run["status"] == "failed" && run["error"] == "app_step_failed" && run["said"] == "No shelf" {
				return true
			}
		}
		return false
	})

	// It never answers: once its time is over, the run ends saying so.
	ok(t, call(t, routes, member, "workflows.triggers.trip", map[string]string{"link": link, "channel": channel}), "trip a third time")
	stock.next(t, "events_api")
	service.web.now = func() time.Time { return time.Now().Add(stepToken + time.Minute) }
	service.web.workflows.due(t.Context())
	until(t, "the end of the unanswered", func() bool {
		for _, one := range runsOf(t, routes, admin, workflow) {
			if run := one.(map[string]any); run["status"] == "failed" && run["error"] == "app_step_timed_out" {
				return true
			}
		}
		return false
	})
}

// A step whose app can't be told — its line to the server not open — fails
// once its telling is given up, not a day later.
func TestAppStepUntold(t *testing.T) {
	was := retries
	retries = nil
	t.Cleanup(func() { retries = was })
	routes, _, _ := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	channel := channelOf(t, routes, admin, "orders")
	manifest := `{"display_information":{"name":"Quiet"},"features":{"bot_user":{"display_name":"Quiet"}},"oauth_config":{"scopes":{"bot":["chat:write"]}},
		"settings":{"socket_mode_enabled":true,"event_subscriptions":{"bot_events":["function_executed"]}},
		"functions":{"wait":{"title":"Wait","input_parameters":{},"output_parameters":{}}}}`
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": manifest}), "create")["app_id"].(string)
	ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "install")
	kind := ok(t, call(t, routes, admin, "apps.list", nil), "list")["steps"].([]any)[0].(map[string]any)["type"].(string)
	workflow, published := workflowOf(t, routes, admin, "Quiet", map[string]any{"type": "link"}, step("quiet", kind, map[string]any{}))
	link := strings.TrimPrefix(published["link"].(string), "/messenger/shortcuts/")
	ok(t, call(t, routes, member, "workflows.triggers.trip", map[string]string{"link": link, "channel": channel}), "trip")
	until(t, "the end of the untold", func() bool {
		for _, one := range runsOf(t, routes, admin, workflow) {
			if run := one.(map[string]any); run["status"] == "failed" && strings.Contains(fmt.Sprint(run["said"]), "couldn't be told") {
				return true
			}
		}
		return false
	})
}
