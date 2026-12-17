package messenger

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// until waits for something the workflows do beside the requests: up to 20
// seconds, as a busy machine runs them late (5 timed out at a load of 35).
func until(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); {
		if done() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("never came: %s", what)
}

// words is a message step's message: plain words, the values they name as
// its builder writes them.
func words(text string) []any {
	return []any{map[string]any{"type": "rich_text", "elements": []any{map[string]any{"type": "rich_text_section", "elements": []any{map[string]any{"type": "text", "text": text}}}}}}
}

func step(id, kind string, inputs map[string]any) map[string]any {
	return map[string]any{"id": id, "type": kind, "inputs": inputs}
}

// workflowOf makes a workflow of a definition and publishes it.
func workflowOf(t *testing.T, routes http.Handler, who, title string, trigger map[string]any, steps ...map[string]any) (string, map[string]any) {
	t.Helper()
	id := ok(t, call(t, routes, who, "workflows.create", map[string]string{"title": title,
		"definition": asJSON(t, map[string]any{"trigger": trigger, "steps": steps})}), "workflows.create")["workflow_id"].(string)
	return id, ok(t, call(t, routes, who, "workflows.publish", map[string]string{"workflow_id": id}), "workflows.publish")
}

func runsOf(t *testing.T, routes http.Handler, who, workflow string) []any {
	t.Helper()
	return ok(t, call(t, routes, who, "workflows.runs.list", map[string]string{"workflow_id": workflow}), "runs.list")["runs"].([]any)
}

func textsIn(t *testing.T, routes http.Handler, who, channel string) []string {
	t.Helper()
	texts := []string{}
	for _, message := range ok(t, call(t, routes, who, "conversations.history", map[string]string{"channel": channel}), "history")["messages"].([]any) {
		text, _ := message.(map[string]any)["text"].(string)
		texts = append(texts, text)
	}
	return texts
}

func has(texts []string, want string) bool {
	for _, text := range texts {
		if strings.Contains(text, want) {
			return true
		}
	}
	return false
}

func channelOf(t *testing.T, routes http.Handler, who, name string) string {
	t.Helper()
	return ok(t, call(t, routes, who, "conversations.create", map[string]string{"name": name}), "conversations.create")["channel"].(map[string]any)["id"].(string)
}

