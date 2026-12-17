package messenger

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/messenger/store"
)

// callProven calls a method with a proof that its person is who they are.
func callProven(t *testing.T, routes http.Handler, who, method, proof string, args map[string]string) map[string]any {
	t.Helper()
	form := url.Values{}
	for name, value := range args {
		form.Set(name, value)
	}
	request := httptest.NewRequest(http.MethodPost, Prefix+"api/"+method, strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("X-Test-Account", who)
	request.Header.Set(account.ReauthHeader, proof)
	response := httptest.NewRecorder()
	routes.ServeHTTP(response, request)
	answer := map[string]any{}
	if err := json.Unmarshal(response.Body.Bytes(), &answer); err != nil {
		t.Fatalf("%s: %v (%s)", method, err, response.Body.String())
	}
	return answer
}

// A workspace is deleted by its primary owner alone, once they proved again
// it is them: its own channels' messages and files go, one it shares with
// another workspace stays there, and its people go on in that one; the last
// one takes the direct messages and the rest of the files with it, and the
// server asks for a first workspace anew.
func TestWorkspaceDelete(t *testing.T) {
	const admin, member = "admin00000000001", "member0000000002"
	routes, service := serverChecked(t, func(checks *account.Checks) {
		checks.TakeReauth = func(request *http.Request, action string) error {
			if request.Header.Get(account.ReauthHeader) != "proof:"+action {
				return account.ErrReauthRequired
			}
			return nil
		}
	})
	filesFor(service)
	first := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "First", "team_domain": "first"}), "first")["team"].(string)
	ok(t, call(t, routes, member, "auth.test", nil), "the member comes")
	own := channelOf(t, routes, admin, "own")
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": own, "text": "only here"}), "post")
	second := ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Second", "team_domain": "second"}), "second")["team"].(string)
	shared := channelOf(t, routes, admin, "shared")
	ok(t, call(t, routes, admin, "admin.conversations.setTeams", map[string]string{"channel_id": shared, "target_team_ids": first + "," + second}), "share it")
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": shared, "text": "in both"}), "post in both")

	// A channel's number in the store, and how much is written in it.
	number := func(id string) int64 {
		var pk int64
		if err := service.Data().Write(t.Context(), func(writer *store.Writer) (err error) {
			pk, err = writer.ConversationNumber(id)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return pk
	}
	written := func(channel int64) int {
		page, _, err := service.Data().History(t.Context(), channel, store.Range{}, 100)
		if err != nil {
			t.Fatal(err)
		}
		return len(page)
	}
	ownPK, sharedPK := number(own), number(shared)

	if got := callProven(t, routes, member, "admin.workspace.delete", "proof:"+deleteAction(first), nil); got["error"] != "not_an_admin" {
		t.Fatalf("a member deleted it: %v", got)
	}
	if got := call(t, routes, admin, "admin.workspace.delete", nil); got["error"] != account.ReauthRequired {
		t.Fatalf("without a proof: %v", got)
	}
	if got := callProven(t, routes, admin, "admin.workspace.delete", "proof:"+deleteAction(second), nil); got["error"] != account.ReauthRequired {
		t.Fatalf("with another's proof: %v", got)
	}
	if told := ok(t, call(t, routes, admin, "admin.workspace.deletion", nil), "what goes"); told["can_delete"] != true || told["action"] != deleteAction(first) {
		t.Fatalf("what goes: %v", told)
	}
	if got := callProven(t, routes, admin, "admin.workspace.delete", "proof:"+deleteAction(first), nil); got["ok"] != true || got["last"] != false {
		t.Fatalf("delete: %v", got)
	}
	names := func() string {
		said := []string{}
		for _, one := range ok(t, call(t, routes, admin, "conversations.list", map[string]string{"types": "public_channel"}), "list")["channels"].([]any) {
			said = append(said, one.(map[string]any)["name"].(string))
		}
		return strings.Join(said, " ")
	}
	if left := names(); strings.Contains(left, "own") || !strings.Contains(left, "shared") {
		t.Fatalf("channels left: %s", left)
	}
	history := ok(t, call(t, routes, admin, "conversations.history", map[string]string{"channel": shared}), "history")["messages"].([]any)
	if history[0].(map[string]any)["text"] != "in both" {
		t.Fatalf("the shared channel: %v", history)
	}
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "First again", "team_domain": "first"}), "its address is free")

	// What it held is gone for good after the clean-up.
	service.web.keepRules(context.Background())
	if n := written(ownPK); n != 0 {
		t.Fatalf("%d messages left", n)
	}
	if n := written(sharedPK); n == 0 {
		t.Fatal("the shared channel's went too")
	}

	// The last ones.
	direct := ok(t, call(t, routes, admin, "conversations.open", map[string]string{"users": ok(t, call(t, routes, member, "auth.test", nil), "who")["user_id"].(string)}), "open")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": direct, "text": "between us"}), "direct")
	for range 2 {
		told := ok(t, call(t, routes, admin, "admin.workspace.deletion", nil), "what goes")
		action, _ := told["action"].(string)
		ok(t, callProven(t, routes, admin, "admin.workspace.delete", "proof:"+action, nil), "delete")
	}
	if all, err := service.Data().Workspaces(t.Context()); err != nil || len(all) != 0 {
		t.Fatalf("workspaces left: %v %v", all, err)
	}
	if orgs, err := service.Data().GoneOrganizations(t.Context()); err != nil || len(orgs) != 1 {
		t.Fatalf("what is still kept: %v %v", orgs, err)
	}
	service.web.keepRules(context.Background())
	if orgs, err := service.Data().GoneOrganizations(t.Context()); err != nil || len(orgs) != 0 || written(sharedPK) != 0 {
		t.Fatalf("still kept after the clean-up: %v %v", orgs, err)
	}
	if got := call(t, routes, admin, "conversations.list", nil); got["error"] != "team_not_found" {
		t.Fatalf("with no workspace: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Anew", "team_domain": "anew"}), "a first workspace anew")
}
