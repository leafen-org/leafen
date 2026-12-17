package messenger

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"leafen.org/leafen/internal/messenger/store"
)

// An administrator adds an emoji from a picture's address, as Slack's
// admin.emoji.add; a member doesn't, and an address of the server's own
// network isn't fetched.
func TestAdminEmojiAdd(t *testing.T) {
	routes, service := serverWith(t)
	filesFor(service)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	square := image.NewRGBA(image.Rect(0, 0, 40, 40))
	square.Set(3, 3, color.RGBA{R: 200, A: 255})
	var picture bytes.Buffer
	if err := png.Encode(&picture, square); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) { _, _ = response.Write(picture.Bytes()) }))
	defer server.Close()

	if got := call(t, routes, admin, "admin.emoji.add", map[string]string{"name": "near", "url": server.URL + "/a.png"}); got["error"] != "error_bad_upload" {
		t.Fatalf("fetched from the server's own network: %v", got)
	}
	service.web.appClient = newAppClient(func(netip.Addr) bool { return true })
	if got := call(t, routes, member, "admin.emoji.add", map[string]string{"name": "party", "url": server.URL + "/a.png"}); got["error"] != "not_an_admin" {
		t.Fatalf("a member added one: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.emoji.add", map[string]string{"name": "party", "url": server.URL + "/a.png"}), "admin.emoji.add")
	if got := call(t, routes, admin, "admin.emoji.add", map[string]string{"name": "party", "url": server.URL + "/a.png"}); got["error"] != "error_name_taken" {
		t.Fatalf("the same name twice: %v", got)
	}
	listed := ok(t, call(t, routes, member, "emoji.list", nil), "emoji.list")["emoji"].(map[string]any)
	if listed["party"] == nil {
		t.Fatalf("the emoji: %v", listed)
	}
}

// A private channel kept to a group: those in none leave as it is linked, no
// one else is let in, and those of it alone leave as it is let go.
func TestRestrictAccess(t *testing.T) {
	routes := server(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ids := map[string]string{}
	for _, who := range []string{admin, member, third} {
		ids[who] = ok(t, call(t, routes, who, "auth.test", nil), "auth.test")["user_id"].(string)
	}
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans", "is_private": "true"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": plans, "users": ids[member] + "," + ids[third]}), "invite")
	group := ok(t, call(t, routes, admin, "usergroups.create", map[string]string{"name": "Planners", "handle": "planners"}), "usergroups.create")["usergroup"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "usergroups.users.update", map[string]string{"usergroup": group, "users": ids[admin] + "," + ids[member]}), "users.update")
	public := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "open"}), "create")["channel"].(map[string]any)["id"].(string)
	if got := call(t, routes, admin, "admin.conversations.restrictAccess.addGroup", map[string]string{"channel_id": public, "group_id": group}); got["error"] != "channel_is_not_private" {
		t.Fatalf("a public channel: %v", got)
	}
	if got := call(t, routes, member, "admin.conversations.restrictAccess.addGroup", map[string]string{"channel_id": plans, "group_id": group}); got["error"] != "not_an_admin" {
		t.Fatalf("a member: %v", got)
	}
	ok(t, call(t, routes, admin, "admin.conversations.restrictAccess.addGroup", map[string]string{"channel_id": plans, "group_id": group}), "addGroup")
	if got := call(t, routes, admin, "admin.conversations.restrictAccess.addGroup", map[string]string{"channel_id": plans, "group_id": group}); got["error"] != "group_already_linked_to_channel" {
		t.Fatalf("twice: %v", got)
	}
	members := func() string {
		got := ok(t, call(t, routes, admin, "conversations.members", map[string]string{"channel": plans}), "members")["members"].([]any)
		return strings.Join(anyStrings(got), ",")
	}
	if got := members(); strings.Contains(got, ids[third]) || !strings.Contains(got, ids[member]) {
		t.Fatalf("after linking: %s", got)
	}
	if got := call(t, routes, admin, "conversations.invite", map[string]string{"channel": plans, "users": ids[third]}); got["error"] != "restricted_action" {
		t.Fatalf("one in no group let in: %v", got)
	}
	listed := ok(t, call(t, routes, admin, "admin.conversations.restrictAccess.listGroups", map[string]string{"channel_id": plans}), "listGroups")["group_ids"].([]any)
	if len(listed) != 1 || listed[0] != group {
		t.Fatalf("the groups: %v", listed)
	}
	ok(t, call(t, routes, admin, "admin.conversations.restrictAccess.removeGroup", map[string]string{"channel_id": plans, "group_id": group}), "removeGroup")
	if got := call(t, routes, admin, "admin.conversations.restrictAccess.removeGroup", map[string]string{"channel_id": plans, "group_id": group}); got["error"] != "link_not_found" {
		t.Fatalf("let go twice: %v", got)
	}
	ok(t, call(t, routes, admin, "conversations.invite", map[string]string{"channel": plans, "users": ids[third]}), "invite once free")
	if got := call(t, routes, admin, "admin.conversations.bulkSetProperties", map[string]string{"channel_ids": plans, "property": `{"exclude_from_slack_ai":true}`}); got["error"] != "feature_not_enabled" {
		t.Fatalf("Slack AI's property: %v", got)
	}
}

