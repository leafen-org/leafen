package smoke

import (
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

// TestCompanyMadeAccountConfirmsByItsCompany holds Leafen to what it says of
// an account its company's directory made: no one knows its password, so its
// person confirms it's them by the company's login, gone through again, and
// nothing less does. Whoever only sits at a signed-in browser of theirs, or
// has them open the address of a login begun elsewhere, gives the account no
// password; a login is good for the thing it was begun for, in the browser
// it was begun in, once.
func TestCompanyMadeAccountConfirmsByItsCompany(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the check starts the server program; skipped with -short")
	}
	s := startAccessSite(t, program(t), "LEAFEN_RATE_LIMIT_PROFILE=test")
	administrator := s.claimFirstAdministrator(t, "Company Administrator", "")
	const domain, email = "company-made.example.test", "sent@company-made.example.test"
	provider := startSignInProvider(t, email)
	login := s.requireCompanySignOn(t, administrator, provider)
	s.directorySends(t, administrator, login, domain, email)
	answer, _ := s.companySignOn(t, login, nil)
	token := answer.want(t, "the first sign-on", "", http.StatusOK).token(t)
	// Just logged in, its person would only be asked for that login again.
	s.signedInHoursAgo(t, s.accountOf(t, email), 1)

	var ways struct {
		Password bool `json:"password"`
		SSO      bool `json:"sso"`
	}
	s.call(t, token, http.MethodGet, "/account/reauth", nil).want(t, "the ways to confirm", "", http.StatusOK).into(t, &ways)
	if ways.Password || !ways.SSO {
		t.Fatalf("the account confirms by its password %v, by its company's login %v; want the company's login alone", ways.Password, ways.SSO)
	}

	const setting = "account.password.set"
	password := map[string]any{"newPassword": "synthetic first password", "newPasswordConfirm": "synthetic first password"}
	set := func(browser *http.Client, confirmed companyConfirmed) accessAnswer {
		body := map[string]any{"ssoTicket": confirmed.ticket, "ssoCode": confirmed.code}
		for name, value := range password {
			body[name] = value
		}
		return s.callFrom(t, browser, token, "/account/password", body)
	}
	s.call(t, token, http.MethodPost, "/account/password", password).
		want(t, "a first password from a sign-in alone", "LEAFEN_PASSWORD_SET_CONFIRM", http.StatusForbidden)

	browser := newBrowser(t)
	set(newBrowser(t), s.confirmByCompany(t, browser, token, setting)).
		want(t, "a login from another browser", "LEAFEN_REAUTH_REFUSED", http.StatusForbidden)
	set(browser, s.confirmByCompany(t, browser, token, "account.passkey.add")).
		want(t, "a login begun for something else", "LEAFEN_REAUTH_REFUSED", http.StatusForbidden)
	provider.subject, provider.email = "someone-else", "someone.else@"+domain
	set(browser, s.confirmByCompany(t, browser, token, setting)).
		want(t, "a login as someone else", "LEAFEN_REAUTH_SSO_OTHER_ACCOUNT", http.StatusForbidden)

	provider.subject, provider.email = "limit-person", email
	confirmed := s.confirmByCompany(t, browser, token, setting)
	set(browser, confirmed).want(t, "the person's own login", "", http.StatusNoContent)
	set(browser, confirmed).want(t, "the same login again", "", http.StatusForbidden, http.StatusConflict)
}

// TestCompanyLoginMadeAccountIsAskedForIt holds Leafen to the same of an
// account the company's OpenID Connect login made, whatever its address: it
// is asked for that login before a first password, but not in the minutes
// after its person logged in. A login only turned off leaves nothing to
// confirm by, and says so; its connection deleted, the account is one like
// any other, and its person gives themselves the way in they need then.
func TestCompanyLoginMadeAccountIsAskedForIt(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the check starts the server program; skipped with -short")
	}
	s := startAccessSite(t, program(t), "LEAFEN_RATE_LIMIT_PROFILE=test")
	administrator := s.claimFirstAdministrator(t, "Company Administrator", "")
	provider := startSignInProvider(t, "just.in@login-made.example.test")
	login := s.requireCompanySignOn(t, administrator, provider)
	// The company holds no domain here, so its login makes an account for
	// someone new only while the server takes sign-ups.
	s.setServerSettings(t, "signup_policy = 'public'")
	setPassword := func(token string) accessAnswer {
		return s.call(t, token, http.MethodPost, "/account/password",
			map[string]any{"newPassword": "synthetic first password", "newPasswordConfirm": "synthetic first password"})
	}
	answer, _ := s.companySignOn(t, login, nil)
	setPassword(answer.want(t, "the first person's login", "", http.StatusOK).token(t)).
		want(t, "a first password right after the login", "", http.StatusNoContent)

	const email = "in.for.a.while@login-made.example.test"
	provider.subject, provider.email = "second-person", email
	answer, _ = s.companySignOn(t, login, nil)
	token := answer.want(t, "the second person's login", "", http.StatusOK).token(t)
	s.signedInHoursAgo(t, s.accountOf(t, email), 1)
	setPassword(token).want(t, "a first password from a sign-in an hour old", "LEAFEN_PASSWORD_SET_CONFIRM", http.StatusForbidden)

	connection := "/admin/sso/connections/" + s.connectionOf(t, login)
	s.call(t, administrator.token, http.MethodPut, connection+"/oidc", map[string]any{"enabled": false}).
		want(t, "the login turned off", "", http.StatusOK)
	setPassword(token).want(t, "a first password with the login off", "LEAFEN_REAUTH_SSO_OFF", http.StatusConflict)
	s.call(t, administrator.token, http.MethodDelete, connection, nil).want(t, "the connection deleted", "", http.StatusNoContent)
	setPassword(token).want(t, "a first password with the connection gone", "", http.StatusNoContent)
}

