package v3

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/directory"
	"leafen.org/leafen/internal/drive/store"
)

// The people of these tests, none of whom is anyone's: ann owns what is
// shared, eve edits it, bob reads it, and out, from outside her
// organization, has its link alone.
var historyPeople = map[string]account.Identity{
	"ann": {UserID: "ann", Name: "Ann Synthetic", Email: "ann@synthetic.test"},
	"eve": {UserID: "eve", Name: "Eve Synthetic", Email: "eve@synthetic.test"},
	"bob": {UserID: "bob", Name: "Bob Synthetic", Email: "bob@synthetic.test"},
	"out": {UserID: "out", Name: "Out Synthetic", Email: "out@elsewhere.test"},
}

// historyWorld is a drive on files of its own, asked as each of them.
type historyWorld struct {
	t   *testing.T
	api *API
}

func newHistoryWorld(t *testing.T) *historyWorld {
	t.Helper()
	ctx, dir := context.Background(), t.TempDir()
	shared := directory.New()
	checks := account.Checks{
		Administrator: func(context.Context, string) (bool, error) { return false, nil },
		AccountByEmail: func(_ context.Context, email string) (string, bool, error) {
			for id, person := range historyPeople {
				if person.Email == email {
					return id, true, nil
				}
			}
			return "", false, nil
		},
	}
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
	if err == nil {
		_, err = shared.Set(ctx, units.Top().ID, externalSharing, directory.Values{"externalSharingMode": "ALLOWED", "allowPublishingFiles": true})
	}
	if err == nil {
		err = shared.Visitor(ctx, "out")
	}
	if err != nil {
		t.Fatal(err)
	}
	w := &historyWorld{t: t, api: New(data, shared, checks, nil)}
	// The hourly upkeep a first request starts isn't these tests' to run.
	w.api.tended.mutex.Lock()
	w.api.tended.last = time.Now()
	w.api.tended.mutex.Unlock()
	for who := range historyPeople {
		w.do(who, "GET", Root+"about?fields=user", "")
	}
	return w
}

