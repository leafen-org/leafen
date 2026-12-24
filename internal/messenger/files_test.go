package messenger

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"leafen.org/leafen/internal/storedfiles"
)

// memoryBytes is the large-file folder in memory, for the tests.
type memoryBytes struct {
	sync.Mutex
	kept map[string][]byte
}

type memoryReader struct {
	*bytes.Reader
	size int64
}

func (memoryReader) Close() error       { return nil }
func (reader memoryReader) Size() int64 { return reader.size }
func (memoryReader) ModTime() time.Time { return time.Unix(1_800_000_000, 0) }

var (
	memoryOnce sync.Once
	memoryArea storedfiles.Area
	memory     = &memoryBytes{kept: map[string][]byte{}}
)

// filesFor gives a test's messenger the in-memory folder.
func filesFor(service *Service) {
	memoryOnce.Do(func() {
		storedfiles.Install(storedfiles.Backend{
			Write: func(_ context.Context, key string, body io.Reader) error {
				read, err := io.ReadAll(body)
				if err != nil {
					return err
				}
				memory.Lock()
				defer memory.Unlock()
				memory.kept[key] = read
				return nil
			},
			Open: func(_ context.Context, key string) (storedfiles.Reader, error) {
				memory.Lock()
				defer memory.Unlock()
				kept, ok := memory.kept[key]
				if !ok {
					return nil, fs.ErrNotExist
				}
				return memoryReader{bytes.NewReader(kept), int64(len(kept))}, nil
			},
			Delete: func(_ context.Context, key string) error {
				memory.Lock()
				defer memory.Unlock()
				delete(memory.kept, key)
				return nil
			},
			List: func(context.Context, string) ([]storedfiles.Info, error) { return nil, nil },
			Room: func(int64) error { return nil },
		})
		memoryArea = storedfiles.Register(Name, func(context.Context, string) (bool, error) { return true, nil })
	})
	service.UseStoredFiles(memoryArea)
}

// raw sends a request to the routes as it is, and answers its status,
// headers and body.
func raw(t *testing.T, routes http.Handler, method, target string, body string) (int, http.Header, string) {
	t.Helper()
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	response := httptest.NewRecorder()
	routes.ServeHTTP(response, request)
	return response.Code, response.Header(), response.Body.String()
}

// A file comes in as the Web API's: an address for its bytes, the bytes, and
// the completion that shares it in a channel as one message; its signed address
// reads it — a picture shown, anything else downloaded — and deleting it takes
// it off the message.
func TestFiles(t *testing.T) {
	routes, service := serverWith(t)
	filesFor(service)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	ok(t, call(t, routes, member, "conversations.join", map[string]string{"channel": plans}), "join")

	upload := func(name, body string, length string) (string, string) {
		t.Helper()
		got := ok(t, call(t, routes, admin, "files.getUploadURLExternal", map[string]string{"filename": name, "length": length}), "get upload url")
		return got["file_id"].(string), got["upload_url"].(string)
	}
	note, address := upload("note.txt", "hello world", "11")
	if status, _, body := raw(t, routes, http.MethodPost, address, "hello world"); status != http.StatusOK || body != "OK - 11" {
		t.Fatalf("the bytes: %d %s", status, body)
	}
	if status, _, _ := raw(t, routes, http.MethodPost, address, "hello world"); status != http.StatusNotFound {
		t.Fatalf("the bytes twice: %d", status)
	}
	if status, _, _ := raw(t, routes, http.MethodPost, strings.Replace(address, "sig=", "sig=0", 1), "x"); status != http.StatusForbidden {
		t.Fatalf("a wrong signature: %d", status)
	}
	short, shortAddress := upload("short.txt", "", "5")
	if status, _, _ := raw(t, routes, http.MethodPost, shortAddress, "hello world"); status == http.StatusOK {
		t.Fatal("more bytes than said came in")
	}
	if got := call(t, routes, admin, "files.completeUploadExternal", map[string]string{"files": `[{"id":"` + short + `"}]`}); got["error"] != "file_upload_not_complete" {
		t.Fatalf("an upload without its bytes: %v", got)
	}
	png := "\x89PNG\r\n\x1a\nsynthetic"
	picture, pictureAddress := upload("pic.png", png, "17")
	if status, _, _ := raw(t, routes, http.MethodPost, pictureAddress, png); status != http.StatusOK {
		t.Fatalf("the picture: %d", status)
	}
	done := ok(t, call(t, routes, admin, "files.completeUploadExternal", map[string]string{
		"files": `[{"id":"` + note + `","title":"Note"},{"id":"` + picture + `"}]`, "channel_id": plans, "initial_comment": "two files",
	}), "complete")["files"].([]any)
	if len(done) != 2 || done[0].(map[string]any)["title"] != "Note" || done[1].(map[string]any)["mimetype"] != "image/png" {
		t.Fatalf("the files: %v", done)
	}
	history := ok(t, call(t, routes, member, "conversations.history", map[string]string{"channel": plans, "limit": "1"}), "history")["messages"].([]any)
	message := history[0].(map[string]any)
	files, _ := message["files"].([]any)
	if message["text"] != "two files" || len(files) != 2 {
		t.Fatalf("the message: %v", message)
	}
	noteLink := files[0].(map[string]any)["url_private"].(string)
	status, header, body := raw(t, routes, http.MethodGet, noteLink, "")
	if status != http.StatusOK || body != "hello world" || !strings.HasPrefix(header.Get("Content-Disposition"), "inline") {
		t.Fatalf("reading the note: %d %v %q", status, header, body)
	}
	status, header, _ = raw(t, routes, http.MethodGet, files[0].(map[string]any)["url_private_download"].(string), "")
	if status != http.StatusOK || !strings.HasPrefix(header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("downloading the note: %d %v", status, header)
	}
	status, header, _ = raw(t, routes, http.MethodGet, files[1].(map[string]any)["url_private"].(string), "")
	if status != http.StatusOK || header.Get("Content-Type") != "image/png" || !strings.HasPrefix(header.Get("Content-Disposition"), "inline") {
		t.Fatalf("reading the picture: %d %v", status, header)
	}
	if status, _, _ := raw(t, routes, http.MethodGet, strings.Replace(noteLink, "sig=", "sig=0", 1), ""); status != http.StatusForbidden {
		t.Fatalf("a wrong signature reads: %d", status)
	}
	if info := ok(t, call(t, routes, member, "files.info", map[string]string{"file": note}), "info")["file"].(map[string]any); info["name"] != "note.txt" {
		t.Fatalf("info: %v", info)
	}
	if got := call(t, routes, member, "files.delete", map[string]string{"file": note}); got["error"] != "cant_delete_file" {
		t.Fatalf("another's file deleted: %v", got)
	}
	ok(t, call(t, routes, admin, "files.delete", map[string]string{"file": note}), "delete")
	if status, _, _ := raw(t, routes, http.MethodGet, noteLink, ""); status != http.StatusNotFound {
		t.Fatalf("a deleted file reads: %d", status)
	}
	history = ok(t, call(t, routes, member, "conversations.history", map[string]string{"channel": plans, "limit": "1"}), "history")["messages"].([]any)
	if files, _ := history[0].(map[string]any)["files"].([]any); len(files) != 1 {
		t.Fatalf("after deleting one: %v", history[0])
	}
	if got := call(t, routes, member, "files.info", map[string]string{"file": note}); got["error"] != "file_not_found" {
		t.Fatalf("a deleted file's info: %v", got)
	}
}