// accountOf is the id of the account that holds an address, read where the
// server keeps it.
func (s *accessSite) accountOf(t *testing.T, email string) string {
	t.Helper()
	return s.kept(t, `SELECT id FROM users WHERE email = ?`, email)
}

// connectionOf is the connection whose OpenID Connect login has an id.
func (s *accessSite) connectionOf(t *testing.T, login string) string {
	t.Helper()
	return s.kept(t, `SELECT connection_id FROM leafen_oidc_providers WHERE id = ?`, login)
}

// kept is one text the server keeps, read beside it.
func (s *accessSite) kept(t *testing.T, query, value string) string {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(s.dir, "data.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	found := ""
	if err := db.QueryRowContext(t.Context(), query, value).Scan(&found); err != nil {
		t.Fatal(err)
	}
	return found
}

// directorySends has the company's directory make an account: the company
// holds the domain, whose proof is a record of the internet's names that a
// test has none of, so it is written where the server keeps it.
func (s *accessSite) directorySends(t *testing.T, administrator accessPerson, login, domain, email string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(s.dir, "data.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	connection := s.connectionOf(t, login)
	now := time.Now().UnixMilli()
	if _, err := db.ExecContext(t.Context(), `INSERT INTO leafen_server_domains
		(domain, connection_id, status, challenge, verified_at, created_at, updated_at) VALUES (?, ?, 'verified', 'synthetic', ?, ?, ?)`,
		domain, connection, now, now, now); err != nil {
		t.Fatal(err)
	}
	scim := "/admin/sso/connections/" + connection + "/scim"
	s.call(t, administrator.token, http.MethodPut, scim, map[string]any{
		"enabled": true, "provisioningMode": "scim_v2", "deprovisionAction": "deactivate",
	}).want(t, "the company's directory", "", http.StatusOK)
	var key struct {
		Token string `json:"token"`
	}
	s.call(t, administrator.token, http.MethodPost, scim+"/tokens", map[string]any{"label": "test"}).
		want(t, "the directory's token", "", http.StatusCreated).into(t, &key)
	s.call(t, key.Token, http.MethodPost, "/scim/v2/Users", map[string]any{
		"schemas": []string{"urn:ietf:params:scim:schemas:core:2.0:User"}, "userName": email, "active": true,
		"displayName": "Sent Person", "emails": []map[string]any{{"value": email, "primary": true}},
	}).want(t, "the person the directory sent", "", http.StatusCreated)
}

// companyConfirmed is what a company's login gone through again gives.
type companyConfirmed struct{ ticket, code string }

var companyPageCode = regexp.MustCompile(`"code":"([^"]+)"`)

// confirmByCompany begins the company's login for an action, goes through it
// in the browser and reads the code its last page hands to the screen.
func (s *accessSite) confirmByCompany(t *testing.T, browser *http.Client, token, action string) companyConfirmed {
	t.Helper()
	var begun struct {
		Ticket string `json:"ticket"`
		Start  string `json:"start"`
	}
	s.call(t, token, http.MethodPost, "/account/reauth/sso", map[string]any{"action": action}).
		want(t, "the company's login begun", "", http.StatusOK).into(t, &begun)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, s.origin+begun.Start, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept", "text/html")
	response, err := browser.Do(req)
	if err != nil {
		t.Fatalf("the company's login: %v", err)
	}
	defer response.Body.Close()
	page, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	code := companyPageCode.FindSubmatch(page)
	if code == nil {
		t.Fatalf("the company's login ended with %d and no code", response.StatusCode)
	}
	return companyConfirmed{ticket: begun.Ticket, code: string(code[1])}
}

// newBrowser is a browser of its own, with nothing kept in it yet.
func newBrowser(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Jar: jar, Timeout: requestWait}
}

// callFrom sends a signed-in browser's request, with what is kept in it.
func (s *accessSite) callFrom(t *testing.T, browser *http.Client, token, path string, body any) accessAnswer {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	at, err := url.Parse(s.origin + apiPath + path)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, at.String(), strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", s.origin)
	req.Header.Set("Authorization", "Bearer "+token)
	response, err := browser.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	defer response.Body.Close()
	answer, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return accessAnswer{status: response.StatusCode, code: accessErrorCode(answer), raw: answer}
}
