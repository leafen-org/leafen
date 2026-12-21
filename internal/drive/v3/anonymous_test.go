package v3

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/directory"
	"leafen.org/leafen/internal/drive/store"
	"leafen.org/leafen/internal/storedfiles"
)

// The people of these tests, none of whom is anyone's: ann owns what is
// opened, and bob is another of her organization.
var linkPeople = map[string]account.Identity{
	"ann": {UserID: "ann", Name: "Ann Synthetic", Email: "ann@synthetic.test"},
	"bob": {UserID: "bob", Name: "Bob Synthetic", Email: "bob@synthetic.test"},
}

// linkFiles keeps what these tests store in memory.
var linkFiles = sync.OnceValue(func() *storedfiles.Area {
	var mutex sync.Mutex
	kept := map[string][]byte{}
	storedfiles.Install(storedfiles.Backend{
		Write: func(_ context.Context, key string, body io.Reader) error {
			read, err := io.ReadAll(body)
			mutex.Lock()
			defer mutex.Unlock()
			kept[key] = read
			return err
		},
		Open: func(_ context.Context, key string) (storedfiles.Reader, error) {
			mutex.Lock()
			defer mutex.Unlock()
			held, found := kept[key]
			if !found {
				return nil, fs.ErrNotExist
			}
			return linkReader{bytes.NewReader(held)}, nil
		},
		Delete: func(context.Context, string) error { return nil },
		List:   func(context.Context, string) ([]storedfiles.Info, error) { return nil, nil },
		Room:   func(int64) error { return nil },
	})
	area := storedfiles.Register("drive-link-tests", func(context.Context, string) (bool, error) { return true, nil })
	return &area
})

type linkReader struct{ *bytes.Reader }

func (linkReader) Close() error       { return nil }
func (linkReader) ModTime() time.Time { return time.Time{} }

// linkWorld is a drive on files of its own, its routes answering with no
// sign-in what a link opens.
type linkWorld struct {
	t      *testing.T
	api    *API
	shared *directory.Directory
	top    string
}

func newLinkWorld(t *testing.T) *linkWorld {
	t.Helper()
	ctx, dir := context.Background(), t.TempDir()
	shared := directory.New()
	checks := account.Checks{Administrator: func(_ context.Context, id string) (bool, error) { return id == "ann", nil }}
	shared.UseAccounts(checks)
	shared.Serve(directory.Service{Name: "drive", Settings: Settings(shared)})
	if err := shared.DataFile().Open(ctx, filepath.Join(dir, "directory.db")); err != nil {
		t.Fatal(err)
	}
	data, err := store.Open(ctx, filepath.Join(dir, "drive.db"), shared)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.Close() })
	units, err := shared.Units(ctx)
	if err != nil {
		t.Fatal(err)
	}
	w := &linkWorld{t: t, api: New(data, shared, checks, linkFiles()), shared: shared, top: units.Top().ID}
	// What follows a change beside the requests — the index, the rules' look
	// at what a file holds — and the hourly upkeep aren't these tests' to run.
	w.api.search.soon.Lock()
	w.api.search.busy = true
	w.api.search.soon.Unlock()
	w.api.tended.mutex.Lock()
	w.api.tended.last = time.Now()
	w.api.tended.mutex.Unlock()
	return w
}

// ask sends a request as someone, or with no sign-in for "".
func (w *linkWorld) ask(who, method, address, kind, body string) *httptest.ResponseRecorder {
	w.t.Helper()
	request := httptest.NewRequest(method, address, strings.NewReader(body))
	if kind != "" {
		request.Header.Set("Content-Type", kind)
	}
	if who != "" {
		request = request.WithContext(account.NewContext(request.Context(), linkPeople[who]))
	}
	answer := httptest.NewRecorder()
	w.api.ServeHTTP(answer, request)
	return answer
}

// do is ask as someone for what must go through, read as JSON.
func (w *linkWorld) do(who, method, address, body string) map[string]any {
	w.t.Helper()
	answer := w.ask(who, method, address, "application/json", body)
	read := map[string]any{}
	if answer.Code >= 300 || answer.Code != http.StatusNoContent && json.Unmarshal(answer.Body.Bytes(), &read) != nil {
		w.t.Fatalf("%s %s as %q answered %d: %s", method, address, who, answer.Code, answer.Body)
	}
	return read
}

// status is what a read answers with no sign-in.
func (w *linkWorld) status(address string) int {
	w.t.Helper()
	return w.ask("", "GET", address, "", "").Code
}

