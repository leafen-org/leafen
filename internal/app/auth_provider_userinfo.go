package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"golang.org/x/oauth2"
)

// What a connection's provider says of a person at its userinfo endpoint. A
// provider may leave a person's email, name and groups out of the ID token
// and give them there alone, as OpenID Connect lets it: Authelia does unless
// told otherwise, and authentik and Keycloak have a switch for it. A login
// whose ID token misses something it needs — the email, or the groups claim
// where the connection fills its groups from logins — asks once, with the
// access token that came with it. One whose ID token has them asks nothing.
//
// The answer speaks for the login only when it names the same subject as the
// ID token, whose word stands wherever both say something. It is asked
// before the login's own writes, for a bounded time and size, and one that
// can't be had leaves the login with what the ID token said: a person known
// by their subject still logs in, and why it couldn't be had is told on a
// trial of the login, among the connection's problems and in the server log.

const (
	// authProviderUserinfoWait is how long the answer is waited for: it comes
	// between a person and their login.
	authProviderUserinfoWait = 5 * time.Second
	authProviderUserinfoBody = 256 << 10
)

// authProviderUserinfoFailure is why a provider's userinfo couldn't be used:
// its code, with a detail of no one's data such as the answer's status, and
// the cause for the log.
type authProviderUserinfoFailure struct {
	code   string
	detail string
	cause  error
}

func (failure *authProviderUserinfoFailure) Error() string {
	return strings.TrimSpace(failure.code+" "+failure.detail) + ": " + failure.cause.Error()
}

func (failure *authProviderUserinfoFailure) Unwrap() error { return failure.cause }

// userinfoMissing says whether a login needs something the ID token doesn't
// say: the person's email, or the groups its connection takes. A token that
// says the groups were too many to carry has answered already.
func userinfoMissing(app core.App, connection storedOIDCProvider, claims authProviderClaims) (bool, error) {
	if claims.Email == "" {
		return true, nil
	}
	settings, err := readSSOGroupsClaimSettings(app, connection.ConnectionID)
	if err != nil || !settings.inUse() {
		return false, err
	}
	said := settings.read(claims.Raw)
	return len(said.Problems) > 0 && said.Problems[0].Code == ssoProblemClaimMissing, nil
}

// withUserinfo is the ID token's claims, with those the provider gives at its
// userinfo endpoint where the login needs them and can have them.
func (adapter *authProviderPlatformAdapter) withUserinfo(ctx context.Context, app core.App, endpoint string, token *oauth2.Token, claims authProviderClaims) authProviderClaims {
	if adapter.config.Connection == nil || endpoint == "" {
		return claims
	}
	needed, err := userinfoMissing(app, *adapter.config.Connection, claims)
	if err != nil {
		app.Logger().Warn("leafen: whether a login needs its provider's userinfo wasn't read", "provider", adapter.config.ID, "error", err)
		return claims
	}
	if !needed {
		return claims
	}
	said, failure := adapter.fetchUserinfo(ctx, endpoint, token, claims.Subject)
	if failure != nil {
		app.Logger().Warn("leafen: a login's userinfo wasn't read; it goes on with its ID token", "provider", adapter.config.ID, "error", failure)
		claims.Userinfo = failure
		return claims
	}
	return claims.joinUserinfo(said)
}