// files.list finds the files one may see — in a conversation, by kind,
// a page at a time — and a conversation's links are its messages' links.
func TestFileLists(t *testing.T) {
	routes, service := serverWith(t)
	filesFor(service)
	const admin, member = "admin00000000001", "member0000000002"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	ok(t, call(t, routes, member, "team.info", nil), "team.info")
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	hidden := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "hidden", "is_private": "true"}), "create")["channel"].(map[string]any)["id"].(string)
	share := func(channel, name, body string) {
		t.Helper()
		got := ok(t, call(t, routes, admin, "files.getUploadURLExternal", map[string]string{"filename": name, "length": strconv.Itoa(len(body))}), "url")
		if status, _, _ := raw(t, routes, http.MethodPost, got["upload_url"].(string), body); status != http.StatusOK {
			t.Fatalf("upload %s: %d", name, status)
		}
		ok(t, call(t, routes, admin, "files.completeUploadExternal", map[string]string{"files": `[{"id":"` + got["file_id"].(string) + `"}]`, "channel_id": channel}), "complete")
	}
	share(plans, "a.png", "\x89PNG one")
	// As Slack's own libraries send one: a form's "body".
	form := ok(t, call(t, routes, admin, "files.getUploadURLExternal", map[string]string{"filename": "b.txt", "length": "3"}), "url")
	request := httptest.NewRequest(http.MethodPost, form["upload_url"].(string), strings.NewReader("--x\r\nContent-Disposition: form-data; name=\"body\"; filename=\"blob\"\r\nContent-Type: application/octet-stream\r\n\r\ntwo\r\n--x--\r\n"))
	request.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	response := httptest.NewRecorder()
	routes.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("an upload by a form: %d %s", response.Code, response.Body)
	}
	ok(t, call(t, routes, admin, "files.completeUploadExternal", map[string]string{"files": `[{"id":"` + form["file_id"].(string) + `"}]`, "channel_id": plans}), "complete")
	share(hidden, "c.txt", "three")
	list := func(who string, args map[string]string) []any {
		t.Helper()
		return ok(t, call(t, routes, who, "files.list", args), "files.list")["files"].([]any)
	}
	if files := list(member, map[string]string{"channel": plans}); len(files) != 2 || files[0].(map[string]any)["name"] != "b.txt" {
		t.Fatalf("the channel's files: %v", files)
	}
	if files := list(member, nil); len(files) != 2 {
		t.Fatalf("a member sees a private channel's file: %v", files)
	}
	if files := list(admin, nil); len(files) != 3 {
		t.Fatalf("all the admin's: %v", files)
	}
	if files := list(member, map[string]string{"channel": plans, "types": "images"}); len(files) != 1 || files[0].(map[string]any)["name"] != "a.png" {
		t.Fatalf("images: %v", files)
	}
	page := ok(t, call(t, routes, admin, "files.list", map[string]string{"count": "2", "page": "2"}), "page")
	if files := page["files"].([]any); len(files) != 1 || page["paging"].(map[string]any)["pages"] != float64(2) {
		t.Fatalf("the second page: %v", page)
	}
	ok(t, call(t, routes, admin, "chat.postMessage", map[string]string{"channel": plans, "text": "see <https://example.com/a|the plan> and <https://example.com/b>"}), "links")
	links := ok(t, call(t, routes, member, "conversations.links", map[string]string{"channel": plans}), "links")["links"].([]any)
	if len(links) != 2 || links[0].(map[string]any)["title"] != "the plan" || links[1].(map[string]any)["url"] != "https://example.com/b" {
		t.Fatalf("the links: %v", links)
	}
}

