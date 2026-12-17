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

// An app's owner sets its picture; its bot wears it; one too small is refused.
func TestAppIcon(t *testing.T) {
	routes, service, _ := listServer(t)
	filesFor(service)
	const admin = "admin00000000001"
	app, token, _ := installedBot(t, routes, admin)
	send := func(side int) map[string]any {
		picture := image.NewRGBA(image.Rect(0, 0, side, side))
		for x := 0; x < side; x += 7 {
			picture.Set(x, x, color.RGBA{R: 200, G: 90, B: 30, A: 255})
		}
		var encoded, body bytes.Buffer
		if err := png.Encode(&encoded, picture); err != nil {
			t.Fatal(err)
		}
		form := multipart.NewWriter(&body)
		_ = form.WriteField("app_id", app)
		part, _ := form.CreateFormFile("file", "icon.png")
		_, _ = part.Write(encoded.Bytes())
		_ = form.Close()
		request := httptest.NewRequest(http.MethodPost, "/messenger/api/apps.icon.set", &body)
		request.Header.Set("Content-Type", form.FormDataContentType())
		request.Header.Set("X-Test-Account", admin)
		response := httptest.NewRecorder()
		routes.ServeHTTP(response, request)
		answer := map[string]any{}
		_ = json.Unmarshal(response.Body.Bytes(), &answer)
		return answer
	}
	if got := send(100); got["error"] != "invalid_icon_size" {
		t.Fatalf("too small: %v", got)
	}
	ok(t, send(600), "apps.icon.set")
	botUser := ok(t, asToken(t, routes, token, "auth.test", nil), "auth.test as the bot")["user_id"].(string)
	profile := ok(t, call(t, routes, admin, "users.info", map[string]string{"user": botUser}), "users.info")["user"].(map[string]any)["profile"].(map[string]any)
	if photo, _ := profile["image_512"].(string); photo == "" {
		t.Fatalf("the bot's picture: %v", profile)
	}
}
