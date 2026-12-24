package messenger

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func asJSON(t *testing.T, value any) string {
	t.Helper()
	text, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// listColumn is the ID of a list's column by its key.
func listColumn(t *testing.T, info map[string]any, key string) string {
	t.Helper()
	list := info["list"].(map[string]any)["list_metadata"].(map[string]any)
	for _, column := range list["schema"].([]any) {
		if column := column.(map[string]any); column["key"] == key || column["type"] == key {
			return column["id"].(string)
		}
	}
	t.Fatalf("no column %q", key)
	return ""
}

// listServer is a workspace with its three people in it, and their IDs.
func listServer(t *testing.T) (http.Handler, *Service, map[string]string) {
	t.Helper()
	routes, service := serverWith(t)
	ok(t, call(t, routes, "admin00000000001", "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ids := map[string]string{}
	for _, who := range []string{"admin00000000001", "member0000000002", "third00000000003"} {
		ok(t, call(t, routes, who, "team.info", nil), "team.info")
		ids[who] = ok(t, call(t, routes, who, "auth.test", nil), "auth.test")["user_id"].(string)
	}
	return routes, service, ids
}

// TestLists makes a list by the Web API's methods, fills and changes its items,
// gives it to someone, and reads it back through a view, a CSV and a copy.
func TestLists(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	list := ok(t, call(t, routes, admin, "slackLists.create", map[string]string{"name": "Plan", "todo_mode": "true",
		"schema": `[{"key":"task","name":"Task","type":"text","is_primary_column":true},{"key":"stage","name":"Stage","type":"select","options":{"choices":[{"value":"todo","label":"To do"},{"value":"done","label":"Done"}]}},{"key":"votes","name":"Votes","type":"vote"}]`}), "create")["list_id"].(string)
	info := func(who string) map[string]any {
		return call(t, routes, who, "slackLists.info", map[string]string{"list_id": list})
	}
	about := ok(t, info(admin), "info")
	task, stage, votes := listColumn(t, about, "task"), listColumn(t, about, "stage"), listColumn(t, about, "votes")
	assignee, done := listColumn(t, about, "todo_assignee"), listColumn(t, about, "todo_completed")

	add := func(fields []map[string]any, more map[string]string) string {
		args := map[string]string{"list_id": list, "initial_fields": asJSON(t, fields)}
		for name, value := range more {
			args[name] = value
		}
		return ok(t, call(t, routes, admin, "slackLists.items.create", args), "items.create")["item"].(map[string]any)["id"].(string)
	}
	first := add([]map[string]any{{"column_id": task, "text": "Write it"}, {"column_id": stage, "select": []string{"todo"}}}, nil)
	second := add([]map[string]any{{"column_id": task, "text": "Send it"}}, nil)
	between := add([]map[string]any{{"column_id": task, "text": "Read it"}}, map[string]string{"after": first})
	under := add([]map[string]any{{"column_id": task, "text": "A first page"}}, map[string]string{"parent_item_id": first})

	// Nobody else opens it until it is given to them; then they read it, and
	// change it only when they may.
	if got := info(member); got["error"] != "list_not_found" {
		t.Fatalf("someone it wasn't given to: %v", got)
	}
	ok(t, call(t, routes, admin, "slackLists.access.set", map[string]string{"list_id": list, "access_level": "read", "user_ids": ids[member]}), "access.set")
	ok(t, info(member), "info, given")
	set := func(who string, cells ...map[string]any) map[string]any {
		return call(t, routes, who, "slackLists.items.update", map[string]string{"list_id": list, "cells": asJSON(t, cells)})
	}
	if got := set(member, map[string]any{"row_id": first, "column_id": stage, "select": []string{"done"}}); got["error"] != "no_permission" {
		t.Fatalf("a reader changed it: %v", got)
	}
	ok(t, call(t, routes, admin, "slackLists.access.set", map[string]string{"list_id": list, "access_level": "write", "user_ids": ids[member]}), "access.set")
	ok(t, set(member, map[string]any{"row_id": first, "column_id": stage, "select": []string{"done"}}, map[string]any{"row_id": first, "column_id": votes, "vote": true}), "update")
	for _, bad := range []struct {
		cell map[string]any
		code string
	}{
		{map[string]any{"row_id": first, "column_id": stage, "select": []string{"gone"}}, "invalid_option_id"},
		{map[string]any{"row_id": "RecNONE", "column_id": stage, "select": []string{"done"}}, "row_not_found"},
		{map[string]any{"row_id": first, "column_id": "ColNONE", "text": "x"}, "column_not_found"},
		{map[string]any{"row_id": first, "column_id": assignee, "user": []string{"UNOBODY"}}, "user_not_found"},
	} {
		if got := set(admin, bad.cell); got["error"] != bad.code {
			t.Errorf("%v: %v, want %s", bad.cell, got, bad.code)
		}
	}

	// Naming someone puts it on their activity and among what is theirs.
	ok(t, set(admin, map[string]any{"row_id": second, "column_id": assignee, "user": []string{ids[member]}}), "assign")
	feed := ok(t, call(t, routes, member, "activity.feed", nil), "feed")["items"].([]any)
	if len(feed) == 0 || feed[0].(map[string]any)["item"].(map[string]any)["list_record"].(map[string]any)["text"] != "Send it" {
		t.Fatalf("not told: %v", feed)
	}
	assigned := func() []any {
		return ok(t, call(t, routes, member, "slackLists.items.assigned", nil), "assigned")["items"].([]any)
	}
	if got := assigned(); len(got) != 1 || got[0].(map[string]any)["id"] != second {
		t.Fatalf("assigned: %v", got)
	}
	ok(t, set(member, map[string]any{"row_id": second, "column_id": done, "checkbox": true}), "complete")
	if got := assigned(); len(got) != 0 {
		t.Fatalf("a completed item stays assigned: %v", got)
	}

	order := func(args map[string]string) string {
		args["list_id"] = list
		names := []string{}
		for _, item := range ok(t, call(t, routes, member, "slackLists.items.list", args), "items.list")["items"].([]any) {
			for _, field := range item.(map[string]any)["fields"].([]any) {
				if field := field.(map[string]any); field["key"] == "task" {
					names = append(names, field["text"].(string))
				}
			}
		}
		return strings.Join(names, ", ")
	}
	if got := order(map[string]string{}); got != "Write it, Read it, Send it, A first page" {
		t.Fatalf("order: %s", got)
	}
	view := ok(t, call(t, routes, admin, "slackLists.views.edit", map[string]string{"list_id": list, "operation": "add",
		"view": asJSON(t, map[string]any{"name": "Open", "type": "table", "sorts": []map[string]any{{"column_id": task}}})}), "views.edit")["view"].(map[string]any)["id"].(string)
	if got := order(map[string]string{"view_id": view}); got != "Read it, Write it" {
		t.Fatalf("the view: %s", got)
	}
	ok(t, call(t, routes, admin, "slackLists.items.move", map[string]string{"list_id": list, "id": second, "first": "true"}), "move")
	ok(t, call(t, routes, admin, "slackLists.items.archive", map[string]string{"list_id": list, "ids": between, "archived": "true"}), "archive")
	if got := order(map[string]string{}); got != "Send it, Write it, A first page" {
		t.Fatalf("moved and put away: %s", got)
	}
	if got := order(map[string]string{"archived": "true"}); got != "Read it" {
		t.Fatalf("put away: %s", got)
	}

	record := ok(t, call(t, routes, member, "slackLists.items.info", map[string]string{"list_id": list, "id": first}), "items.info")
	if subtasks := record["subtasks"].([]any); len(subtasks) != 1 || subtasks[0].(map[string]any)["id"] != under {
		t.Fatalf("subtasks: %v", subtasks)
	}

	// The CSV at its signed address, and nothing at one changed by hand.
	job := ok(t, call(t, routes, member, "slackLists.download.start", map[string]string{"list_id": list}), "download.start")["job_id"].(string)
	address := ok(t, call(t, routes, member, "slackLists.download.get", map[string]string{"list_id": list, "job_id": job}), "download.get")["download_url"].(string)
	read := func(address string) (int, string) {
		response := httptest.NewRecorder()
		routes.ServeHTTP(response, httptest.NewRequest(http.MethodGet, address, nil))
		body, _ := io.ReadAll(response.Result().Body)
		return response.Code, string(body)
	}
	if code, body := read(address); code != http.StatusOK || !strings.Contains(body, "Write it,Done,") {
		t.Fatalf("the CSV: %d %q", code, body)
	}
	if code, _ := read(strings.Replace(address, "archived=0", "archived=1", 1)); code != http.StatusForbidden {
		t.Fatalf("an address changed by hand: %d", code)
	}

	// A column's cells go with it; a copy stands on its own.
	ok(t, call(t, routes, admin, "slackLists.columns.edit", map[string]string{"list_id": list, "operation": "delete", "column": asJSON(t, map[string]any{"id": stage})}), "columns.edit")
	if got := set(admin, map[string]any{"row_id": first, "column_id": stage, "select": []string{"done"}}); got["error"] != "column_not_found" {
		t.Fatalf("a column that is gone: %v", got)
	}
	copied := ok(t, call(t, routes, member, "slackLists.create", map[string]string{"name": "Plan again", "copy_from_list_id": list, "include_copied_list_records": "true"}), "copy")["list_id"].(string)
	if items := ok(t, call(t, routes, member, "slackLists.items.list", map[string]string{"list_id": copied}), "items.list")["items"].([]any); len(items) != 3 {
		t.Fatalf("the copy's items: %v", items)
	}
	if got := call(t, routes, member, "slackLists.delete", map[string]string{"list_id": list}); got["error"] != "restricted_action" {
		t.Fatalf("one who may write deleted it: %v", got)
	}
	ok(t, call(t, routes, admin, "slackLists.delete", map[string]string{"list_id": list}), "delete")
	if got := info(admin); got["error"] != "list_not_found" {
		t.Fatalf("deleted: %v", got)
	}
}

// TestListVersions puts a list back as it stood before its items went.
func TestListVersions(t *testing.T) {
	routes, service, _ := listServer(t)
	const admin = "admin00000000001"
	list := ok(t, call(t, routes, admin, "slackLists.import", map[string]string{"name": "Plan", "csv": "Task,Count\nWrite,1\nRead,2\n"}), "import")["list_id"].(string)
	items := func() []any {
		return ok(t, call(t, routes, admin, "slackLists.items.list", map[string]string{"list_id": list, "bare": "true"}), "items.list")["items"].([]any)
	}
	versions := func() []any {
		return ok(t, call(t, routes, admin, "slackLists.versions.list", map[string]string{"list_id": list}), "versions.list")["versions"].([]any)
	}
	if got := versions(); len(got) != 1 || len(items()) != 2 {
		t.Fatalf("versions: %v", got)
	}
	// A quarter of an hour on, another version holds what is edited then.
	file, err := service.Data().FileByID(t.Context(), list)
	if err != nil {
		t.Fatal(err)
	}
	first := items()[0].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "slackLists.items.delete", map[string]string{"list_id": list, "id": first}), "items.delete")
	if err := service.Data().SettleList(t.Context(), file, time.Now().Add(15*time.Minute)); err != nil {
		t.Fatal(err)
	}
	kept := versions()
	if len(kept) != 2 || len(items()) != 1 {
		t.Fatalf("versions after: %v", kept)
	}
	ok(t, call(t, routes, admin, "slackLists.versions.restore", map[string]string{"list_id": list, "version": "1"}), "versions.restore")
	if got := items(); len(got) != 2 || got[0].(map[string]any)["id"] != first {
		t.Fatalf("restored: %v", got)
	}
}
