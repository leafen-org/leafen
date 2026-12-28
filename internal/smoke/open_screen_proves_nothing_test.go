package smoke

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

// TestOpenScreenProvesNothing holds Leafen to what it says of confirming
// it's you: whoever only sits at a signed-in browser can't. 2-step
// verification turned on there asks nothing, so its code confirms no one
// until the person has logged in again; and an app or a device added from
// that browser proves no more than the login it came from — neither to
// confirm by the code, nor as a login just made that opens the admin console
// unasked.
func TestOpenScreenProvesNothing(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the check starts the server program; skipped with -short")
	}
	s := startAccessSite(t, program(t), "LEAFEN_RATE_LIMIT_PROFILE=test")
	administrator := s.claimFirstAdministrator(t, "Console Administrator", "")
	s.turnOnService(t, administrator, "drive")
	person := s.account(t, administrator, "Open Screen")
	const password = "synthetic open screen"
	for _, token := range []string{person.token, administrator.token} {
		s.call(t, token, http.MethodPost, "/account/password", map[string]any{"newPassword": password, "newPasswordConfirm": password}).
			want(t, "a first password", "", http.StatusNoContent)
	}

	login := map[string]any{"email": person.email, "password": password, "requestId": accessRequestID("open-screen")}
	open := s.call(t, "", http.MethodPost, "/auth/login", login).want(t, "the password's login", "", http.StatusOK).token(t)
	secret := s.turnOnTwoStep(t, open)
	at := roomInCode()
	confirm := func(token string, from time.Duration) accessAnswer {
		return s.call(t, token, http.MethodPost, "/account/reauth",
			map[string]any{"action": "smoke.open.screen", "code": totpCode(t, secret, at.Add(from))})
	}
	const missing = "LEAFEN_REAUTH_WAY_MISSING"
	confirm(open, 0).want(t, "the code turned on at the open screen", missing, http.StatusConflict)
	confirm(s.appFrom(t, open), 0).want(t, "the same from an app added there", missing, http.StatusConflict)
	s.call(t, open, http.MethodPost, "/account/reauth", map[string]any{"action": "smoke.open.screen", "password": password}).
		want(t, "the password in its place", "", http.StatusOK)

	// The person logs in again with it: from there, and from an app added there, the code is theirs.
	login["requestId"] = accessRequestID("open-screen-again")
	var asked struct {
		Ticket string `json:"ticket"`
	}
	s.call(t, "", http.MethodPost, "/auth/login", login).want(t, "the login that asks for the code", "", http.StatusAccepted).into(t, &asked)
	again := s.call(t, "", http.MethodPost, "/auth/mfa/totp", map[string]any{"ticket": asked.Ticket, "code": totpCode(t, secret, at.Add(-30*time.Second))}).
		want(t, "the login's code", "", http.StatusOK).token(t)
	confirm(again, 0).want(t, "the code after a login with it", "", http.StatusOK)
	confirm(s.appFrom(t, again), 30*time.Second).want(t, "the code from an app added there", "", http.StatusOK)

	console := func(token string) int {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, s.origin+"/drive/admin/leafen/v1/console", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		response, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		return response.StatusCode
	}
	if status := console(s.appFrom(t, administrator.token)); status != http.StatusOK {
		t.Fatalf("the admin console, on an app added from the login that just set the server up, answers %d", status)
	}
	s.signedInHoursAgo(t, administrator.id, 2)
	if status := console(s.appFrom(t, administrator.token)); status != http.StatusForbidden {
		t.Fatalf("the admin console, on an app just added from a login two hours old, answers %d, not that it asks first", status)
	}
}

// TestLateCodeStandsForNoPasskeyElsewhere holds Leafen to the same of an
// account whose only way to confirm is a passkey made at another address of
// the server: a code turned on at the open screen doesn't stand in for it.
// Its person isn't left with nothing: a password they set confirms them.
func TestLateCodeStandsForNoPasskeyElsewhere(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the check starts the server program; skipped with -short")
	}
	s := startAccessSite(t, program(t), "LEAFEN_RATE_LIMIT_PROFILE=test")
	person := s.account(t, s.claimFirstAdministrator(t, "Address Administrator", ""), "Moved Address")
	s.passkeyElsewhere(t, person.id)
	secret := s.turnOnTwoStep(t, person.token)
	confirm := func(given string, value string) accessAnswer {
		return s.call(t, person.token, http.MethodPost, "/account/reauth", map[string]any{"action": "smoke.moved.address", given: value})
	}
	confirm("code", totpCode(t, secret, roomInCode())).want(t, "the code turned on at the open screen", "LEAFEN_REAUTH_WAY_MISSING", http.StatusConflict)
	const password = "synthetic moved address"
	s.call(t, person.token, http.MethodPost, "/account/password", map[string]any{"newPassword": password, "newPasswordConfirm": password}).
		want(t, "a first password", "", http.StatusNoContent)
	confirm("password", password).want(t, "the password set there", "", http.StatusOK)
}

// passkeyElsewhere gives an account a passkey made at another address,
// written where the server keeps them: a test has no authenticator there.
func (s *accessSite) passkeyElsewhere(t *testing.T, account string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(s.dir, "data.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	id := []byte("passkey-made-elsewhere")
	credential, err := json.Marshal(map[string]any{"id": id, "publicKey": []byte("synthetic public key"), "attestationType": "none"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), `INSERT INTO leafen_passkeys (id, user_id, rp_id, credential_json, created_at)
		VALUES (?, ?, 'elsewhere.example.test', ?, ?)`,
		base64.RawURLEncoding.EncodeToString(id), account, string(credential), time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
}

// appFrom adds an app from a signed-in browser, as the page the app opens
// there does, and answers the app's own sign-in.
func (s *accessSite) appFrom(t *testing.T, browser string) string {
	t.Helper()
	code, verifier := s.registeredApp(t, browser)
	return s.call(t, "", http.MethodPost, "/auth/app-sign-in/exchange", map[string]any{"code": code, "verifier": verifier}).
		want(t, "the app's sign-in", "", http.StatusCreated).token(t)
}

// signedInHoursAgo has an account's sign-ins be made that many hours earlier,
// written where the server keeps them: a test can't wait for them.
func (s *accessSite) signedInHoursAgo(t *testing.T, account string, hours int) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(s.dir, "data.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	earlier := (time.Duration(hours) * time.Hour).Milliseconds()
	if _, err := db.ExecContext(t.Context(), `UPDATE leafen_auth_sessions SET created_at = created_at - ?1,
		proved_at = CASE WHEN proved_at > 0 THEN proved_at - ?1 ELSE proved_at END WHERE owner_id = ?2`, earlier, account); err != nil {
		t.Fatal(err)
	}
}

// roomInCode is now, once an authenticator's code has a while left to last,
// so that the codes before and after it are taken as well.
func roomInCode() time.Time {
	now := time.Now()
	if left := 30 - now.Unix()%30; left < 15 {
		time.Sleep(time.Duration(left) * time.Second)
	}
	return time.Now()
}