// TestWorkflowForm publishes a workflow a link starts: its form opens for
// whoever pressed it, what they answer chooses the way on, goes into a list
// and into a message of the workflow's own bot, whose button someone else
// presses; and its answers read back as a CSV.
func TestWorkflowForm(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	channel := channelOf(t, routes, admin, "requests")
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": channel}), "join")
	list := ok(t, call(t, routes, admin, "slackLists.create", map[string]string{"name": "Requests",
		"schema": `[{"key":"name","name":"Name","type":"text","is_primary_column":true}]`}), "lists.create")["list_id"].(string)
	name := listColumn(t, ok(t, call(t, routes, admin, "slackLists.info", map[string]string{"list_id": list}), "info"), "name")

	form := step("ask", "form", map[string]any{"title": "Request", "questions": []any{
		map[string]any{"id": "what", "label": "What?", "type": "short", "required": true},
		map[string]any{"id": "size", "label": "Size", "type": "select", "options": []string{"Big", "Small"}},
	}})
	split := map[string]any{"id": "split", "type": "branch", "branches": []any{
		map[string]any{"id": "big", "conditions": []any{map[string]any{"variable": "ask.size", "operator": "is", "value": "Big"}},
			"steps": []any{step("say", "send_channel", map[string]any{"channel": channel, "message": words("Big one: {{ask.what}}"),
				"buttons": []any{map[string]any{"id": "yes", "label": "Approve"}}}),
				step("thanks", "send_user", map[string]any{"users": []string{"{{ask.user}}"}, "message": words("{{say.user}} said {{say.button}}")})}},
		map[string]any{"id": "rest", "steps": []any{step("small", "send_channel", map[string]any{"channel": channel, "message": words("Small one: {{ask.what}}")})}},
	}}
	keep := step("keep", "list_add", map[string]any{"list": list, "cells": map[string]string{name: "{{ask.what}}"}})

	draft := ok(t, call(t, routes, admin, "workflows.create", map[string]string{"title": "Draft"}), "create")["workflow_id"].(string)
	if got := call(t, routes, admin, "workflows.publish", map[string]string{"workflow_id": draft}); got["error"] != "invalid_workflow" {
		t.Fatalf("published with nothing in it: %v", got)
	}
	if got := call(t, routes, member, "workflows.info", map[string]string{"workflow_id": draft}); got["error"] != "workflow_not_found" {
		t.Fatalf("someone else reads what isn't published: %v", got)
	}

	workflow, published := workflowOf(t, routes, admin, "Requests", map[string]any{"type": "link"}, form, keep, split)
	link := strings.TrimPrefix(published["link"].(string), "/messenger/shortcuts/")
	seen := ok(t, call(t, routes, member, "workflows.info", map[string]string{"link": link}), "info")["workflow"].(map[string]any)
	if seen["title"] != "Requests" || seen["definition"] != nil || seen["can_manage"] != false {
		t.Fatalf("a workflow as whoever may start it reads it: %v", seen)
	}
	if got := call(t, routes, member, "workflows.update", map[string]string{"workflow_id": workflow, "title": "Mine"}); got["error"] != "restricted_action" {
		t.Fatalf("someone else changed it: %v", got)
	}

	run := ok(t, call(t, routes, member, "workflows.triggers.trip", map[string]string{"link": link, "channel": channel}), "trip")["run_id"].(string)
	waiting := func() []any {
		return ok(t, call(t, routes, member, "workflows.runs.waiting", nil), "waiting")["runs"].([]any)
	}
	until(t, "the form", func() bool { return len(waiting()) == 1 })
	open := waiting()[0].(map[string]any)["form"].(map[string]any)
	if open["title"] != "Request" || len(open["questions"].([]any)) != 2 {
		t.Fatalf("the form: %v", open)
	}
	submit := func(who string, answers string) map[string]any {
		return call(t, routes, who, "workflows.steps.submit", map[string]string{"run_id": run, "step": "ask", "answers": answers})
	}
	if got := submit(member, `{"size":"Big"}`); got["ok"] == true {
		t.Fatalf("a required question left empty: %v", got)
	}
	if got := submit(admin, `{"what":"A chair"}`); got["ok"] == true {
		t.Fatalf("someone else filled in the form: %v", got)
	}
	ok(t, submit(member, `{"what":"A chair","size":"Big"}`), "submit")
	if got := submit(member, `{"what":"Twice","size":"Big"}`); got["error"] != "already_answered" {
		t.Fatalf("answered twice: %v", got)
	}
	until(t, "the message", func() bool { return has(textsIn(t, routes, admin, channel), "Big one: A chair") })
	items := ok(t, call(t, routes, admin, "slackLists.items.list", map[string]string{"list_id": list}), "items")["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("the list's items: %v", items)
	}

	message := ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": channel}), "history")["messages"].([]any)[0].(map[string]any)
	if message["bot_id"] != workflow || message["bot_profile"].(map[string]any)["name"] != "Requests" {
		t.Fatalf("whom the message is from: %v", message)
	}
	blocks := message["blocks"].([]any)
	button := blocks[len(blocks)-1].(map[string]any)["elements"].([]any)[0].(map[string]any)
	press := map[string]string{"channel": channel, "ts": message["ts"].(string), "value": button["value"].(string)}
	ok(t, call(t, routes, admin, "workflows.steps.press", press), "press")
	if got := call(t, routes, admin, "workflows.steps.press", press); got["ok"] == true {
		t.Fatalf("pressed twice: %v", got)
	}
	until(t, "the end", func() bool {
		return runsOf(t, routes, admin, workflow)[0].(map[string]any)["status"] == "completed"
	})
	after := ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": channel}), "history")["messages"].([]any)[0].(map[string]any)
	if text := asJSON(t, after["blocks"]); strings.Contains(text, `"actions"`) || !strings.Contains(text, ids[admin]) {
		t.Fatalf("the message after its button was pressed: %s", text)
	}
	people := ok(t, call(t, routes, member, "conversations.list", map[string]string{"types": "im"}), "list")["channels"].([]any)
	said := false
	for _, one := range people {
		said = said || has(textsIn(t, routes, member, one.(map[string]any)["id"].(string)), "said Approve")
	}
	if !said {
		t.Fatalf("the bot's direct message: %v", people)
	}

	answersOf := func() string {
		t.Helper()
		got := ok(t, call(t, routes, admin, "workflows.responses", map[string]string{"workflow_id": workflow}), "responses")
		status, _, text := raw(t, routes, http.MethodGet, got["download_url"].(string), "")
		if status != http.StatusOK || got["count"] != 1.0 {
			t.Fatalf("the answers' download: %d %v", status, got)
		}
		return text
	}
	if text := answersOf(); !strings.Contains(text, "What?,Size") || !strings.Contains(text, "Mo Member,A chair,Big") {
		t.Fatalf("the answers: %s", text)
	}
	if status, _, _ := raw(t, routes, http.MethodGet, "/messenger/workflow-answers/"+workflow+"/answers.csv?as=x&exp=1&sig=x", ""); status != http.StatusForbidden {
		t.Fatalf("a link made up opens: %d", status)
	}
	// A question taken out of the draft keeps its answers, under its name.
	ok(t, call(t, routes, admin, "workflows.update", map[string]string{"workflow_id": workflow, "definition": asJSON(t, map[string]any{"trigger": map[string]any{"type": "link"},
		"steps": []any{step("ask", "form", map[string]any{"title": "Request", "questions": []any{map[string]any{"id": "what", "label": "What?", "type": "short", "required": true}}})}})}), "a question out")
	if text := answersOf(); !strings.Contains(text, "What?,Size") || !strings.Contains(text, "Mo Member,A chair,Big") {
		t.Fatalf("the answers to a question taken out: %s", text)
	}
	copied := ok(t, call(t, routes, member, "workflows.duplicate", map[string]string{"workflow_id": workflow}), "duplicate")["workflow_id"].(string)
	if mine := ok(t, call(t, routes, member, "workflows.info", map[string]string{"workflow_id": copied}), "info")["workflow"].(map[string]any); mine["is_published"] != false || mine["can_manage"] != true {
		t.Fatalf("a copy: %v", mine)
	}

	// A channel has it at its top; it goes with the workflow.
	ok(t, call(t, routes, admin, "workflows.featured.add", map[string]string{"channel_id": channel, "trigger_ids": link}), "featured.add")
	featured := func() []any {
		return ok(t, call(t, routes, member, "workflows.featured.list", map[string]string{"channel_ids": channel}), "featured")["featured_workflows"].([]any)[0].(map[string]any)["triggers"].([]any)
	}
	if got := featured(); len(got) != 1 {
		t.Fatalf("a channel's workflows: %v", got)
	}
	ok(t, call(t, routes, admin, "workflows.delete", map[string]string{"workflow_id": workflow}), "delete")
	if got := featured(); len(got) != 0 {
		t.Fatalf("a deleted workflow stays: %v", got)
	}
	if got := call(t, routes, member, "workflows.triggers.trip", map[string]string{"link": link}); got["error"] != "workflow_not_found" {
		t.Fatalf("a deleted workflow starts: %v", got)
	}
}