func (w *historyWorld) ask(who, method, address, body string) *httptest.ResponseRecorder {
	w.t.Helper()
	request := httptest.NewRequest(method, address, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	answer := httptest.NewRecorder()
	w.api.ServeHTTP(answer, request.WithContext(account.NewContext(request.Context(), historyPeople[who])))
	return answer
}

// do is ask for what must go through, with the answer's words and its JSON.
func (w *historyWorld) do(who, method, address, body string) (string, map[string]any) {
	w.t.Helper()
	answer, read := w.ask(who, method, address, body), map[string]any{}
	if answer.Code >= 300 || answer.Code != http.StatusNoContent && json.Unmarshal(answer.Body.Bytes(), &read) != nil {
		w.t.Fatalf("%s %s as %s answered %d: %s", method, address, who, answer.Code, answer.Body)
	}
	return answer.Body.String(), read
}

func (w *historyWorld) make(name, mimeType, parent string) string {
	w.t.Helper()
	_, made := w.do("ann", "POST", Root+"files", `{"name":"`+name+`","mimeType":"`+mimeType+`","parents":["`+parent+`"]}`)
	return made["id"].(string)
}

func (w *historyWorld) share(id, permission string) {
	w.t.Helper()
	w.do("ann", "POST", Root+"files/"+id+"/permissions?sendNotificationEmail=false", permission)
}

// Whom a file is shared with is told in its history to who sees its sharing,
// as its permissions' list is, and to no one else: a reader has their own
// access and the general one of it, and no folder they can't open is named.
func TestHistoryKeepsWhomAFileIsSharedWith(t *testing.T) {
	w := newHistoryWorld(t)
	hidden, plain := w.make("Hidden folder", FolderType, "root"), w.make("Plain folder", FolderType, "root")
	secret := w.make("Secret original.txt", "text/plain", hidden)
	_, copied := w.do("ann", "POST", Root+"files/"+secret+"/copy", `{"name":"Shared.txt","parents":["`+hidden+`"]}`)
	file := copied["id"].(string)
	w.do("ann", "PATCH", Root+"files/"+file+"?addParents="+plain+"&removeParents="+hidden, `{}`)
	w.do("ann", "PATCH", Root+"files/"+file+"?addParents="+hidden+"&removeParents="+plain, `{}`)
	w.share(file, `{"type":"user","role":"writer","emailAddress":"eve@synthetic.test"}`)
	w.share(file, `{"type":"user","role":"reader","emailAddress":"partner@elsewhere.test"}`)
	w.share(file, `{"type":"user","role":"reader","emailAddress":"bob@synthetic.test"}`)
	w.share(file, `{"type":"anyone","role":"reader"}`)

	item, everywhere := `{"itemName":"items/`+file+`","pageSize":100}`, `{"leafenEverywhere":true,"pageSize":100}`
	sharees := []string{"partner@elsewhere.test", "eve", "Eve Synthetic", "bob", "Bob Synthetic"}
	places := []string{hidden, "Hidden folder", plain, "Plain folder", secret, "Secret original"}
	for _, each := range []struct {
		who, query   string
		list         int
		told, untold []string
	}{
		{"ann", item, http.StatusOK, append([]string{`"anyone"`}, append(slices.Clone(sharees), places...)...), nil},
		{"eve", item, http.StatusOK, append([]string{`"anyone"`}, sharees...), places},
		{"bob", item, http.StatusForbidden, []string{`"anyone"`, "people/bob", "Ann Synthetic", "ann@synthetic.test"}, append([]string{"partner@", "eve", "Eve Synthetic"}, places...)},
		{"bob", everywhere, http.StatusForbidden, []string{"people/bob"}, append([]string{"partner@", "eve", "Eve Synthetic"}, places...)},
		{"out", item, http.StatusForbidden, []string{`"anyone"`, "Ann Synthetic"}, append([]string{"@", "eve", "bob", "Eve Synthetic", "Bob Synthetic"}, places...)},
	} {
		// The history goes by the one door the list of permissions has.
		if got := w.ask(each.who, "GET", Root+"files/"+file+"/permissions", "").Code; got != each.list {
			t.Errorf("%s: the permissions' list answers %d, not %d", each.who, got, each.list)
		}
		said, _ := w.do(each.who, "POST", ActivityRoot+"activity:query", each.query)
		for _, word := range each.told {
			if !strings.Contains(said, word) {
				t.Errorf("%s asking %s isn't told %q: %s", each.who, each.query, word, said)
			}
		}
		for _, word := range each.untold {
			if strings.Contains(said, word) {
				t.Errorf("%s asking %s is told %q: %s", each.who, each.query, word, said)
			}
		}
	}

	// Nor does a search say it, asked for one address after another.
	for _, each := range []struct {
		who, query string
		found      bool
	}{
		{"ann", `'partner@elsewhere.test' in readers`, true}, {"eve", `'partner@elsewhere.test' in readers`, true},
		{"bob", `'partner@elsewhere.test' in readers`, false}, {"bob", `'eve@synthetic.test' in writers`, false},
		{"bob", `not 'partner@elsewhere.test' in readers`, true}, {"bob", `'bob@synthetic.test' in readers`, true}, {"bob", `'ann@synthetic.test' in owners`, true},
	} {
		said, _ := w.do(each.who, "GET", Root+"files?q="+url.QueryEscape(each.query), "")
		if strings.Contains(said, file) != each.found {
			t.Errorf("%s searching %s: found is not %t: %s", each.who, each.query, each.found, said)
		}
	}

	// The notice of a share names no folder they can't open either.
	if said, _ := w.do("bob", "GET", Root+"inbox", ""); !strings.Contains(said, file) || strings.Contains(said, hidden) {
		t.Errorf("the reader's notices: %s", said)
	}

	// Gone for good, its owner's history still says what was done with it, and the reader's nothing.
	w.do("ann", "DELETE", Root+"files/"+file, "")
	w.do("ann", "DELETE", Root+"files/"+hidden, "")
	if said, _ := w.do("ann", "POST", ActivityRoot+"activity:query", `{"pageSize":100}`); !strings.Contains(said, "partner@") || !strings.Contains(said, "Hidden folder") {
		t.Errorf("the owner's history of a file gone for good: %s", said)
	}
	if said, _ := w.do("bob", "POST", ActivityRoot+"activity:query", everywhere); strings.Contains(said, "partner@") || strings.Contains(said, "Hidden folder") {
		t.Errorf("a reader's history of a file gone for good: %s", said)
	}
}
