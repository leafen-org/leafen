package messenger

import (
	"strings"
	"testing"
)

// A step that finds more items than a repeat takes fails, saying so: never
// some of them given as all.
func TestWorkflowFindsMany(t *testing.T) {
	routes, _, _ := listServer(t)
	const admin = "admin00000000001"
	list := ok(t, call(t, routes, admin, "slackLists.create", map[string]string{"name": "Many",
		"schema": `[{"key":"name","name":"Name","type":"text","is_primary_column":true}]`}), "lists.create")["list_id"].(string)
	name := listColumn(t, ok(t, call(t, routes, admin, "slackLists.info", map[string]string{"list_id": list}), "info"), "name")
	for range 101 {
		ok(t, call(t, routes, admin, "slackLists.items.create", map[string]string{"list_id": list,
			"initial_fields": asJSON(t, []map[string]any{{"column_id": name, "text": "synthetic"}})}), "item")
	}
	find, published := workflowOf(t, routes, admin, "Find", map[string]any{"type": "link"}, step("look", "list_find", map[string]any{"list": list}))
	ok(t, call(t, routes, admin, "workflows.triggers.trip", map[string]string{"link": strings.TrimPrefix(published["link"].(string), "/messenger/shortcuts/")}), "trip")
	until(t, "too many found", func() bool {
		run := runsOf(t, routes, admin, find)[0].(map[string]any)
		return run["status"] == "failed" && run["error"] == "too_many_items"
	})
}