func (w *linkWorld) folder(name, parent string) string {
	w.t.Helper()
	parents := ""
	if parent != "" {
		parents = `,"parents":["` + parent + `"]`
	}
	return w.do("ann", "POST", Root+"files", `{"name":"`+name+`","mimeType":"`+FolderType+`"`+parents+`}`)["id"].(string)
}

// file is ann's file with a content, in a folder or a shared drive.
func (w *linkWorld) file(name, mimeType, content, parent string) string {
	w.t.Helper()
	made := w.ask("ann", "POST", UploadAlias+"files?uploadType=multipart", `multipart/related; boundary="part"`,
		"--part\r\nContent-Type: application/json\r\n\r\n{\"name\":\"first-"+name+"\",\"parents\":[\""+parent+"\"]}\r\n--part\r\nContent-Type: "+mimeType+"\r\n\r\n"+content+"\r\n--part--\r\n")
	read := map[string]any{}
	if made.Code != http.StatusOK || json.Unmarshal(made.Body.Bytes(), &read) != nil {
		w.t.Fatalf("a file put in answered %d: %s", made.Code, made.Body)
	}
	id := read["id"].(string)
	w.do("ann", "PATCH", Root+"files/"+id, `{"name":"`+name+`"}`)
	return id
}

// open opens an item to anyone with the link, and shut closes it.
func (w *linkWorld) open(id, role string) {
	w.t.Helper()
	w.do("ann", "POST", Root+"files/"+id+"/permissions", `{"type":"anyone","role":"`+role+`"}`)
}

func (w *linkWorld) shut(id string) {
	w.t.Helper()
	w.do("ann", "DELETE", Root+"files/"+id+"/permissions/"+anyoneID, "")
}

func inFolderQuery(id string) string {
	return Root + "files?fields=*&orderBy=name&q=" + url.QueryEscape("'"+id+"' in parents and trashed = false")
}

