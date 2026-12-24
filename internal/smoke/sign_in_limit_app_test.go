package smoke

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/url"
	"testing"
)

// TestSignInLimitKeepsTheAppsCode holds the same promise for the packaged
// app's sign-in through a browser signed in here: past the account's limit
// the app is refused with its code unused, and the same code signs it in
// once its person chooses to end the least recently used sign-in. A code
// tried with another app's verifier is spent all the same, as is one that
// signed its app in.
func TestSignInLimitKeepsTheAppsCode(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the check starts the server program; skipped with -short")
	}
	s := startAccessSite(t, program(t), "LEAFEN_RATE_LIMIT_PROFILE=test")
	administrator := s.claimFirstAdministrator(t, "App Limit Administrator", "")
	person := s.account(t, administrator, "App Limit Person")
	exchange := func(code, verifier string, replace bool) accessAnswer {
		t.Helper()
		return s.call(t, "", http.MethodPost, "/auth/app-sign-in/exchange",
			map[string]any{"code": code, "verifier": verifier, "replaceOldestSession": replace})
	}

	oldest := person.token
	browser := ""
	for signedIn := 1; signedIn < signInLimit; signedIn++ {
		code, verifier := s.registeredApp(t, oldest)
		browser = exchange(code, verifier, false).want(t, "an app below the limit", "", http.StatusCreated).token(t)
	}
	code, verifier := s.registeredApp(t, browser)
	exchange(code, verifier, false).want(t, "an app past the limit", "LEAFEN_AUTH_SESSION_CAPACITY", http.StatusConflict)
	app := exchange(code, verifier, true).want(t, "the same code ending the oldest sign-in", "", http.StatusCreated).token(t)
	s.wantSignedIn(t, app, signInLimit)
	exchange(code, verifier, true).want(t, "a code that signed its app in", "LEAFEN_DEVICE_CODE_INVALID", http.StatusBadRequest)

	code, verifier = s.registeredApp(t, browser)
	_, others := appChallenge(t)
	exchange(code, others, true).want(t, "another app's verifier", "LEAFEN_DEVICE_CODE_INVALID", http.StatusBadRequest)
	exchange(code, verifier, true).want(t, "a code another app tried", "LEAFEN_DEVICE_CODE_INVALID", http.StatusBadRequest)
}

// registeredApp registers an app from a browser signed in with token, as the
// page the app opens there does, and answers the code it sends back and the
// app's verifier.
func (s *accessSite) registeredApp(t *testing.T, token string) (code, verifier string) {
	t.Helper()
	challenge, verifier := appChallenge(t)
	var registered struct {
		ReturnURL string `json:"returnUrl"`
	}
	s.call(t, token, http.MethodPost, "/account/app-sign-in",
		map[string]any{"appReturn": "http://127.0.0.1:9/back", "appChallenge": challenge}).
		want(t, "registering the app", "", http.StatusCreated).into(t, &registered)
	back, err := url.Parse(registered.ReturnURL)
	if err != nil || back.Query().Get("appSignIn") == "" {
		t.Fatalf("the app's return carries no code (%v)", err)
	}
	return back.Query().Get("appSignIn"), verifier
}

// appChallenge is an app's new verifier and the challenge made from it.
func appChallenge(t *testing.T) (challenge, verifier string) {
	t.Helper()
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		t.Fatal(err)
	}
	verifier = base64.RawURLEncoding.EncodeToString(random)
	digest := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(digest[:]), verifier
}
