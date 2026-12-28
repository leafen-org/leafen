package smoke

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// What the tests of who may do what share: a server started on its own
// empty folder with whatever the operator set in its environment, the
// people on it — its first administrator, the accounts the administrator
// makes, each signed in on a device of its own by a one-time code — and the
// calls they make, each answered with its status and Leafen's error code.
// Accounts sign in by device codes, as a person whose administrator added
// them does, so no test holds a password.

// accessSite is one server and the people on it.
type accessSite struct {
	program string
	dir     string
	server  *server
	origin  string
	// door is the server's tunnel door, which its commands are told too.
	door int
}

// accessPerson is an account signed in on a device of its own.
type accessPerson struct {
	name, email, id string
	// token is the device's sign-in, sent as its bearer.
	token string
}

// accessAnswer is what the server answered a call.
type accessAnswer struct {
	status int
	// code is Leafen's error code, when it refused.
	code string
	raw  []byte
}

// startAccessSite starts the program on a new empty folder of the test's
// own, with env (NAME=value) added to the environment every smoke server
// runs with, on the smoke tests' ports. It runs until the test ends.
func startAccessSite(t *testing.T, program string, env ...string) *accessSite {
	t.Helper()
	port, door := ports(t)
	dir := filepath.Join(t.TempDir(), "data")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	s := &accessSite{program: program, dir: dir, door: door}
	s.server = serve(t, t, program, dir, port, door, env...)
	s.origin = s.server.origin
	return s
}

// leafen runs one of the program's commands on the site's folder, as its
// operator does on the server's computer.
func (s *accessSite) leafen(t *testing.T, args ...string) string {
	t.Helper()
	return leafen(t, s.program, s.dir, s.door, args...)
}

// call sends one request below the API's root with the token as its bearer
// (none when ""), the body as JSON (none when nil) and the headers given as
// name, value pairs.
func (s *accessSite) call(t *testing.T, token, method, path string, body any, header ...string) accessAnswer {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	ctx, cancel := context.WithTimeout(context.Background(), requestWait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, s.origin+apiPath+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for index := 0; index+1 < len(header); index += 2 {
		req.Header.Add(header[index], header[index+1])
	}
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	return accessAnswer{status: response.StatusCode, code: accessErrorCode(raw), raw: raw}
}

// accessErrorCode is the error code in a refusal's body, or "".
func accessErrorCode(raw []byte) string {
	var refusal struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &refusal) != nil {
		return ""
	}
	return refusal.Error.Code
}

// ok says whether the server did what was asked.
func (a accessAnswer) ok() bool { return a.status >= 200 && a.status < 300 }

func (a accessAnswer) String() string {
	if a.code != "" {
		return fmt.Sprintf("%d %s", a.status, a.code)
	}
	return strconv.Itoa(a.status)
}

// want fails the step unless the answer is one of the statuses and, with a
// code given, carries that code.
func (a accessAnswer) want(t *testing.T, what string, code string, statuses ...int) accessAnswer {
	t.Helper()
	for _, status := range statuses {
		if a.status == status && (code == "" || a.code == code) {
			return a
		}
	}
	if a.ok() {
		// What it did answer holds a sign-in or a key: it isn't shown.
		t.Fatalf("%s answered %s, not %v %s", what, a, statuses, code)
	}
	t.Fatalf("%s answered %s, not %v %s: %.300s", what, a, statuses, code, a.raw)
	return a
}

// into reads the answer's JSON into into.
func (a accessAnswer) into(t *testing.T, into any) {
	t.Helper()
	if err := json.Unmarshal(a.raw, into); err != nil {
		t.Fatalf("the answer %s holds no JSON: %v: %.300s", a, err, a.raw)
	}
}

