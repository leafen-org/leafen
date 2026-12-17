package messenger

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestAuditAPI reads the record as Slack's Audit Logs API gives it: to an
// owner's token with the scope alone, by what was done, to what and when.
func TestAuditAPI(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	get := func(token, what string) (int, map[string]any) {
		t.Helper()
		request := httptest.NewRequest(http.MethodGet, "/messenger/audit/v1/"+what, nil)
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		response := httptest.NewRecorder()
		routes.ServeHTTP(response, request)
		answer := map[string]any{}
		if err := json.Unmarshal(response.Body.Bytes(), &answer); err != nil {
			t.Fatalf("%s: %v (%s)", what, err, response.Body)
		}
		return response.Code, answer
	}
	install := func(scopes string) string {
		t.Helper()
		app := ok(t, call(t, routes, admin, "apps.manifest.create", map[string]string{"manifest": `{"display_information":{"name":"Watcher"},"oauth_config":{"scopes":{"user":[` + scopes + `]}}}`}), "an app")["app_id"].(string)
		return ok(t, call(t, routes, admin, "apps.install", map[string]string{"app_id": app}), "install")["user_token"].(string)
	}
	token, other := install(`"auditlogs:read"`), install(`"channels:read"`)
	ok(t, call(t, routes, admin, "admin.users.setAdmin", map[string]string{"user_id": ids[member]}), "setAdmin")
	ok(t, call(t, routes, admin, "admin.users.setRegular", map[string]string{"user_id": ids[member]}), "setRegular")
	for given, want := range map[string]int{"": http.StatusUnauthorized, "xoxp-none": http.StatusUnauthorized, other: http.StatusForbidden} {
		if status, answer := get(given, "logs"); status != want {
			t.Fatalf("with %q: %d %v", given, status, answer)
		}
	}
	count := func(query string) int {
		t.Helper()
		status, answer := get(token, "logs"+query)
		if status != http.StatusOK {
			t.Fatalf("logs%s: %d %v", query, status, answer)
		}
		return len(answer["entries"].([]any))
	}
	for query, want := range map[string]int{"?action=role_change_to_admin,role_change_to_user": 2, "?entity=" + ids[member]: 2, "?actor=" + ids[admin] + "&action=role_change_to_user": 1,
		"?latest=1000": 0, "?oldest=4102444800": 0, "?actor=" + ids[member]: 0} {
		if got := count(query); got != want {
			t.Errorf("logs%s: %d, not %d", query, got, want)
		}
	}
	_, first := get(token, "logs?limit=1")
	_, second := get(token, "logs?limit=1&cursor="+first["response_metadata"].(map[string]any)["next_cursor"].(string))
	if a, b := first["entries"].([]any)[0].(map[string]any), second["entries"].([]any)[0].(map[string]any); a["action"] != "role_change_to_user" || b["action"] != "role_change_to_admin" ||
		a["context"].(map[string]any)["location"].(map[string]any)["type"] != "workspace" {
		t.Fatalf("page by page: %v %v", a, b)
	}
	if status, answer := get("", "actions"); status != http.StatusOK || len(answer["actions"].(map[string]any)["user"].([]any)) == 0 {
		t.Fatalf("the actions there are: %d %v", status, answer)
	}
}