// fetchUserinfo asks the provider's userinfo endpoint once, with the login's
// access token, for the person the ID token names.
func (adapter *authProviderPlatformAdapter) fetchUserinfo(ctx context.Context, endpoint string, token *oauth2.Token, subject string) (map[string]any, *authProviderUserinfoFailure) {
	failed := func(code, detail string, cause error) *authProviderUserinfoFailure {
		return &authProviderUserinfoFailure{code: code, detail: detail, cause: cause}
	}
	if !oidcProviderReaches(endpoint, adapter.config.OnNetwork) || token.AccessToken == "" {
		return nil, failed(ssoProblemUserinfoUnreadable, "", errors.New(errorCodeAuthProviderResponseInvalid))
	}
	ctx, cancel := context.WithTimeout(ctx, authProviderUserinfoWait)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, failed(ssoProblemUserinfoUnreadable, "", err)
	}
	request.Header.Set("Accept", "application/json, application/jwt")
	request.Header.Set("Authorization", "Bearer "+token.AccessToken)
	response, err := adapter.client.Do(request)
	if err != nil {
		return nil, failed(ssoProblemUserinfoUnanswered, unansweredDetail(err), err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, failed(ssoProblemUserinfoUnanswered, fmt.Sprintf("HTTP %d", response.StatusCode), errors.New(errorCodeAuthProviderUnavailable))
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, authProviderUserinfoBody+1))
	if err != nil {
		return nil, failed(ssoProblemUserinfoUnanswered, unansweredDetail(err), err)
	}
	if len(body) > authProviderUserinfoBody {
		return nil, failed(ssoProblemUserinfoUnreadable, "", errors.New(errorCodeAuthProviderResponseInvalid))
	}
	said, err := adapter.readUserinfo(response.Header.Get("Content-Type"), body)
	if err != nil {
		return nil, failed(ssoProblemUserinfoUnreadable, "", err)
	}
	// The one check that ties the answer to the login (OpenID Connect Core
	// 5.3.2): anything else may be another person's.
	if who, _ := said["sub"].(string); who == "" || who != subject {
		return nil, failed(ssoProblemUserinfoOther, "", errors.New(errorCodeAuthProviderClaimsInvalid))
	}
	return said, nil
}

// unansweredDetail tells a wait that ran out from a connection that failed.
func unansweredDetail(err error) string {
	if timeout := net.Error(nil); errors.Is(err, context.DeadlineExceeded) || errors.As(err, &timeout) && timeout.Timeout() {
		return "timeout"
	}
	return "connection failed"
}

// readUserinfo reads the endpoint's answer: JSON, or where the provider signs
// it a token, which is held to the same keys, issuer, audience and times as
// an ID token.
func (adapter *authProviderPlatformAdapter) readUserinfo(contentType string, body []byte) (map[string]any, error) {
	if media, _, err := mime.ParseMediaType(contentType); err == nil && media == "application/jwt" {
		signed := (&oauth2.Token{}).WithExtra(map[string]any{"id_token": strings.TrimSpace(string(body))})
		user, err := adapter.fetchAuthUser(signed)
		if err != nil {
			return nil, err
		}
		return user.RawUser, nil
	}
	said := map[string]any{}
	if err := json.Unmarshal(body, &said); err != nil {
		return nil, err
	}
	return said, nil
}

// joinUserinfo adds what userinfo says to what the ID token said, which
// stands where both say something. The email comes with its own
// email_verified, whichever of the two gives it, so one's word of an address
// is never taken for the other's. What says how the person signed in (amr,
// acr, auth_time) and whom a token is for is the ID token's alone.
func (claims authProviderClaims) joinUserinfo(said map[string]any) authProviderClaims {
	raw := make(map[string]any, len(claims.Raw)+len(said))
	for name, value := range said {
		switch name {
		case "iss", "sub", "aud", "azp", "exp", "nbf", "iat", "jti", "sid", "nonce", "amr", "acr", "auth_time", "at_hash", "c_hash", "s_hash":
		default:
			raw[name] = value
		}
	}
	given, _ := said["email"].(string)
	email, ok := normalizeEmailIdentity(given)
	if claims.Email == "" && ok {
		claims.Email = email
		claims.EmailVerified, claims.EmailDenied = emailVerifiedClaim(said["email_verified"])
		delete(claims.Raw, "email_verified")
	} else if !ok || email != claims.Email {
		delete(raw, "email")
		delete(raw, "email_verified")
	} else if _, told := claims.Raw["email_verified"]; !told {
		claims.EmailVerified, claims.EmailDenied = emailVerifiedClaim(said["email_verified"])
	}
	for name, value := range claims.Raw {
		raw[name] = value
	}
	name, _ := raw["name"].(string)
	if claims.Email != "" {
		name = provenAccountName(name, claims.Email)
	}
	if len(name) > maxAuthNameLength {
		name = provenAccountName("", claims.Email)
	}
	claims.Name = name
	if claims.ObjectID == "" {
		claims.ObjectID, _ = said["oid"].(string)
	}
	claims.Raw = raw
	return claims
}