// TestWorkflowStarts starts workflows by what happens: words in a message, a
// reaction (once a message), someone joining, a list's item, a web request.
// What a workflow does starts none.
func TestWorkflowStarts(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	watched, told := channelOf(t, routes, admin, "watched"), channelOf(t, routes, admin, "told")
	tell := func(text string) map[string]any {
		return step("say", "send_channel", map[string]any{"channel": told, "message": words(text)})
	}
	count := func(workflow string) int { return len(runsOf(t, routes, admin, workflow)) }

	keyword, _ := workflowOf(t, routes, admin, "Words", map[string]any{"type": "keyword", "channels": []string{watched}, "groups": [][]string{{"help", "printer"}, {"fire"}}},
		tell("Someone said {{trigger.text}}"))
	joined, _ := workflowOf(t, routes, admin, "Welcome", map[string]any{"type": "joined", "channels": []string{watched}}, tell("{{trigger.user}} came"))
	react, _ := workflowOf(t, routes, admin, "Tickets", map[string]any{"type": "reaction", "channels": []string{watched}, "emoji": "ticket", "once": true},
		step("reply", "reply", map[string]any{"to": "{{trigger.message}}", "message": words("Printer fire help: taken")}))

	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": watched}), "join")
	until(t, "the welcome", func() bool { return count(joined) == 1 })

	say := func(text string) string {
		return ok(t, call(t, routes, member, "chat.postMessage", map[string]string{"channel": watched, "text": text}), "post")["ts"].(string)
	}
	say("Help, please")
	ts := say("HELP — the printer stopped")
	until(t, "the words", func() bool { return count(keyword) == 1 })
	until(t, "the message about them", func() bool { return has(textsIn(t, routes, admin, told), "the printer stopped") })

	for _, who := range []string{admin, member} {
		ok(t, call(t, routes, who, "reactions.add", map[string]string{"channel": watched, "timestamp": ts, "name": "ticket"}), "react")
	}
	ok(t, call(t, routes, admin, "reactions.add", map[string]string{"channel": watched, "timestamp": ts, "name": "eyes"}), "react")
	until(t, "the reply", func() bool {
		return len(ok(t, call(t, routes, admin, "conversations.replies", map[string]string{"channel": watched, "ts": ts}), "replies")["messages"].([]any)) == 2
	})
	if got := count(react); got != 1 {
		t.Fatalf("started %d times for one message", got)
	}
	// The workflow's own reply holds the words and starts nothing.
	if got := count(keyword); got != 1 {
		t.Fatalf("a workflow's message started another: %d", got)
	}

	hook, published := workflowOf(t, routes, admin, "Hook", map[string]any{"type": "webhook", "variables": []any{map[string]any{"key": "status", "type": "text"}, map[string]any{"key": "count", "type": "number"}}},
		tell("Build {{trigger.status}} {{trigger.count}}"))
	send := func(path, body string) (int, map[string]any) {
		request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		response := httptest.NewRecorder()
		routes.ServeHTTP(response, request)
		answer := map[string]any{}
		_ = json.Unmarshal(response.Body.Bytes(), &answer)
		return response.Code, answer
	}
	address := published["webhook"].(string)
	if code, _ := send(address[:len(address)-3]+"xyz", `{}`); code != http.StatusNotFound {
		t.Fatalf("another secret: %d", code)
	}
	if _, answer := send(address, `{"status":"green"}`); answer["error"] != "missing_variable" {
		t.Fatalf("without a value: %v", answer)
	}
	if code, answer := send(address, `{"status":"green","count":7}`); code != http.StatusOK {
		t.Fatalf("the web request: %d %v", code, answer)
	}
	until(t, "the build", func() bool { return has(textsIn(t, routes, admin, told), "Build green 7") })
	ok(t, call(t, routes, admin, "workflows.unpublish", map[string]string{"workflow_id": hook}), "unpublish")
	if code, _ := send(address, `{"status":"green","count":7}`); code != http.StatusNotFound {
		t.Fatalf("an unpublished workflow's address: %d", code)
	}

	list := ok(t, call(t, routes, admin, "slackLists.create", map[string]string{"name": "Bugs",
		"schema": `[{"key":"name","name":"Name","type":"text","is_primary_column":true},{"key":"stage","name":"Stage","type":"select","options":{"choices":[{"value":"new","label":"New"},{"value":"fixed","label":"Fixed"}]}}]`}), "create")["list_id"].(string)
	info := ok(t, call(t, routes, admin, "slackLists.info", map[string]string{"list_id": list}), "info")
	name, stage := listColumn(t, info, "name"), listColumn(t, info, "stage")
	fixed, _ := workflowOf(t, routes, admin, "Fixed", map[string]any{"type": "list_item", "list": list, "on": "updated", "column": stage, "equals": "Fixed"},
		tell("Fixed: {{trigger."+name+"}}"))
	item := ok(t, call(t, routes, admin, "slackLists.items.create", map[string]string{"list_id": list,
		"initial_fields": asJSON(t, []map[string]any{{"column_id": name, "text": "A crash"}})}), "item")["item"].(map[string]any)["id"].(string)
	set := func(choice string) {
		ok(t, call(t, routes, admin, "slackLists.items.update", map[string]string{"list_id": list,
			"cells": asJSON(t, []map[string]any{{"row_id": item, "column_id": stage, "select": []string{choice}}})}), "update")
	}
	set("new")
	set("fixed")
	until(t, "the fix", func() bool { return has(textsIn(t, routes, admin, told), "Fixed: A crash") })
	if got := count(fixed); got != 1 {
		t.Fatalf("started %d times", got)
	}
}

