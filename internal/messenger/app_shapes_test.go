package messenger

import (
	"encoding/json"
	"testing"
)

// What an app gives to be drawn is refused where it is of another kind than
// its place takes, and an attachment keeps what its card takes.
func TestAppShapes(t *testing.T) {
	read := func(raw string) map[string]any {
		t.Helper()
		value := map[string]any{}
		if err := json.Unmarshal([]byte(raw), &value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	entity := func(payload string) map[string]any {
		return read(`{"entity_type":"slack#/entities/task","external_ref":{"id":"7"},"entity_payload":{"attributes":{"title":{"text":"T"}}` + payload + `}}`)
	}
	for payload, want := range map[string]bool{
		``: true,
		`,"custom_fields":[{"key":"due","label":"Due","type":"slack#/types/timestamp","value":1790000000}]`:       true,
		`,"custom_fields":[{"key":"due","label":"Due","type":"slack#/types/timestamp","value":"1790000000"}]`:     true,
		`,"custom_fields":[{"key":"due","label":"Due","type":"slack#/types/timestamp","value":"2026-12-15"}]`:     false,
		`,"custom_fields":[{"key":"due","label":"Due","type":"slack#/types/timestamp","value":1790000000000000}]`: false,
		`,"custom_fields":{"due":"x"}`:                   false,
		`,"fields":{"status":{"value":{"a":1}}}`:         false,
		`,"fields":{"status":{"value":"Open"}}`:          true,
		`,"display_order":"status"`:                      false,
		`,"actions":{"primary_actions":{"text":"Go"}}`:   false,
		`,"actions":{"primary_actions":[{"text":"Go"}]}`: true,
	} {
		if got := checkEntity(entity(payload)); got != want {
			t.Errorf("%s: %v, want %v", payload, got, want)
		}
	}
	dialog := func(element string) map[string]any {
		return read(`{"title":"Why","callback_id":"c","elements":[{"type":"select","name":"a","label":"A"` + element + `}]}`)
	}
	for element, want := range map[string]bool{`,"options":[{"label":"x","value":"y"}]`: true, `,"options":{"label":"x"}`: false, `,"option_groups":"x"`: false, `,"max_length":"ten"`: false} {
		if got := len(checkDialog(dialog(element))) == 0; got != want {
			t.Errorf("%s: %v, want %v", element, got, want)
		}
	}
	if !commentsShaped(read(`{"id":"c","timestamp":1790000000}`)) || commentsShaped(read(`{"id":"c","timestamp":"yesterday"}`)) || commentsShaped(read(`{"id":"c","comment":"x"}`)) {
		t.Error("comments")
	}
	card := read(`{"title":7,"text":{"a":1},"fields":[{"title":"Count","value":3},"x"],"ts":"soon","footer":true}`)
	shapeCard(card)
	if raw, _ := json.Marshal(card); string(raw) != `{"fields":[{"short":false,"title":"Count","value":"3"}],"footer":"true","title":"7"}` {
		t.Errorf("the card: %s", raw)
	}
	whole := read(`{"fields":"x","ts":1790000000}`)
	shapeCard(whole)
	if raw, _ := json.Marshal(whole); string(raw) != `{"fields":[],"ts":1790000000}` {
		t.Errorf("another: %s", raw)
	}
}

// An agent that says only what it is has no prompts and no actions: lists
// with nothing in them, never null.
func TestAgentOfFewWords(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin = "admin00000000001"
	manifest := `{"display_information":{"name":"Few words"},"features":{"bot_user":{"display_name":"few"},"agent_view":{"agent_description":"Answers"}},"oauth_config":{"scopes":{"bot":["chat:write"]}}}`
	app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": manifest}), "create")["app_id"].(string)
	agent := ok(t, call(t, routes, admin, "apps.info", map[string]string{"app_id": app}), "info")["app"].(map[string]any)["agent"].(map[string]any)
	for _, name := range []string{"suggested_prompts", "actions"} {
		if list, ok := agent[name].([]any); !ok || len(list) != 0 {
			t.Fatalf("%s: %v", name, agent[name])
		}
	}
}