// A clip is a file that says how long it lasts, the shape of its sound and
// its still picture, which is no file of its own; one that says what can't
// be is refused, and deleting it takes the still too.
func TestClips(t *testing.T) {
	routes, service := serverWith(t)
	filesFor(service)
	const admin = "admin00000000001"
	ok(t, call(t, routes, admin, "admin.teams.create", map[string]string{"team_name": "Team", "team_domain": "team"}), "admin.teams.create")
	plans := ok(t, call(t, routes, admin, "conversations.create", map[string]string{"name": "plans"}), "create")["channel"].(map[string]any)["id"].(string)
	upload := func(name, body string) string {
		t.Helper()
		got := ok(t, call(t, routes, admin, "files.getUploadURLExternal", map[string]string{"filename": name, "length": strconv.Itoa(len(body))}), "url")
		if status, _, _ := raw(t, routes, http.MethodPost, got["upload_url"].(string), body); status != http.StatusOK {
			t.Fatalf("upload %s: %d", name, status)
		}
		return got["file_id"].(string)
	}
	complete := func(files string) map[string]any {
		return call(t, routes, admin, "files.completeUploadExternal", map[string]string{"files": files, "channel_id": plans})
	}
	video, still := upload("video_message.mp4", "synthetic video"), upload("still.jpg", "synthetic still")
	file := ok(t, complete(`[{"id":"`+video+`","media":{"subtype":"slack_video","duration_ms":11000,"audio_wave_samples":[10,100,40]},"thumb":"`+still+`"}]`), "a video clip")["files"].([]any)[0].(map[string]any)
	if file["media_display_type"] != "video" || file["duration_ms"] != float64(11000) || len(file["audio_wave_samples"].([]any)) != 3 || file["mimetype"] != "video/mp4" {
		t.Fatalf("the clip: %v", file)
	}
	thumb := file["thumb_video"].(string)
	if status, header, body := raw(t, routes, http.MethodGet, thumb, ""); status != http.StatusOK || header.Get("Content-Type") != "image/jpeg" || body != "synthetic still" {
		t.Fatalf("its still: %d %v %q", status, header, body)
	}
	if status, _, _ := raw(t, routes, http.MethodGet, strings.Replace(thumb, "thumb=1&", "", 1), ""); status != http.StatusForbidden {
		t.Fatalf("the still's address read the clip: %d", status)
	}
	if answer := call(t, routes, admin, "files.info", map[string]string{"file": still}); answer["error"] != "file_not_found" {
		t.Fatalf("the still is a file of its own: %v", answer)
	}
	sound := ok(t, complete(`[{"id":"`+upload("audio_message.webm", "synthetic sound")+`","media":{"subtype":"slack_audio","duration_ms":4000}}]`), "a sound")["files"].([]any)[0].(map[string]any)
	if sound["mimetype"] != "audio/webm" || sound["media_display_type"] != "audio" {
		t.Fatalf("the sound: %v", sound)
	}
	for _, media := range []string{`{"subtype":"slack_video","duration_ms":999999}`, `{"subtype":"other","duration_ms":1}`, `{"subtype":"slack_audio","duration_ms":1,"audio_wave_samples":[101]}`} {
		if answer := complete(`[{"id":"` + upload("x.mp4", "x") + `","media":` + media + `}]`); answer["error"] != "invalid_arguments" {
			t.Fatalf("%s: %v", media, answer)
		}
	}
	ok(t, call(t, routes, admin, "files.delete", map[string]string{"file": video}), "delete")
	if status, _, _ := raw(t, routes, http.MethodGet, thumb, ""); status != http.StatusNotFound {
		t.Fatalf("the deleted clip's still reads: %d", status)
	}
}