// claimFirstAdministrator makes the server's first administrator from a
// name, as the setup screen does, with the setup code when one is given.
func (s *accessSite) claimFirstAdministrator(t *testing.T, name, setupCode string, header ...string) accessPerson {
	t.Helper()
	body := map[string]any{"name": name, "language": "en"}
	if setupCode != "" {
		body["setupCode"] = setupCode
	}
	var session struct {
		Token string `json:"token"`
		User  struct {
			ID   string `json:"id"`
			Role string `json:"role"`
		} `json:"user"`
	}
	s.call(t, "", http.MethodPost, "/setup/claim", body, header...).
		want(t, "the first administrator's claim", "", http.StatusCreated).into(t, &session)
	if session.Token == "" || session.User.ID == "" || session.User.Role != "administrator" {
		t.Fatalf("the claim made %+v, not a signed-in administrator", session.User)
	}
	return accessPerson{name: name, id: session.User.ID, token: session.Token}
}

// turnOnService turns a service on for everyone, as its administrator does
// from the start screen of a new server, which begins with the pages alone.
func (s *accessSite) turnOnService(t *testing.T, administrator accessPerson, service string) {
	t.Helper()
	var list struct {
		Items []struct {
			ID    string `json:"id"`
			State string `json:"state"`
		} `json:"items"`
	}
	s.call(t, administrator.token, http.MethodPut, "/admin/services/"+service, map[string]any{"on": true}).
		want(t, "the "+service+" turned on", "", http.StatusOK).into(t, &list)
	for _, line := range list.Items {
		if line.ID == service && line.State == "running" {
			return
		}
	}
	t.Fatalf("the %s isn't running once turned on: %+v", service, list.Items)
}

// account is an account the administrator makes, signed in on a device of
// its own by a one-time code the administrator makes for it.
func (s *accessSite) account(t *testing.T, administrator accessPerson, name string) accessPerson {
	t.Helper()
	email := strings.ToLower(strings.ReplaceAll(name, " ", ".")) + "@example.test"
	var made struct {
		Account struct {
			ID string `json:"id"`
		} `json:"account"`
	}
	s.call(t, administrator.token, http.MethodPost, "/admin/accounts", map[string]any{"email": email, "name": name}).
		want(t, "making the account "+name, "", http.StatusCreated).into(t, &made)
	var code struct {
		Code string `json:"code"`
	}
	s.call(t, administrator.token, http.MethodPost, "/admin/accounts/"+made.Account.ID+"/device-codes", map[string]any{}).
		want(t, "the administrator's code for "+name, "", http.StatusCreated).into(t, &code)
	person := s.joinWithCode(t, code.Code)
	if person.id != made.Account.ID {
		t.Fatalf("the code for %s signed in the account %s", made.Account.ID, person.id)
	}
	person.name, person.email = name, email
	return person
}

// joinWithCode signs a new device in with a one-time code, as "Log in with
// a code" does.
func (s *accessSite) joinWithCode(t *testing.T, code string, header ...string) accessPerson {
	t.Helper()
	var session struct {
		Token string `json:"token"`
		User  struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"user"`
	}
	s.call(t, "", http.MethodPost, "/auth/device", map[string]any{"code": code}, header...).
		want(t, "joining with a one-time code", "", http.StatusCreated).into(t, &session)
	if session.Token == "" || session.User.ID == "" {
		t.Fatalf("joining with a code made no sign-in: %+v", session.User)
	}
	return accessPerson{name: session.User.Name, id: session.User.ID, token: session.Token}
}

// firstWorkspace is the first workspace the person's start lists.
func (s *accessSite) firstWorkspace(t *testing.T, person accessPerson) string {
	t.Helper()
	var start struct {
		Workspaces []struct {
			ID string `json:"id"`
		} `json:"workspaces"`
	}
	s.call(t, person.token, http.MethodGet, "/bootstrap", nil).want(t, "the start", "", http.StatusOK).into(t, &start)
	if len(start.Workspaces) == 0 {
		t.Fatalf("%s has no workspace", person.name)
	}
	return start.Workspaces[0].ID
}

// accessRequests numbers each test's requests apart, so that no two share
// a request id.
var accessRequests struct {
	sync.Mutex
	next int
}

// accessRequestID is a new request id.
func accessRequestID(kind string) string {
	accessRequests.Lock()
	defer accessRequests.Unlock()
	accessRequests.next++
	return fmt.Sprintf("access-%s-%d-%d", kind, time.Now().UnixNano(), accessRequests.next)
}
