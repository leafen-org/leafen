package smoke

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// TestLoginFromTheAppConfirmsForItsWindow holds Leafen to what it says of a
// login the desktop app opens in the computer's browser to confirm its person
// before what can't be undone: what comes back goes to the app on that
// computer and is good for the window that began it alone — with what only it
// holds, for the step it asked about, for that person, once — and it is sent
// to no other place, so the address of a login someone else began gives them
// nothing when it is opened.
func TestLoginFromTheAppConfirmsForItsWindow(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the check starts the server program; skipped with -short")
	}
	s := startAccessSite(t, program(t), "LEAFEN_RATE_LIMIT_PROFILE=test")
	administrator := s.claimFirstAdministrator(t, "App Login Administrator", "")
	const email, other = "linked@app-login.example.test", "other@app-login.example.test"
	provider := startSignInProvider(t, email)
	login := s.requireCompanySignOn(t, administrator, provider)
	comesIn := func(address string) string {
		s.call(t, administrator.token, http.MethodPost, "/admin/accounts", map[string]any{"email": address, "name": "Linked"}).
			want(t, "the account an administrator made", "", http.StatusCreated)
		provider.subject, provider.email = address, address
		answer, _ := s.companySignOn(t, login, nil)
		return answer.want(t, "its login", "", http.StatusOK).token(t)
	}
	stranger, token := comesIn(other), comesIn(email)

	const action, back = "smoke.service.final", "http://127.0.0.1:9/leafen-sign-in/smoke"
	verifier := strings.Repeat("app-window-", 5)
	challenge := func(of string) string {
		made := sha256.Sum256([]byte(of))
		return base64.RawURLEncoding.EncodeToString(made[:])
	}
	type begun struct {
		Ticket string `json:"ticket"`
		Start  string `json:"start"`
	}
	begins := func() (one begun) {
		s.call(t, token, http.MethodPost, "/account/reauth/sso", map[string]any{"action": action}).want(t, "a login begun", "", http.StatusOK).into(t, &one)
		return one
	}
	// opens is the browser's way through the login, to where the app waits: the code it brings.
	opens := func(one begun, to string) (code string, status int) {
		errArrived := errors.New("arrived")
		browser := newBrowser(t)
		browser.CheckRedirect = func(next *http.Request, _ []*http.Request) error {
			if strings.HasPrefix(next.URL.String(), back) {
				code = next.URL.Query().Get("reauthCompletion")
				return errArrived
			}
			return nil
		}
		answer, err := browser.Get(s.origin + one.Start + "&" + url.Values{"app_return": {to}, "app_challenge": {challenge(verifier)}}.Encode())
		if err != nil && !errors.Is(err, errArrived) {
			t.Fatalf("the login opened in the browser: %v", err)
		}
		defer answer.Body.Close()
		return code, answer.StatusCode
	}
	proves := func(who, action string, one begun, code string, with map[string]any) accessAnswer {
		body := map[string]any{"action": action, "ssoTicket": one.Ticket, "ssoCode": code}
		for name, value := range with {
			body[name] = value
		}
		return s.call(t, who, http.MethodPost, "/account/reauth", body)
	}
	const refused, gone = "LEAFEN_REAUTH_REFUSED", "LEAFEN_REAUTH_SSO_EXPIRED"
	its := map[string]any{"ssoVerifier": verifier}

	for _, wrong := range []struct {
		what, who, action string
		with              map[string]any
	}{
		{"what came back, without what the window holds", token, action, nil},
		{"what came back, with another window's", token, action, map[string]any{"ssoVerifier": strings.Repeat("other-app--", 5)}},
		{"what came back, for another step", token, "smoke.service.other", its},
		{"what came back, sent by another person", stranger, action, its},
	} {
		one := begins()
		code, _ := opens(one, back)
		proves(wrong.who, wrong.action, one, code, wrong.with).want(t, wrong.what, refused, http.StatusForbidden)
		proves(token, action, one, code, its).want(t, wrong.what+", then by the window itself", gone, http.StatusConflict)
	}

	one := begins()
	provider.subject, provider.email = other, other
	code, _ := opens(one, back)
	proves(token, action, one, code, its).want(t, "a login made as someone else", "LEAFEN_REAUTH_SSO_OTHER_ACCOUNT", http.StatusForbidden)
	provider.subject, provider.email = email, email

	one = begins()
	if code, status := opens(one, "https://elsewhere.example.test/catch"); code != "" || status != http.StatusBadRequest {
		t.Fatalf("a login told to come back to another place answered %d; want it refused", status)
	}

	one = begins()
	code, _ = opens(one, back)
	proves(token, action, one, code, its).want(t, "the window's own login", "", http.StatusOK)
	proves(token, action, one, code, its).want(t, "the same login again", gone, http.StatusConflict)
}
