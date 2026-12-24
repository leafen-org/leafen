package messenger

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestTeamIcon gives the workspace a picture everyone reads with it, and
// takes it away again.
func TestTeamIcon(t *testing.T) {
	routes, service, _ := listServer(t)
	filesFor(service)
	const admin, member = "admin00000000001", "member0000000002"
	team := ok(t, call(t, routes, admin, "team.info", nil), "team.info")["team"].(map[string]any)["id"].(string)
	set := func(who string) map[string]any {
		t.Helper()
		var picture, body bytes.Buffer
		if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 40, 30))); err != nil {
			t.Fatal(err)
		}
		form := multipart.NewWriter(&body)
		_ = form.WriteField("team_id", team)
		part, _ := form.CreateFormFile("image", "icon.png")
		_, _ = part.Write(picture.Bytes())
		_ = form.Close()
		request := httptest.NewRequest(http.MethodPost, "/messenger/api/admin.teams.settings.setIcon", &body)
		request.Header.Set("Content-Type", form.FormDataContentType())
		request.Header.Set("X-Test-Account", who)
		response := httptest.NewRecorder()
		routes.ServeHTTP(response, request)
		answer := map[string]any{}
		_ = json.Unmarshal(response.Body.Bytes(), &answer)
		return answer
	}
	icon := func() map[string]any {
		t.Helper()
		return ok(t, call(t, routes, member, "team.info", nil), "team.info")["team"].(map[string]any)["icon"].(map[string]any)
	}
	if got := set(member); got["error"] != "not_an_admin" {
		t.Fatalf("a member's: %v", got)
	}
	if first := icon(); first["image_default"] != true {
		t.Fatalf("before one: %v", first)
	}
	ok(t, set(admin), "setIcon")
	address, _ := icon()["image_132"].(string)
	if status, header, _ := raw(t, routes, http.MethodGet, address, ""); status != http.StatusOK || header.Get("Content-Type") != "image/png" {
		t.Fatalf("the icon at %q: %d %v", address, status, header)
	}
	ok(t, call(t, routes, admin, "admin.teams.settings.setIcon", map[string]string{"team_id": team, "clear": "true"}), "clear")
	if after := icon(); after["image_default"] != true {
		t.Fatalf("after: %v", after)
	}
	if status, _, _ := raw(t, routes, http.MethodGet, address, ""); status != http.StatusNotFound {
		t.Fatalf("one taken away still opens: %d", status)
	}
}
