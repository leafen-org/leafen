package smoke

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

// TestAutomationDateEditClearsDeadlineNotices holds Leafen to this: when an
// event automation rewrites a date property so that its deadline reminder
// setting is gone, the notices of that deadline are removed with it, as a
// person's edit of the same property removes them. The date itself stays.
func TestAutomationDateEditClearsDeadlineNotices(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the check starts the server program; skipped with -short")
	}
	s := startAccessSite(t, program(t))
	owner := s.claimFirstAdministrator(t, "Automation Tester", "")
	r := &realm{site: s, owner: owner, member: owner}
	r.workspaceID = s.firstWorkspace(t, owner)
	page := r.newPage(t, owner, "Reminder checks", "")

	block, view, source, title, done, due, row := newID(t), newID(t), newID(t), newID(t), newID(t), newID(t), newID(t)
	dueDay := time.Now().UTC().AddDate(0, 0, 2).Format("2006-01-02")
	property := func(id, kind, name, position string, config map[string]any) map[string]any {
		return map[string]any{"kind": "upsertProperty", "property": map[string]any{
			"id": id, "dataSourceId": source, "type": kind, "name": name, "position": position, "config": config,
		}}
	}
	s.call(t, owner.token, http.MethodPost, "/pages/"+page+"/content-graph/mutations", map[string]any{
		"mutationId": accessRequestID("deadline-database"),
		"operations": []any{
			map[string]any{"kind": "upsertBlock", "block": map[string]any{
				"id": block, "parentId": nil, "afterId": nil, "position": "a0", "type": "inline_database",
				"content": map[string]any{"dataSourceId": source, "viewId": view},
			}},
			map[string]any{"kind": "upsertDataSource", "dataSource": map[string]any{"id": source, "title": "Dated rows"}},
			map[string]any{"kind": "upsertView", "view": map[string]any{
				"id": view, "dataSourceId": source, "type": "table", "name": "Table", "position": "a0",
				"config": map[string]any{"rowOrder": []any{}},
			}},
			property(title, "title", "Name", "a0", map[string]any{}),
			property(done, "checkbox", "Finished", "a1", map[string]any{}),
			property(due, "date", "Due", "a2", map[string]any{}),
			map[string]any{"kind": "upsertRow", "row": map[string]any{
				"id": row, "dataSourceId": source, "subitemParentId": nil, "position": "a0",
				"values": map[string]any{
					title: map[string]any{"type": "title", "value": "A dated row"},
					due: map[string]any{"type": "date", "value": map[string]any{
						"start": dueDay, "deadline": "1,0", "timeZone": "UTC",
					}},
				},
			}},
		},
	}).want(t, "adding the database with its dated row", "", http.StatusCreated, http.StatusOK)

	notices := func() []json.RawMessage {
		t.Helper()
		var list struct {
			Notices []json.RawMessage `json:"notices"`
		}
		s.call(t, owner.token, http.MethodGet, "/database-rows/"+row+"/deadline-notices", nil).
			want(t, "reading the row's deadline notices", "", http.StatusOK).into(t, &list)
		return list.Notices
	}
	if had := notices(); len(had) != 2 {
		t.Fatalf("the dated row has %d deadline notices, not the 2 of its deadline: %s", len(had), had)
	}

	s.call(t, owner.token, http.MethodPost, "/pages/"+page+"/databases/"+source+"/automations", map[string]any{
		"mutationId": accessRequestID("deadline-automation"),
		"name":       "Finished: re-save Due",
		"scope":      map[string]any{"type": "database"},
		"trigger": map[string]any{
			"type": "events", "mode": "any",
			"conditions": []any{map[string]any{
				"type": "property_edited", "propertyId": done, "operator": "is", "value": []any{true},
			}},
		},
		"actionDocument": map[string]any{
			"version": 1, "label": "",
			"actions": []any{map[string]any{
				"id": "d", "type": "edit_property", "target": "trigger_page", "propertyId": due,
				"value": map[string]any{"kind": "formula", "expression": `dateAdd(prop("Due"), 0, "days")`},
			}},
		},
	}).want(t, "making the automation", "", http.StatusCreated, http.StatusOK)

	// A person ticks Finished in the cell; the automation re-saves Due without
	// its deadline reminder setting.
	s.call(t, owner.token, http.MethodPost, "/database-rows/"+row+"/page/values", map[string]any{
		"mutationId": accessRequestID("finished"),
		"values":     map[string]any{done: map[string]any{"type": "checkbox", "value": true}},
	}).want(t, "ticking Finished", "", http.StatusOK, http.StatusCreated)

	dueKeepsDeadline := func() bool {
		t.Helper()
		var snapshot struct {
			Row struct {
				Values map[string]struct {
					Type  string          `json:"type"`
					Value json.RawMessage `json:"value"`
				} `json:"values"`
			} `json:"row"`
		}
		s.call(t, owner.token, http.MethodGet, "/database-rows/"+row+"/page", nil).
			want(t, "reading the row", "", http.StatusOK).into(t, &snapshot)
		value := snapshot.Row.Values[due]
		date := map[string]any{}
		if err := json.Unmarshal(value.Value, &date); err != nil {
			t.Fatalf("Due's value is no date: %s", value.Value)
		}
		if start, _ := date["start"].(string); start != dueDay {
			t.Fatalf("Due is %v, not the date %s it was", date, dueDay)
		}
		_, keeps := date["deadline"]
		return keeps
	}
	deadline := time.Now().Add(60 * time.Second)
	for dueKeepsDeadline() {
		if time.Now().After(deadline) {
			t.Fatal("the automation never re-saved Due without its deadline reminder setting")
		}
		time.Sleep(500 * time.Millisecond)
	}

	if left := notices(); len(left) != 0 {
		t.Fatalf("after the automation stripped Due's deadline reminder setting, %d deadline notices stayed: %s", len(left), left)
	}
}
