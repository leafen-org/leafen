package messenger

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A person edits their profile and puts a photo on it, as Slack's Web API
// has it: the fields read back on users.info and users.profile.get, the
// photo is served at its address and goes when deleted; another person's
// profile is an owner's or administrator's to change, never a member's, and
// a field must be one of a profile's.
func TestProfiles(t *testing.T) {
	routes, service := serverWith(t)
	filesFor(service)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	memberID := ok(t, call(t, routes, member, "auth.test", nil), "auth.test")["user_id"].(string)
	set := ok(t, call(t, routes, member, "users.profile.set", map[string]string{
		"profile": `{"display_name":"Mo","title":"Synthetic planner","pronouns":"they/them","name_pronunciation":"moh",
			"start_date":"2026-12-01","status_text":"In a meeting","status_emoji":":calendar:","status_expiration":0}`,
	}), "users.profile.set")["profile"].(map[string]any)
	if set["display_name"] != "Mo" || set["title"] != "Synthetic planner" || set["status_emoji"] != ":calendar:" {
		t.Fatalf("the profile set: %v", set)
	}
	ok(t, call(t, routes, member, "users.profile.set", map[string]string{"name": "real_name", "value": "Mo Edited"}), "real_name")
	info := ok(t, call(t, routes, admin, "users.info", map[string]string{"user": memberID}), "users.info")["user"].(map[string]any)
	profile := info["profile"].(map[string]any)
	if info["name"] != "Mo" || profile["real_name"] != "Mo Edited" || profile["pronouns"] != "they/them" || profile["start_date"] != "2026-12-01" || info["tz"] == "" {
		t.Fatalf("users.info: %v", info)
	}
	// The account's name, unchanged, leaves the edited real name.
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	got := ok(t, call(t, routes, member, "users.profile.get", nil), "get")["profile"].(map[string]any)
	if got["real_name"] != "Mo Edited" {
		t.Fatalf("the edited real name went back: %v", got)
	}
	for args, want := range map[string]string{
		`{"status_emoji":"calendar"}`: "profile_set_failed", `{broken`: "invalid_profile", `{"real_name":" "}`: "invalid_name_required",
		`{"start_date":"2026-13-40"}`: "invalid_profile",
	} {
		if answer := call(t, routes, member, "users.profile.set", map[string]string{"profile": args}); answer["error"] != want {
			t.Fatalf("%s: %v, want %s", args, answer, want)
		}
	}
	// An owner changes a member's profile, as Slack's administrators do from
	// the member table; a member changes nobody else's.
	if changed := ok(t, call(t, routes, admin, "users.profile.set", map[string]string{"user": memberID, "name": "title", "value": "x"}), "another's")["profile"].(map[string]any); changed["title"] != "x" {
		t.Fatalf("changing another's profile: %v", changed)
	}
	adminID := ok(t, call(t, routes, admin, "auth.test", nil), "auth.test")["user_id"].(string)
	if answer := call(t, routes, member, "users.profile.set", map[string]string{"user": adminID, "name": "title", "value": "x"}); answer["error"] != "not_admin" {
		t.Fatalf("a member changing another's profile: %v", answer)
	}
	// A photo: wider than tall, its middle kept, served square.
	picture := image.NewRGBA(image.Rect(0, 0, 300, 200))
	for x := 0; x < 300; x++ {
		for y := 0; y < 200; y++ {
			picture.Set(x, y, color.RGBA{R: uint8(x), G: 90, B: 200, A: 255})
		}
	}
	var encoded, body bytes.Buffer
	if err := png.Encode(&encoded, picture); err != nil {
		t.Fatal(err)
	}
	form := multipart.NewWriter(&body)
	part, _ := form.CreateFormFile("image", "me.png")
	_, _ = part.Write(encoded.Bytes())
	_ = form.Close()
	request := httptest.NewRequest(http.MethodPost, "/messenger/api/users.setPhoto", &body)
	request.Header.Set("Content-Type", form.FormDataContentType())
	request.Header.Set("X-Test-Account", member)
	response := httptest.NewRecorder()
	routes.ServeHTTP(response, request)
	answer := map[string]any{}
	_ = json.Unmarshal(response.Body.Bytes(), &answer)
	photo := ok(t, answer, "users.setPhoto")["profile"].(map[string]any)["image_512"].(string)
	status, header, served := raw(t, routes, http.MethodGet, photo, "")
	if status != http.StatusOK || header.Get("Content-Type") != "image/png" {
		t.Fatalf("the photo answered %d %v", status, header)
	}
	if decoded, err := png.Decode(bytes.NewReader([]byte(served))); err != nil || decoded.Bounds().Dx() != photoSide || decoded.Bounds().Dy() != photoSide {
		t.Fatalf("the photo kept: %v", err)
	}
	if status, _, _ := raw(t, routes, http.MethodGet, "/messenger/photos/00000000000000000000000000000000", ""); status != http.StatusNotFound {
		t.Fatalf("a photo no one has answered %d", status)
	}
	ok(t, call(t, routes, member, "users.deletePhoto", nil), "users.deletePhoto")
	if status, _, _ := raw(t, routes, http.MethodGet, photo, ""); status != http.StatusNotFound {
		t.Fatalf("a deleted photo answered %d", status)
	}
}

// TestProfileFields has the workspace's administrators say which fields its
// profiles have, and everyone fill in theirs.
func TestProfileFields(t *testing.T) {
	routes, _, ids := listServer(t)
	const admin, member = "admin00000000001", "member0000000002"
	fields := `[{"label":"Desk","type":"text"},{"label":"Team","type":"options_list","possible_values":["North","South"]}]`
	if got := call(t, routes, member, "team.profile.set", map[string]string{"fields": fields}); got["error"] != "not_an_admin" {
		t.Fatalf("a member says which fields there are: %v", got)
	}
	made := ok(t, call(t, routes, admin, "team.profile.set", map[string]string{"fields": fields}), "set")["profile"].(map[string]any)["fields"].([]any)
	// Beside the organization's standard fields, off until turned on.
	named := map[string]string{}
	for _, one := range made {
		named[one.(map[string]any)["label"].(string)] = one.(map[string]any)["id"].(string)
	}
	desk, team := named["Desk"], named["Team"]
	ok(t, call(t, routes, member, "users.profile.set", map[string]string{"profile": `{"title":"Cook","fields":{"` + desk + `":{"value":"4F"},"` + team + `":{"value":"South"}}}`}), "fill in")
	if got := call(t, routes, member, "users.profile.set", map[string]string{"profile": `{"fields":{"` + team + `":{"value":"East"}}}`}); got["error"] != "invalid_profile" {
		t.Fatalf("a choice there isn't: %v", got)
	}
	read := func() map[string]any {
		t.Helper()
		return ok(t, call(t, routes, admin, "users.profile.get", map[string]string{"user": ids[member]}), "get")["profile"].(map[string]any)["fields"].(map[string]any)
	}
	if values := read(); len(values) != 2 || values[desk].(map[string]any)["value"] != "4F" {
		t.Fatalf("what is filled in: %v", values)
	}
	ok(t, call(t, routes, admin, "team.profile.set", map[string]string{"fields": `[{"id":"` + team + `","label":"Side","type":"text","possible_values":["North","South"]}]`}), "one goes, one is renamed")
	if values := read(); len(values) != 1 || values[team].(map[string]any)["value"] != "South" {
		t.Fatalf("what is left: %v", values)
	}
}