// TestWorkflowWaits goes over a repeat, waits for a time, and is ended by
// someone; one whose step can't be done says where.
func TestWorkflowWaits(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin = "admin00000000001"
	channel := channelOf(t, routes, admin, "slow")
	trip := func(link any) {
		ok(t, call(t, routes, admin, "workflows.triggers.trip", map[string]string{"link": strings.TrimPrefix(link.(string), "/messenger/shortcuts/")}), "trip")
	}
	again := step("again", "repeat", map[string]any{"times": "3"})
	again["steps"] = []any{step("say", "send_channel", map[string]any{"channel": channel, "message": words("Round {{again.number}}")})}
	slow, published := workflowOf(t, routes, admin, "Slow", map[string]any{"type": "link"}, again, step("rest", "delay", map[string]any{"seconds": "3600"}))
	trip(published["link"])
	run := func(workflow string) map[string]any { return runsOf(t, routes, admin, workflow)[0].(map[string]any) }
	until(t, "the wait", func() bool { return run(slow)["status"] == "waiting" })
	texts := textsIn(t, routes, admin, channel)
	if !has(texts, "Round 1") || !has(texts, "Round 3") || has(texts, "Round 4") {
		t.Fatalf("the rounds: %v", texts)
	}
	ok(t, call(t, routes, admin, "workflows.runs.cancel", map[string]string{"run_id": run(slow)["id"].(string)}), "cancel")
	if got := run(slow)["status"]; got != "canceled" {
		t.Fatalf("ended: %v", got)
	}

	lost, published := workflowOf(t, routes, admin, "Lost", map[string]any{"type": "link"},
		step("first", "send_channel", map[string]any{"channel": channel, "message": words("Here")}),
		step("second", "send_channel", map[string]any{"channel": "C0NOSUCHCHANNEL", "message": words("There")}))
	trip(published["link"])
	until(t, "the failure", func() bool { return run(lost)["status"] == "failed" })
	if got := run(lost); got["error"] != "channel_not_found" || got["error_step"] != "second" {
		t.Fatalf("why: %v", got)
	}

	// More turns than a repeat takes is refused as it is published, written
	// as a number (a variable's is held to it as the step runs, which fails
	// it, never fewer said to be done).
	many := step("many", "repeat", map[string]any{"times": "300"})
	many["steps"] = []any{step("say", "send_channel", map[string]any{"channel": channel, "message": words("Turn {{many.number}}")})}
	often := ok(t, call(t, routes, admin, "workflows.create", map[string]string{"title": "Often",
		"definition": asJSON(t, map[string]any{"trigger": map[string]any{"type": "link"}, "steps": []any{many}})}), "workflows.create")["workflow_id"].(string)
	if got := call(t, routes, admin, "workflows.publish", map[string]string{"workflow_id": often}); got["error"] != "invalid_workflow" || !strings.Contains(fmt.Sprint(got["detail"]), "too_many_items") {
		t.Fatalf("too many turns published: %v", got)
	}
}
