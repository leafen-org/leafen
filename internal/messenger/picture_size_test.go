package messenger

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"
)

// A picture whose head says it is tens of thousands of pixels a side is
// refused as too large before it is unpacked, as a photo and as an emoji,
// the server's memory staying where it was.
func TestPictureSizeFirst(t *testing.T) {
	routes, service := serverWith(t)
	filesFor(service)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ok(t, call(t, routes, member, "auth.test", nil), "auth.test")
	send := func(method, name string, picture []byte, args map[string]string) map[string]any {
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		for key, value := range args {
			_ = form.WriteField(key, value)
		}
		part, _ := form.CreateFormFile("image", name)
		_, _ = part.Write(picture)
		_ = form.Close()
		request := httptest.NewRequest(http.MethodPost, "/messenger/api/"+method, &body)
		request.Header.Set("Content-Type", form.FormDataContentType())
		request.Header.Set("X-Test-Account", member)
		response := httptest.NewRecorder()
		routes.ServeHTTP(response, request)
		answer := map[string]any{}
		_ = json.Unmarshal(response.Body.Bytes(), &answer)
		return answer
	}
	// A PNG's head: 30,000 pixels a side at 16 bits a channel, 7.2 GB unpacked.
	chunk := func(kind string, data []byte) []byte {
		out := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
		out = append(out, kind...)
		out = append(out, data...)
		return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(append([]byte(kind), data...)))
	}
	header := binary.BigEndian.AppendUint32(nil, 30_000)
	header = binary.BigEndian.AppendUint32(header, 30_000)
	header = append(header, 16, 6, 0, 0, 0)
	huge := append([]byte("\x89PNG\r\n\x1a\n"), chunk("IHDR", header)...)
	huge = append(huge, chunk("IDAT", []byte{0x78, 0x9c, 0x03, 0x00, 0x00, 0x00, 0x00, 0x01})...)
	huge = append(huge, chunk("IEND", nil)...)
	// A GIF's head: 65,535 pixels a side.
	wide := append([]byte("GIF89a"), 0xff, 0xff, 0xff, 0xff, 0, 0, 0, 0x3b)

	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	if got := send("users.setPhoto", "me.png", huge, nil); got["error"] != "too_large" {
		t.Fatalf("a photo past the pixels: %v", got)
	}
	if got := send("emoji.add", "big.png", huge, map[string]string{"name": "big", "mode": "data"}); got["error"] != "too_large" {
		t.Fatalf("an emoji past the pixels: %v", got)
	}
	if got := send("emoji.add", "wide.gif", wide, map[string]string{"name": "wide", "mode": "data"}); got["error"] != "too_large" {
		t.Fatalf("a moving emoji past the pixels: %v", got)
	}
	runtime.ReadMemStats(&after)
	if grew := int64(after.TotalAlloc) - int64(before.TotalAlloc); grew > 64<<20 {
		t.Fatalf("refusing them took %d MB", grew>>20)
	}
}