// Only the routes named here answer a request with no sign-in; every other
// one the drive has refuses it, and one made later must be named here to
// answer it. Each is asked of a film that anyone with the link may open, for
// which nothing but the sign-in is missing.
func TestOnlyNamedRoutesAnswerWithNoSignIn(t *testing.T) {
	w := newLinkWorld(t)
	film := w.file("film.mp4", "video/mp4", "a film", w.folder("Open", ""))
	w.open(film, "writer")
	named := map[string]int{
		// What a link opens. A list needs its folder named, an archive what goes in it, and a track its words asked for.
		"GET " + Root + "files/{fileId}":                      http.StatusOK,
		"GET " + Root + "files":                               http.StatusUnauthorized,
		"POST " + Root + "files/{fileId}/contentLink":         http.StatusOK,
		"POST " + Root + "files/archive":                      http.StatusBadRequest,
		"GET " + Root + "files/{fileId}/captions":             http.StatusOK,
		"GET " + Root + "files/{fileId}/captions/{captionId}": http.StatusUnauthorized,
		// A file's comments, which ask for the fields wanted of them.
		"GET " + Root + "files/{fileId}/comments": http.StatusBadRequest,
		// A presentation's audience asking where its session takes anyone's
		// questions; there is no session x.
		"GET " + Root + "audience/{code}":                              http.StatusNotFound,
		"POST " + Root + "audience/{code}/questions":                   http.StatusNotFound,
		"POST " + Root + "audience/{code}/questions/{questionId}/vote": http.StatusNotFound,
		// A file reported to the server's administrators from its link; this
		// report gives no reason.
		"POST " + Root + "files/{fileId}/leafenReport": http.StatusBadRequest,
		// A file published to the web, by its address; x is none, and the
		// report gives no reason.
		"GET " + PublishedPath + "{token}":         http.StatusNotFound,
		"GET " + PublishedPath + "{token}/content": http.StatusNotFound,
		"POST " + PublishedPath + "{token}/report": http.StatusBadRequest,
		// Addresses that were signed for someone, which this one wasn't.
		"GET " + ContentPath + "{key}":     http.StatusNotFound,
		"GET " + ThumbnailPath + "{key}":   http.StatusNotFound,
		"GET " + ArchivePath + "{key}":     http.StatusForbidden,
		"GET " + TakeoutPath + "/{key}":    http.StatusNotFound,
		"GET " + VaultExportPath + "{key}": http.StatusNotFound,
		"GET " + VaultFoundPath + "{key}":  http.StatusNotFound,
		"GET " + Root + "pictures/{mark}":  http.StatusNotFound,
		// Paths no route has.
		Root: http.StatusNotFound, UploadRoot: http.StatusNotFound, UploadAlias: http.StatusNotFound,
	}
	part := regexp.MustCompile(`\{[^}]+\}`)
	met := map[string]bool{}
	for _, pattern := range w.api.Routes() {
		method, path, given := strings.Cut(pattern, " ")
		if !given {
			method, path = "GET", pattern
		}
		path = part.ReplaceAllString(strings.ReplaceAll(path, "{fileId}", film), "x")
		if strings.HasSuffix(path, "/") {
			path += "x"
		}
		wanted := http.StatusUnauthorized
		if answers, is := named[pattern]; is {
			wanted, met[pattern] = answers, true
		}
		if answer := w.ask("", method, path, "application/json", "{}"); answer.Code != wanted {
			t.Errorf("%s answers %d with no sign-in, not %d: %.200s", pattern, answer.Code, wanted, answer.Body)
		}
	}
	for pattern := range named {
		if !met[pattern] {
			t.Errorf("%s is named and no route has it", pattern)
		}
	}
	// What such a route is asked beside its own is a person's too.
	folder := w.folder("Open too", "")
	w.open(folder, "reader")
	inside := "q=" + url.QueryEscape("'"+folder+"' in parents")
	for _, asked := range []string{"q=" + url.QueryEscape("name contains 'film'"), "q=" + url.QueryEscape("'"+folder+"' in parents or name contains 'f'"),
		"q=" + url.QueryEscape("'ann@synthetic.test' in owners"), inside + "&corpora=allDrives", inside + "&corpora=drive&driveId=x", inside + "&includeLabels=*",
		inside + "&useDomainAdminAccess=true", "q=" + url.QueryEscape("trashed = true"), ""} {
		if got := w.status(Root + "files?" + asked); got != http.StatusUnauthorized {
			t.Errorf("files?%s answers %d with no sign-in", asked, got)
		}
	}
	if got := w.status(Root + "files?" + inside); got != http.StatusOK {
		t.Errorf("a folder open to anyone lists %d with no sign-in", got)
	}
	// A request that means to have a sign-in and has none that counts is told so.
	request := httptest.NewRequest("GET", Root+"files/"+film, nil)
	request.Header.Set("Authorization", "Bearer lapsed")
	answer := httptest.NewRecorder()
	if w.api.ServeHTTP(answer, request); answer.Code != http.StatusUnauthorized {
		t.Errorf("a sign-in that doesn't count answers %d", answer.Code)
	}
}

