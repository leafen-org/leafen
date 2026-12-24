package slackapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"leafen.org/leafen/internal/account"
)

func call(t *testing.T, api *API, request *http.Request) (int, map[string]any) {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle("/messenger/api/{method}", api)
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, request)
	body := map[string]any{}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("answer %q is no JSON object: %v", recorder.Body.String(), err)
	}
	return recorder.Code, body
}

func TestAPITestEchoesItsArguments(t *testing.T) {
	api := New(account.Checks{})
	form := url.Values{"foo": {"bar"}, "token": {"xoxb-secret"}}
	request := httptest.NewRequest(http.MethodPost, "/messenger/api/api.test", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	status, body := call(t, api, request)
	if status != http.StatusOK || body["ok"] != true {
		t.Fatalf("api.test = %d %v", status, body)
	}
	args, _ := body["args"].(map[string]any)
	if args["foo"] != "bar" || args["token"] != nil {
		t.Fatalf("api.test args = %v", args)
	}
}

func TestAPITestFailsWithTheErrorAskedFor(t *testing.T) {
	api := New(account.Checks{})
	request := httptest.NewRequest(http.MethodPost, "/messenger/api/api.test", strings.NewReader(`{"error":"my_error"}`))
	request.Header.Set("Content-Type", "application/json")
	status, body := call(t, api, request)
	if status != http.StatusOK || body["ok"] != false || body["error"] != "my_error" {
		t.Fatalf("api.test with error = %d %v", status, body)
	}
}

func TestAnUnknownMethodIsRefusedInTheAnswer(t *testing.T) {
	status, body := call(t, New(account.Checks{}), httptest.NewRequest(http.MethodGet, "/messenger/api/no.such", nil))
	if status != http.StatusOK || body["ok"] != false || body["error"] != "unknown_method" {
		t.Fatalf("no.such = %d %v", status, body)
	}
}

func TestAMethodThatNeedsAPersonRefusesWithoutOne(t *testing.T) {
	inactive := account.Checks{MayAct: func(context.Context, string) (bool, error) { return false, nil }}
	api := New(inactive)
	api.Handle("test.whoami", Method{Authed: true, Effect: Reading, Run: func(_ context.Context, call *Call) (Result, error) {
		return Result{"user_id": call.Person.UserID}, nil
	}})
	_, body := call(t, api, httptest.NewRequest(http.MethodGet, "/messenger/api/test.whoami", nil))
	if body["ok"] != false || body["error"] != "not_authed" {
		t.Fatalf("without a person = %v", body)
	}
	request := httptest.NewRequest(http.MethodGet, "/messenger/api/test.whoami", nil)
	request = request.WithContext(account.NewContext(request.Context(), account.Identity{UserID: "a1b2c3d4e5f6g7h", SessionID: "s"}))
	_, body = call(t, api, request)
	if body["ok"] != false || body["error"] != "account_inactive" {
		t.Fatalf("a turned-off account = %v", body)
	}
}

// A request the whole server refuses answers in Slack's shape: too many is
// Slack's "ratelimited" with its 429, a key it won't take Slack's "invalid_auth"
// or "missing_scope" with its 200, anything else "service_unavailable", the
// reason in response_metadata.messages.
func TestUnavailable(t *testing.T) {
	type answer struct {
		status int
		code   string
	}
	for status, want := range map[int]answer{
		http.StatusUnauthorized:          {http.StatusOK, "invalid_auth"},
		http.StatusForbidden:             {http.StatusOK, "missing_scope"},
		http.StatusRequestEntityTooLarge: {http.StatusOK, "too_large"},
		http.StatusTooManyRequests:       {http.StatusTooManyRequests, "ratelimited"},
		http.StatusServiceUnavailable:    {http.StatusServiceUnavailable, "service_unavailable"},
	} {
		recorder := httptest.NewRecorder()
		Unavailable(recorder, status, "server_busy", "The server is busy.")
		var body map[string]any
		if err := json.NewDecoder(recorder.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		messages := body["response_metadata"].(map[string]any)["messages"].([]any)
		if recorder.Code != want.status || body["ok"] != false || body["error"] != want.code || messages[0] != "[ERROR] The server is busy." {
			t.Fatalf("%d: %d %v", status, recorder.Code, body)
		}
	}
}
