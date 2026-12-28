package outbound

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Outside logins for apps: a person — or, for an app's own, the
// administrator — connects an app to an outside account through the
// provider's own page. The server makes a one-time state and PKCE pair
// bound to them, the app and the provider; the provider sends them back to
// the server, which trades the code at the token address — under the app's
// relay entries and their connection rules — and keeps the tokens encrypted.
// The app never sees a token: the relay fills {{oauth:KEY}} into headers
// bound for the addresses that name the login, renewing an expired token
// first. The client's ID and secret are the app's secrets KEY_CLIENT_ID and
// KEY_CLIENT_SECRET, which the administrator gives.

// StateLife is how long a login started waits for the provider's answer.
const StateLife = 10 * time.Minute

var (
	// AuthorizeParamName is how a provider's own parameter an app sets is named.
	AuthorizeParamName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
	// oauthOwnParams are the parameters Leafen sets itself.
	oauthOwnParams = []string{"response_type", "client_id", "redirect_uri", "state", "code_challenge", "code_challenge_method", "scope"}
)

// Provider is an outside login an app's manifest declares.
type Provider struct {
	Key          string   `json:"key"`
	AuthorizeURL string   `json:"authorizeUrl"`
	TokenURL     string   `json:"tokenUrl"`
	Scopes       []string `json:"scopes,omitempty"`
	// Owner is whose login it is: each person's own (the default) or one for the app.
	Owner string `json:"owner,omitempty"`
	// AuthorizeParams are more of the provider's own parameters, such as
	// Google's access_type=offline for a token that renews.
	AuthorizeParams map[string]string `json:"authorizeParams,omitempty"`
	// Client is a registration with the provider the app carries, for an
	// administrator who gives none (oauth_client.go).
	Client *PublicClient `json:"client,omitempty"`
	// Account is which of a person's accounts of it a login is for, by the name
	// the app gave it, "" for the one it has without a name (accounts_named.go).
	Account string `json:"-"`
}

// ForApp says the login is one for the app, not each person's.
func (provider Provider) ForApp() bool { return provider.Owner == "app" }

// ClientNames names the secrets holding a login's client ID and secret:
// KEY_CLIENT_ID and KEY_CLIENT_SECRET.
func ClientNames(key string) (string, string) {
	base := strings.ToUpper(strings.ReplaceAll(key, "-", "_"))
	return base + "_CLIENT_ID", base + "_CLIENT_SECRET"
}

// CheckProvider says what is wrong with a login as a manifest declares it,
// against the app's relay addresses, in a page plugin's words.
func CheckProvider(provider Provider, relays []string) []string {
	problems := []string{}
	add := func(format string, values ...any) { problems = append(problems, fmt.Sprintf(format, values...)) }
	// An https address with a host, and no user, query or fragment.
	https := func(address string) bool {
		parsed, err := url.Parse(address)
		return err == nil && parsed.Scheme == "https" && parsed.Hostname() != "" && parsed.User == nil &&
			parsed.RawQuery == "" && parsed.Fragment == "" && utf8.RuneCountInString(address) <= 2048
	}
	if !https(provider.AuthorizeURL) {
		add("network.oauth %q authorizeUrl must be an https address with no query or fragment, up to 2048 characters", provider.Key)
	}
	if provider.Owner != "" && provider.Owner != "person" && provider.Owner != "app" {
		add("network.oauth %q owner is person or app", provider.Key)
	}
	if len(provider.AuthorizeParams) > 8 {
		add("network.oauth %q has at most 8 authorizeParams", provider.Key)
	}
	for name, value := range provider.AuthorizeParams {
		if !AuthorizeParamName.MatchString(name) || oneOf(name, oauthOwnParams) || len(value) > 200 || strings.ContainsAny(value, "\r\n") {
			add("network.oauth %q authorizeParams %q is not the app's to set", provider.Key, name)
		}
	}
	covered := false
	for _, relay := range relays {
		if strings.HasPrefix(provider.TokenURL, relay) {
			covered = true
		}
	}
	if provider.Client != nil {
		// Leafen alone asks it: the app needn't name it among what it reaches.
		covered, problems = true, append(problems, checkClient(provider)...)
	}
	if !https(provider.TokenURL) || !covered {
		add("network.oauth %q tokenUrl must be an https address under one of network.relay, with no query or fragment, up to 2048 characters", provider.Key)
	}
	return problems
}

// NewState is a login's one-time state, for the provider to send back, and
// its PKCE verifier, which the server keeps.
func NewState() (state, verifier string) {
	return randomText(32), randomText(48)
}

