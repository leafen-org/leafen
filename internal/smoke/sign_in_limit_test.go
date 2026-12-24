package smoke

import (
	"bytes"
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// signInLimit is how many devices one account is signed in on at most.
const signInLimit = 25

// TestSignInLimitLeavesAWayIn holds Leafen to its promise that an account at
// its sign-in limit is never locked out: a sign-in past the limit is refused
// only until its person chooses to end the least recently used sign-in, and
// every way in offers that choice — here a company's single sign-on that its
// people must use, which has no other way in, whose completion code stays
// usable for the choice; and the same sign-on for an account with 2-step
// verification, which hears the limit before its code is asked for and,
// having chosen, is signed in by the code. The account stays at the limit.
func TestSignInLimitLeavesAWayIn(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("the check starts the server program; skipped with -short")
	}
	s := startAccessSite(t, program(t), "LEAFEN_RATE_LIMIT_PROFILE=test")
	administrator := s.claimFirstAdministrator(t, "Limit Administrator", "")
	person := s.account(t, administrator, "Limit Person")
	provider := startSignInProvider(t, person.email)
	login := s.requireCompanySignOn(t, administrator, provider)

	oldest := person.token
	latest := ""
	for signedIn := 1; signedIn < signInLimit; signedIn++ {
		answer, _ := s.companySignOn(t, login, nil)
		latest = answer.want(t, "a sign-on below the limit", "", http.StatusOK).token(t)
	}
	answer, again := s.companySignOn(t, login, nil)
	answer.want(t, "a sign-on past the limit", "LEAFEN_AUTH_SESSION_CAPACITY", http.StatusConflict)
	latest = again(map[string]any{"replaceOldestSession": true}).
		want(t, "the same sign-on ending the oldest sign-in", "", http.StatusOK).token(t)
	s.call(t, oldest, http.MethodGet, "/account/sessions", nil).
		want(t, "the least recently used sign-in", "", http.StatusUnauthorized)
	s.wantSignedIn(t, latest, signInLimit)

	secret := s.turnOnTwoStep(t, latest)
	answer, again = s.companySignOn(t, login, nil)
	answer.want(t, "a sign-on past the limit with 2-step verification", "LEAFEN_AUTH_SESSION_CAPACITY", http.StatusConflict)
	var challenge struct {
		MFARequired bool   `json:"mfaRequired"`
		Ticket      string `json:"ticket"`
	}
	again(map[string]any{"replaceOldestSession": true}).
		want(t, "the same sign-on ending the oldest sign-in", "", http.StatusAccepted).into(t, &challenge)
	if !challenge.MFARequired || challenge.Ticket == "" {
		t.Fatalf("the sign-on with 2-step verification asked for no code: %+v", challenge.MFARequired)
	}
	// The code after the one that turned it on: each code is taken once.
	code := totpCode(t, secret, time.Now().Add(30*time.Second))
	signedIn := s.call(t, "", http.MethodPost, "/auth/mfa/totp", map[string]any{"ticket": challenge.Ticket, "code": code}).
		want(t, "the 2-step code", "", http.StatusOK).token(t)
	s.wantSignedIn(t, signedIn, signInLimit)
}

// token is the sign-in an answer holds.
func (a accessAnswer) token(t *testing.T) string {
	t.Helper()
	var session struct {
		Token string `json:"token"`
	}
	a.into(t, &session)
	if session.Token == "" {
		t.Fatal("the answer holds no sign-in")
	}
	return session.Token
}

// wantSignedIn fails unless the account the token signs in is signed in on
// exactly devices devices, that one among them.
func (s *accessSite) wantSignedIn(t *testing.T, token string, devices int) {
	t.Helper()
	var sessions []struct {
		Current bool `json:"current"`
	}
	s.call(t, token, http.MethodGet, "/account/sessions", nil).want(t, "the account's devices", "", http.StatusOK).into(t, &sessions)
	current := 0
	for _, session := range sessions {
		if session.Current {
			current++
		}
	}
	if len(sessions) != devices || current != 1 {
		t.Fatalf("the account is signed in on %d devices (%d this one), not %d", len(sessions), current, devices)
	}
}