// A CSV of people adds them to a user group: an ID or an address a line,
// guests and those not found named back.
func TestGroupUpload(t *testing.T) {
	routes, service := serverWith(t)
	const admin, member, third = "admin00000000001", "member0000000002", "third00000000003"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ids := map[string]string{}
	for _, who := range []string{admin, member, third} {
		ids[who] = ok(t, call(t, routes, who, "auth.test", nil), "auth.test")["user_id"].(string)
	}
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, admin, "admin.users.setGuest", map[string]string{"user_id": ids[third], "channel_ids": plans}), "setGuest")
	group := ok(t, call(t, routes, admin, "usergroups.create", map[string]string{"name": "Planners", "handle": "planners"}), "usergroups.create")["usergroup"].(map[string]any)["id"].(string)
	got := ok(t, call(t, routes, admin, "admin.usergroups.uploadUsers", map[string]string{"id": group, "file": ids[member] + ",\n" + ids[third] + ",\nU0NOBODY0000,nobody@example.com\n"}), "uploadUsers")
	if got["successful_user_count"] != float64(1) || len(got["invalid_users"].([]any)) != 2 {
		t.Fatalf("uploaded: %v", got)
	}
	users := ok(t, call(t, routes, admin, "usergroups.users.list", map[string]string{"usergroup": group}), "users.list")["users"].([]any)
	if len(users) != 1 || users[0] != ids[member] {
		t.Fatalf("the group's people: %v", users)
	}
	// Someone of it who is in none of this workspace stays as others are put
	// in or taken out.
	elsewhere := store.User{}
	if err := service.Data().Write(t.Context(), func(writer *store.Writer) error {
		var err error
		if err = writer.KnowServer(store.RemoteServer{ID: "SELSEWHERE", Address: "https://elsewhere.test/messenger", PublicKey: "k", Trust: "trusted"}); err != nil {
			return err
		}
		if elsewhere, err = writer.RemoteUser(workspaceOf(t, service).Org, "SELSEWHERE", "UELSEWHERE", "Else", "", time.Now()); err != nil {
			return err
		}
		return writer.AddUsergroupUsers(group, []int64{elsewhere.PK}, time.Now())
	}); err != nil {
		t.Fatal(err)
	}
	ok(t, call(t, routes, admin, "admin.usergroups.uploadUsers", map[string]string{"id": group, "file": ids[admin] + ",\n" + ids[admin] + ","}), "more")
	ok(t, call(t, routes, admin, "admin.usergroups.addUsers", map[string]string{"id": group, "users": ids[admin]}), "again")
	ok(t, call(t, routes, admin, "admin.usergroups.removeUsers", map[string]string{"id": group, "users": ids[member]}), "one out")
	kept, err := service.Data().Usergroup(t.Context(), workspaceOf(t, service).Org, group)
	if err != nil || len(kept.Users) != 2 || !slices.Contains(kept.Users, elsewhere.ID) || !slices.Contains(kept.Users, ids[admin]) {
		t.Fatalf("the group's people after: %v %v", kept.Users, err)
	}
	if got := call(t, routes, admin, "admin.usergroups.uploadUsers", map[string]string{"id": group, "file": "\"unclosed"}); got["error"] != "unable_to_parse_csv" {
		t.Fatalf("a broken file: %v", got)
	}
}