// StateHash is how a state is kept: never as it is.
func StateHash(state string) string {
	digest := sha256.Sum256([]byte("leafen-app-oauth-state\x00" + state))
	return hex.EncodeToString(digest[:])
}

func randomText(bytes int) string {
	data := make([]byte, bytes)
	_, _ = rand.Read(data)
	return base64.RawURLEncoding.EncodeToString(data)
}

// AuthorizeAddress is the provider's login address for a state.
func AuthorizeAddress(provider Provider, clientID, redirect, state, verifier string) (string, error) {
	authorize, err := url.Parse(provider.AuthorizeURL)
	if err != nil {
		return "", err
	}
	challenge := sha256.Sum256([]byte(verifier))
	query := authorize.Query()
	for name, value := range provider.AuthorizeParams {
		query.Set(name, value)
	}
	query.Set("response_type", "code")
	query.Set("client_id", clientID)
	query.Set("redirect_uri", redirect)
	query.Set("state", state)
	query.Set("code_challenge", base64.RawURLEncoding.EncodeToString(challenge[:]))
	query.Set("code_challenge_method", "S256")
	if len(provider.Scopes) > 0 {
		query.Set("scope", strings.Join(provider.Scopes, " "))
	}
	authorize.RawQuery = query.Encode()
	return authorize.String(), nil
}

// Tokens are what the provider's token address answered.
type Tokens struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    any    `json:"expires_in"`
	Scope        string `json:"scope"`
	// IDToken says who logged in, where the login asked for it (openid).
	IDToken string `json:"id_token"`
}

// Expires is when the access token runs out, zero for one that says it doesn't.
func (tokens Tokens) Expires(now time.Time) time.Time {
	seconds := 0
	switch value := tokens.ExpiresIn.(type) {
	case float64:
		seconds = int(value)
	case string:
		seconds, _ = strconv.Atoi(value)
	}
	if seconds <= 0 {
		return time.Time{}
	}
	return now.Add(time.Duration(seconds) * time.Second)
}

// TokenRefused is a token address's no, with why in OAuth's own word
// ("invalid_grant", a code that is over or was used).
type TokenRefused struct {
	Why string
	err error
}

func (refused *TokenRefused) Error() string { return refused.err.Error() }
func (refused *TokenRefused) Unwrap() error { return refused.err }

var errorWord = regexp.MustCompile(`^[a-z_]{1,40}$`)

// TokenRequest asks a provider's token address — under one of the app's
// relay entries and its connection rules — with the app's client, the form
// a code or a renewal gives.
func TokenRequest(ctx context.Context, entries []Entry, provider Provider, clientID, clientSecret string, form url.Values,
	refusals Errors) (Tokens, error) {
	tokens := Tokens{}
	target, err := url.Parse(provider.TokenURL)
	if err != nil {
		return tokens, fmt.Errorf("%w: the login's token address isn't one", refusals.Denied)
	}
	entry, ok := EntryFor(entries, target)
	if !ok {
		return tokens, fmt.Errorf("%w: the login's token address isn't under the app's relay addresses", refusals.Denied)
	}
	form.Set("client_id", clientID)
	if clientSecret != "" {
		form.Set("client_secret", clientSecret)
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	headers := http.Header{"Content-Type": {"application/x-www-form-urlencoded"}, "Accept": {"application/json"}}
	response, err := send(ctx, entry, "POST", target, headers, []byte(form.Encode()), "", refusals)
	if err != nil {
		return tokens, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return tokens, fmt.Errorf("%w: the provider's answer broke off", refusals.Failed)
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		// Why, by OAuth's own word for it alone: what a service writes beside it is told no one.
		why := struct {
			Error string `json:"error"`
		}{}
		if json.Unmarshal(body, &why) == nil && errorWord.MatchString(why.Error) {
			return tokens, &TokenRefused{Why: why.Error, err: fmt.Errorf("%w: the provider answered %d (%s)", refusals.Failed, response.StatusCode, why.Error)}
		}
		return tokens, fmt.Errorf("%w: the provider answered %d", refusals.Failed, response.StatusCode)
	}
	if json.Unmarshal(body, &tokens) != nil {
		values, parseErr := url.ParseQuery(string(body))
		if parseErr != nil {
			return tokens, fmt.Errorf("%w: the provider's answer isn't readable", refusals.Failed)
		}
		tokens = Tokens{AccessToken: values.Get("access_token"), RefreshToken: values.Get("refresh_token"),
			ExpiresIn: values.Get("expires_in"), Scope: values.Get("scope"), IDToken: values.Get("id_token")}
	}
	if tokens.AccessToken == "" {
		return tokens, fmt.Errorf("%w: the provider sent no token", refusals.Failed)
	}
	return tokens, nil
}