// requireCompanySignOn makes a company sign-on through the provider that
// every member must sign in with, and answers its login's id.
func (s *accessSite) requireCompanySignOn(t *testing.T, administrator accessPerson, provider *signInProvider) string {
	t.Helper()
	var connection struct {
		ID string `json:"id"`
	}
	s.call(t, administrator.token, http.MethodPost, "/admin/sso/connections", map[string]any{"name": "Limit Company"}).
		want(t, "the company's sign-on", "", http.StatusCreated).into(t, &connection)
	var login struct {
		ID          string `json:"id"`
		Enforcement string `json:"enforcement"`
	}
	s.call(t, administrator.token, http.MethodPut, "/admin/sso/connections/"+connection.ID+"/oidc", map[string]any{
		"enabled": true, "name": "Limit Company login", "issuer": provider.server.URL, "clientId": "limit-client",
		"clientSecret": "limit-client-secret", "people": "anyone", "enforcement": "required_for_all_members", "accountCreation": "automatic",
	}).want(t, "the sign-on's OpenID Connect login", "", http.StatusOK).into(t, &login)
	if login.ID == "" || login.Enforcement != "required_for_all_members" {
		t.Fatalf("the sign-on's login is %q, %q", login.ID, login.Enforcement)
	}
	return login.ID
}