// With no sign-in an item tells what it is and no more: not whose it is, who
// changed it, what it was before, what is said of it, or where it is past
// the folder that is open; and what isn't open answers as what isn't there.
func TestWhatALinkTellsWithNoSignIn(t *testing.T) {
	w := newLinkWorld(t)
	above := w.folder("Secret above", "")
	folder := w.folder("Open", above)
	file := w.file("report.txt", "text/plain", "the words", folder)
	closed := w.file("closed.txt", "text/plain", "other words", above)
	w.do("ann", "PATCH", Root+"files/"+file, `{"description":"secret description","properties":{"secret":"property"},"appProperties":{"hidden":"one"}}`)
	lead := w.do("ann", "POST", Root+"files", `{"name":"Secret lead","mimeType":"`+ShortcutType+`","shortcutDetails":{"targetId":"`+closed+`"},"parents":["`+folder+`"]}`)["id"].(string)
	inner := w.folder("Secret inner", folder)
	within := w.file("within.txt", "text/plain", "inner words", inner)
	w.do("ann", "PATCH", Root+"files/"+inner, `{"inheritedPermissionsDisabled":true}`)
	w.open(folder, "writer")

	keys := func(resource map[string]any) []string { return slices.Sorted(maps.Keys(resource)) }
	told := w.do("", "GET", Root+"files/"+file+"?fields=*", "")
	if got, want := keys(told), []string{"capabilities", "hasThumbnail", "id", "kind", "mimeType", "modifiedTime", "name", "parents", "size", "thumbnailVersion", "webViewLink"}; !slices.Equal(got, want) {
		t.Errorf("a file tells %v", got)
	}
	for name, may := range told["capabilities"].(map[string]any) {
		if may != (name == "canDownload") {
			t.Errorf("a file open to edit says %s is %v with no sign-in", name, may)
		}
	}
	if got := keys(w.do("", "GET", Root+"files/"+folder+"?fields=*", "")); !slices.Equal(got,
		[]string{"capabilities", "folderColorRgb", "id", "kind", "mimeType", "modifiedTime", "name", "webViewLink"}) {
		t.Errorf("the folder that is open tells %v", got)
	}
	// Listed one at a time, in the order of their names, so that what is left out comes between.
	seen, next := []string{}, ""
	for range 10 {
		page := w.do("", "GET", inFolderQuery(folder)+"&pageSize=1"+next, "")
		for _, each := range page["files"].([]any) {
			seen = append(seen, each.(map[string]any)["name"].(string))
		}
		token, more := page["nextPageToken"].(string)
		if !more {
			break
		}
		read, err := base64.RawURLEncoding.DecodeString(token)
		if err != nil || strings.Contains(strings.ToLower(string(read)), "secret") {
			t.Errorf("the next page's token tells %q (%v)", read, err)
		}
		next = "&pageToken=" + token
	}
	if !slices.Equal(seen, []string{"report.txt"}) {
		t.Errorf("the folder lists %v", seen)
	}
	whole := w.ask("", "GET", inFolderQuery(folder), "", "").Body.String() + w.ask("", "GET", Root+"files/"+file+"?fields=*", "", "").Body.String()
	for _, secret := range []string{"Synthetic", "ann@", "secret", "Secret", "hidden", "first-", "ann\"", "Checksum", "leafen", closed, inner} {
		if strings.Contains(whole, secret) {
			t.Errorf("an answer with no sign-in holds %q", secret)
		}
	}
	// Not there, and there but closed, are one answer.
	missing := w.ask("", "GET", Root+"files/nothing-here", "", "")
	for what, id := range map[string]string{"a closed file": closed, "the folder above": above, "a folder with limited access": inner, "what is in it": within, "a shortcut to a closed file": lead} {
		answer := w.ask("", "GET", Root+"files/"+id, "", "")
		if answer.Code != http.StatusNotFound || strings.ReplaceAll(answer.Body.String(), id, "nothing-here") != missing.Body.String() {
			t.Errorf("%s answers %d: %s", what, answer.Code, answer.Body)
		}
		if got := w.status(inFolderQuery(id)); got != http.StatusNotFound {
			t.Errorf("%s lists %d", what, got)
		}
	}
	for what, asked := range map[string][2]string{"content address": {Root + "files/" + lead + "/contentLink", ""}, "archive": {Root + "files/archive", `{"fileIds":["` + lead + `"]}`}} {
		if got := w.ask("", "POST", asked[0], "application/json", asked[1]).Code; got != http.StatusNotFound {
			t.Errorf("a shortcut to a closed file: its %s answers %d", what, got)
		}
	}
	// A shortcut leads to what is open itself.
	w.open(closed, "reader")
	if details := w.do("", "GET", Root+"files/"+lead+"?fields=shortcutDetails", "")["shortcutDetails"]; details == nil || details.(map[string]any)["targetId"] != closed {
		t.Errorf("a shortcut to an open file tells %v", details)
	}
	// Those who sign in have their own rights, not these.
	if may := w.do("bob", "GET", Root+"files/"+file+"?fields=capabilities,owners", ""); may["capabilities"].(map[string]any)["canEdit"] != true || may["owners"] == nil {
		t.Errorf("someone signed in has %v", may)
	}
	// Nothing is kept of whoever read it but that it was read.
	w.api.WriteLog(context.Background())
	count := func(query string) (found int) {
		if err := w.api.store.DB().QueryRowContext(context.Background(), query, AnonymousID).Scan(&found); err != nil {
			t.Fatal(err)
		}
		return found
	}
	if got := w.status(Root + "files/" + file + "?alt=media"); got != http.StatusOK {
		t.Fatalf("the words answer %d", got)
	}
	w.api.WriteLog(context.Background())
	for _, table := range []string{"members", "file_user_state", "file_views"} {
		if found := count(`SELECT COUNT(*) FROM ` + table + ` WHERE user_id = ?`); found != 0 {
			t.Errorf("%s keeps %d of one with no sign-in", table, found)
		}
	}
	if found := count(`SELECT COUNT(*) FROM log_events WHERE event = 'view' AND actor_id = ?`); found != 1 {
		t.Errorf("the log tells %d views with no sign-in", found)
	}
}
