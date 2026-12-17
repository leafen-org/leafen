package drive

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/directory"
	v3 "leafen.org/leafen/internal/drive/v3"
)

// With no sign-in the office's engines are had for a file that is open to
// anyone with the link, at an address that names no one, and only as it was
// signed; the editors' way to a file and the organization's directory answer
// no one; and every answer keeps itself out of searches.
func TestTheOfficeWithNoSignIn(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	shared := directory.New()
	service := New(Config{Enabled: func(context.Context) bool { return true }, Directory: shared})
	if err := shared.DataFile().Open(ctx, filepath.Join(dir, "directory.db")); err != nil {
		t.Fatal(err)
	}
	if err := service.DataFile().Open(ctx, filepath.Join(dir, "drive.db")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = service.DataFile().Close(ctx) })
	const hash = "0123456789abcdef"
	// The office's packages as a small one, under a known hash.
	kept := engines
	t.Cleanup(func() { engines = kept })
	engines = map[string]func() (enginePackage, error){}
	for name := range kept {
		engines[name] = func() (enginePackage, error) {
			return enginePackage{Version: "1", Hash: hash, Files: fstest.MapFS{"ui/light.js": {Data: []byte("// drawn")}}}, nil
		}
	}
	checks := account.Checks{Administrator: func(_ context.Context, id string) (bool, error) { return id == "ann", nil }}
	routes := map[string]http.Handler{"/drive/": service.DriveRoutes(checks), "/office/": service.OfficeRoutes(checks)}
	ask := func(who, method, address, body string, header ...string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, address, strings.NewReader(body))
		for at := 0; at+1 < len(header); at += 2 {
			request.Header.Set(header[at], header[at+1])
		}
		if who != "" {
			request = request.WithContext(account.NewContext(request.Context(), account.Identity{UserID: who, Name: who}))
		}
		answer := httptest.NewRecorder()
		routes[address[:strings.Index(address[1:], "/")+2]].ServeHTTP(answer, request)
		if answer.Header().Get("X-Robots-Tag") != "noindex, nofollow" {
			t.Errorf("%s %s doesn't keep itself out of searches", method, address)
		}
		return answer
	}
	read := func(answer *httptest.ResponseRecorder) map[string]any {
		t.Helper()
		found := map[string]any{}
		if err := json.Unmarshal(answer.Body.Bytes(), &found); answer.Code != http.StatusOK || err != nil {
			t.Fatalf("answered %d: %s", answer.Code, answer.Body)
		}
		return found
	}
	id := read(ask("ann", "POST", v3.Root+"files", `{"name":"plan.docx"}`))["id"].(string)
	info := func() map[string]any {
		t.Helper()
		return read(ask("", "GET", "/office/engine/info?file="+id, ""))
	}
	if found := info(); found["available"] != false || found["base"] != nil {
		t.Errorf("a file that isn't open gives %v", found)
	}
	read(ask("ann", "POST", v3.Root+"files/"+id+"/permissions", `{"type":"anyone","role":"reader"}`))
	if found := read(ask("", "GET", "/office/engine/info", "")); found["available"] != false {
		t.Errorf("no file named gives %v", found)
	}
	base, _ := info()["base"].(string)
	if !strings.HasPrefix(base, engineRoot+hash+"/"+v3.AnonymousID+".") || strings.Contains(base, "ann.") {
		t.Fatalf("an open file gives the engines at %q", base)
	}
	whole := strings.TrimSuffix(base, "/")
	signed := whole[strings.LastIndex(whole, ".")+1:]
	for address, wanted := range map[string]int{
		base + "light.js": http.StatusOK, whole + ".again/light.js": http.StatusOK, base + engineSizes: http.StatusOK,
		engineRoot + hash + "/" + v3.AnonymousID + "/light.js":                 http.StatusNotFound,
		engineRoot + hash + "/" + v3.AnonymousID + "..again/light.js":          http.StatusNotFound,
		engineRoot + hash + "/" + v3.AnonymousID + ".x" + signed + "/light.js": http.StatusNotFound,
		engineRoot + hash + "/ann." + signed + "/light.js":                     http.StatusNotFound,
		engineRoot + "fedcba/" + v3.AnonymousID + "." + signed + "/light.js":   http.StatusNotFound,
	} {
		if got := ask("", "GET", address, "").Code; got != wanted {
			t.Errorf("%s answers %d, not %d", address, got, wanted)
		}
	}
	// The editors' way is asked as an editor asks it, its operation named
	// (one named none is told it is unknown before anything is read).
	for _, each := range [][3]string{{"GET", "/office/wopi/files/" + id}, {"POST", "/office/wopi/files/" + id, "LOCK"}, {"GET", "/office/wopi/files/" + id + "/contents"}, {"POST", "/office/wopi/files/" + id + "/contents", "PUT"},
		{"GET", directoryAt.Directory + "users"}, {"GET", directoryAt.Policies}, {"POST", directoryAt.Policies}, {"GET", directoryAt.Reports + "users/all/applications/drive"}, {"GET", directoryAt.Overview}} {
		header := []string{}
		if each[2] != "" {
			header = append(header, "X-WOPI-Override", each[2])
		}
		if got := ask("", each[0], each[1], "", header...).Code; got != http.StatusUnauthorized {
			t.Errorf("%s %s %s answers %d with no sign-in", each[0], each[1], each[2], got)
		}
	}
	ask("ann", "DELETE", v3.Root+"files/"+id+"/permissions/anyoneWithLink", "")
	if found := info(); found["available"] != false {
		t.Errorf("a file closed again gives %v", found)
	}
}