// companySignOn signs a new browser in through the company's login, as its
// button does, and exchanges the completion code it comes back with; again
// sends the same code once more from that browser with what body adds.
func (s *accessSite) companySignOn(t *testing.T, login string, body map[string]any) (accessAnswer, func(map[string]any) accessAnswer) {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	browser := &http.Client{Jar: jar, Timeout: requestWait, CheckRedirect: func(next *http.Request, _ []*http.Request) error {
		if next.URL.Path == "/auth/callback" {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	started, err := browser.Get(s.origin + apiPath + "/auth/providers/" + url.PathEscape(login) + "/start")
	if err != nil {
		t.Fatalf("the company login's start: %v", err)
	}
	_ = started.Body.Close()
	back, err := url.Parse(started.Header.Get("Location"))
	if err != nil {
		t.Fatalf("the company login came back to no address: %v", err)
	}
	if back.Path != "/auth/callback" || back.Query().Get("code") == "" {
		t.Fatalf("the company login came back to %q (%d), not with a completion code", back.Path, started.StatusCode)
	}
	code := back.Query().Get("code")
	exchange := func(more map[string]any) accessAnswer {
		t.Helper()
		payload := map[string]any{"code": code}
		for key, value := range more {
			payload[key] = value
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), requestWait)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.origin+apiPath+"/auth/providers/exchange", bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", s.origin)
		response, err := browser.Do(req)
		if err != nil {
			t.Fatalf("the completion code's exchange: %v", err)
		}
		defer response.Body.Close()
		answer, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		return accessAnswer{status: response.StatusCode, code: accessErrorCode(answer), raw: answer}
	}
	return exchange(body), exchange
}

// turnOnTwoStep turns 2-step verification on for the token's account with an
// authenticator app, and answers the app's secret.
func (s *accessSite) turnOnTwoStep(t *testing.T, token string) string {
	t.Helper()
	var enrollment struct {
		FactorID string `json:"factorId"`
		Secret   string `json:"secret"`
	}
	s.call(t, token, http.MethodPost, "/account/mfa/totp/enroll", map[string]any{}).
		want(t, "the authenticator app's setup", "", http.StatusCreated).into(t, &enrollment)
	s.call(t, token, http.MethodPost, "/account/mfa/totp/confirm", map[string]any{
		"factorId": enrollment.FactorID, "code": totpCode(t, enrollment.Secret, time.Now()),
	}).want(t, "the authenticator app's first code", "", http.StatusOK)
	return enrollment.Secret
}

// totpCode is an authenticator app's code for the secret at the moment.
func totpCode(t *testing.T, secret string, at time.Time) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(secret))
	if err != nil {
		t.Fatalf("the authenticator secret: %v", err)
	}
	counter := make([]byte, 8)
	binary.BigEndian.PutUint64(counter, uint64(at.Unix()/30))
	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(counter)
	digest := mac.Sum(nil)
	offset := digest[len(digest)-1] & 0x0f
	value := binary.BigEndian.Uint32(digest[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", value%1_000_000)
}

// signInProvider is an OpenID Connect provider of the test's own that signs
// in one person at once, as a company's provider does for a person already
// signed in to it.
type signInProvider struct {
	server *httptest.Server
	key    *rsa.PrivateKey
	email  string
	// subject is the provider's own name for the person.
	subject string
	mu      sync.Mutex
	asked   map[string]providerAsk
}

// providerAsk is what a sign-in asked for, kept for its code's exchange.
type providerAsk struct{ nonce, client string }

func startSignInProvider(t *testing.T, email string) *signInProvider {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p := &signInProvider{key: key, email: email, subject: "limit-person", asked: map[string]providerAsk{}}
	routes := http.NewServeMux()
	routes.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		issuer := p.server.URL
		writeProviderJSON(w, map[string]any{
			"issuer": issuer, "authorization_endpoint": issuer + "/authorize", "token_endpoint": issuer + "/token",
			"userinfo_endpoint": issuer + "/userinfo", "jwks_uri": issuer + "/jwks", "response_types_supported": []string{"code"},
			"subject_types_supported": []string{"public"}, "id_token_signing_alg_values_supported": []string{"RS256"},
			"scopes_supported": []string{"openid", "email", "profile"}, "code_challenge_methods_supported": []string{"S256"},
			"token_endpoint_auth_methods_supported": []string{"client_secret_post", "client_secret_basic"},
		})
	})
	routes.HandleFunc("/jwks", func(w http.ResponseWriter, _ *http.Request) {
		writeProviderJSON(w, map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "kid": "limit-key", "use": "sig", "alg": "RS256",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	})
	routes.HandleFunc("/authorize", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		back, err := url.Parse(query.Get("redirect_uri"))
		if err != nil {
			http.Error(w, "redirect_uri", http.StatusBadRequest)
			return
		}
		random := make([]byte, 16)
		_, _ = rand.Read(random)
		code := hex.EncodeToString(random)
		p.mu.Lock()
		p.asked[code] = providerAsk{nonce: query.Get("nonce"), client: query.Get("client_id")}
		p.mu.Unlock()
		values := back.Query()
		values.Set("code", code)
		if state := query.Get("state"); state != "" {
			values.Set("state", state)
		}
		back.RawQuery = values.Encode()
		http.Redirect(w, r, back.String(), http.StatusFound)
	})
	routes.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "form", http.StatusBadRequest)
			return
		}
		p.mu.Lock()
		ask, found := p.asked[r.PostForm.Get("code")]
		delete(p.asked, r.PostForm.Get("code"))
		p.mu.Unlock()
		if !found {
			w.WriteHeader(http.StatusBadRequest)
			writeProviderJSON(w, map[string]string{"error": "invalid_grant"})
			return
		}
		now := time.Now().Unix()
		claims := map[string]any{"iss": p.server.URL, "sub": p.subject, "aud": ask.client, "iat": now, "exp": now + 600,
			"email": p.email, "email_verified": true, "name": "Limit Person"}
		if ask.nonce != "" {
			claims["nonce"] = ask.nonce
		}
		writeProviderJSON(w, map[string]any{"access_token": "limit-access", "token_type": "Bearer", "expires_in": 600,
			"id_token": p.sign(t, claims)})
	})
	routes.HandleFunc("/userinfo", func(w http.ResponseWriter, _ *http.Request) {
		writeProviderJSON(w, map[string]any{"sub": p.subject, "email": p.email, "email_verified": true, "name": "Limit Person"})
	})
	p.server = httptest.NewServer(routes)
	t.Cleanup(p.server.Close)
	return p
}

// sign is an ID token holding claims, signed with the provider's key.
func (p *signInProvider) sign(t *testing.T, claims map[string]any) string {
	part := func(value any) string {
		raw, err := json.Marshal(value)
		if err != nil {
			t.Error(err)
		}
		return base64.RawURLEncoding.EncodeToString(raw)
	}
	signed := part(map[string]string{"alg": "RS256", "typ": "JWT", "kid": "limit-key"}) + "." + part(claims)
	digest := sha256.Sum256([]byte(signed))
	signature, err := rsa.SignPKCS1v15(rand.Reader, p.key, crypto.SHA256, digest[:])
	if err != nil {
		t.Error(err)
	}
	return signed + "." + base64.RawURLEncoding.EncodeToString(signature)
}

func writeProviderJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}
