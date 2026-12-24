package messenger

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Signing in to an app with the messenger's account (OpenID Connect): an app
// asking openid (with email and profile) sends a person to
// openid/connect/authorize — the screens' Allow page —, trades the code at
// openid.connect.token for the person's token and an id_token (a JWT, RS256,
// its key at openid/connect/keys, the issuer's configuration at
// .well-known/openid-configuration), and reads the person with
// openid.connect.userInfo. The claims are the Web API's, under its names.

var openidScopes = []string{"openid", "email", "profile"}

// issuer is this server's messenger as an OpenID issuer.
func (w *web) issuer() string { return w.origin() + strings.TrimSuffix(Prefix, "/") }

// signingKey is the key id_tokens are signed with, made the first time, and
// again where the server's key no longer opens the one kept: apps read the
// public half anew as they meet a key they don't know.
func (w *web) signingKey(ctx context.Context, data *store.Store) (*rsa.PrivateKey, string, error) {
	kid, kept, err := data.OIDCKey(ctx)
	if errors.Is(err, store.ErrNotFound) || errors.Is(err, store.ErrSealed) {
		key, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			return nil, "", err
		}
		raw, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			return nil, "", err
		}
		sealed, err := data.Seal(string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: raw})))
		if err != nil {
			return nil, "", err
		}
		kid = newSecret("", 8)
		if err := data.Write(ctx, func(writer *store.Writer) error { return writer.AddOIDCKey(kid, sealed, w.now()) }); err != nil {
			return nil, "", err
		}
		return key, kid, nil
	}
	if err != nil {
		return nil, "", err
	}
	block, _ := pem.Decode([]byte(kept))
	if block == nil {
		return nil, "", errors.New("messenger: the signing key is unreadable")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, "", err
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, "", errors.New("messenger: the signing key is no RSA key")
	}
	return key, kid, nil
}

// serveOIDCKeys answers the public half of the signing key, as a JWKS.
func (w *web) serveOIDCKeys(response http.ResponseWriter, request *http.Request) {
	data := w.service.Data()
	if data == nil {
		http.Error(response, "service unavailable", http.StatusServiceUnavailable)
		return
	}
	key, kid, err := w.signingKey(request.Context(), data)
	if err != nil {
		http.Error(response, "service unavailable", http.StatusServiceUnavailable)
		return
	}
	public := key.PublicKey
	response.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(response).Encode(map[string]any{"keys": []any{map[string]any{"kty": "RSA", "use": "sig", "alg": "RS256", "kid": kid,
		"n": base64.RawURLEncoding.EncodeToString(public.N.Bytes()), "e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(public.E)).Bytes())}}})
}

// serveOIDCConfig answers the issuer's configuration.
func (w *web) serveOIDCConfig(response http.ResponseWriter, _ *http.Request) {
	issuer := w.issuer()
	response.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(response).Encode(map[string]any{"issuer": issuer, "authorization_endpoint": issuer + "/openid/connect/authorize",
		"token_endpoint": issuer + "/api/openid.connect.token", "userinfo_endpoint": issuer + "/api/openid.connect.userInfo",
		"jwks_uri": issuer + "/openid/connect/keys", "scopes_supported": openidScopes, "response_types_supported": []string{"code"},
		"response_modes_supported": []string{"form_post"}, "grant_types_supported": []string{"authorization_code"},
		"subject_types_supported": []string{"public"}, "id_token_signing_alg_values_supported": []string{"RS256"},
		"claims_supported": []string{"sub", "auth_time", "iss"}, "claims_parameter_supported": false, "request_parameter_supported": false,
		"request_uri_parameter_supported": true, "token_endpoint_auth_methods_supported": []string{"client_secret_post", "client_secret_basic"}})
}

// personClaims are a person as Slack's OpenID claims say them, by the
// scopes given.
func (w *web) personClaims(ctx context.Context, me caller, scopes []string) (map[string]any, error) {
	person, err := me.data.PersonByID(ctx, me.workspace, me.user.ID)
	if err != nil {
		return nil, err
	}
	claims := map[string]any{"sub": person.ID, "https://slack.com/user_id": person.ID, "https://slack.com/team_id": me.workspace.ID,
		"https://slack.com/team_name": me.workspace.Name, "https://slack.com/team_domain": me.workspace.Domain}
	if slices.Contains(scopes, "email") && person.Profile.Email != "" {
		claims["email"], claims["email_verified"] = person.Profile.Email, true
	}
	if slices.Contains(scopes, "profile") {
		name := strings.TrimSpace(person.RealName)
		given, family, _ := strings.Cut(name, " ")
		claims["name"], claims["given_name"], claims["family_name"], claims["locale"] = name, given, family, w.callerLocale(ctx, me)
		if picture := photoURL(person.Profile); picture != "" {
			claims["picture"] = picture
			for _, side := range []string{"24", "32", "48", "72", "192", "512"} {
				claims["https://slack.com/user_image_"+side] = picture
			}
		}
		claims["https://slack.com/team_image_default"] = me.workspace.Icon == ""
	}
	return claims, nil
}

// idToken is a signed JWT of a person's claims for an app.
func (w *web) idToken(ctx context.Context, me caller, client, nonce, access string, scopes []string) (string, error) {
	key, kid, err := w.signingKey(ctx, me.data)
	if err != nil {
		return "", err
	}
	claims, err := w.personClaims(ctx, me, scopes)
	if err != nil {
		return "", err
	}
	now := w.now().Unix()
	sum := sha256.Sum256([]byte(access))
	claims["iss"], claims["aud"], claims["iat"], claims["exp"], claims["auth_time"] = w.issuer(), client, now, now+3600, now
	claims["at_hash"] = base64.RawURLEncoding.EncodeToString(sum[:16])
	if nonce != "" {
		claims["nonce"] = nonce
	}
	head, err := json.Marshal(map[string]any{"alg": "RS256", "kid": kid, "typ": "JWT"})
	if err != nil {
		return "", err
	}
	body, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	signed := base64.RawURLEncoding.EncodeToString(head) + "." + base64.RawURLEncoding.EncodeToString(body)
	digest := sha256.Sum256([]byte(signed))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	return signed + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

// openidToken is openid.connect.token: the code traded for the person's
// token and an id_token (its errors OpenID's).
func (w *web) openidToken(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	data := w.service.Data()
	if data == nil {
		return nil, slackapi.Refuse("service_unavailable")
	}
	client, secret := arg(call, "client_id"), arg(call, "client_secret")
	if call.Request != nil {
		if name, word, ok := call.Request.BasicAuth(); ok {
			client, secret = name, word
		}
	}
	app, err := data.AppByClient(ctx, client)
	if err != nil || secret != "" && !app.ProvedBy(secret) {
		return nil, slackapi.Refuse("invalid_client")
	}
	switch arg(call, "grant_type") {
	case "", "authorization_code":
	case "refresh_token":
		return w.refreshAccess(ctx, call, app, secret, "invalid_client")
	default:
		return nil, slackapi.Refuse("unsupported_grant_type")
	}
	granted := store.Grant{}
	if err := data.Write(ctx, func(writer *store.Writer) error {
		granted, err = writer.TakeGrant(arg(call, "code"), w.now())
		return err
	}); err != nil || granted.App != app.ID || granted.CreatedAt+grantLife < w.now().Unix() || !slices.Contains(granted.UserScopes, "openid") {
		return nil, slackapi.Refuse("invalid_grant")
	}
	if redirect := arg(call, "redirect_uri"); redirect != "" && redirect != granted.Redirect {
		return nil, slackapi.Refuse("bad_redirect_uri")
	}
	if granted.Challenge != "" {
		sum := sha256.Sum256([]byte(arg(call, "code_verifier")))
		if base64.RawURLEncoding.EncodeToString(sum[:]) != granted.Challenge {
			return nil, slackapi.Refuse("invalid_grant")
		}
	} else if secret == "" {
		return nil, slackapi.Refuse("invalid_client")
	}
	manifest := appdoc.Manifest{}
	if err := json.Unmarshal([]byte(app.Manifest), &manifest); err != nil {
		return nil, err
	}
	me, err := w.callerOf(ctx, data, granted.Workspace, granted.User)
	if err != nil {
		return nil, err
	}
	me.itself = false
	_, tokens, err := w.install(ctx, me, app, manifest, grant{user: granted.UserScopes})
	if err != nil {
		return nil, err
	}
	id, err := w.idToken(ctx, me, client, granted.Nonce, tokens["user"], granted.UserScopes)
	if err != nil {
		return nil, err
	}
	result := slackapi.Result{"access_token": tokens["user"], "token_type": "Bearer", "id_token": id}
	if refresh := tokens["user_refresh"]; refresh != "" {
		result["refresh_token"], result["expires_in"] = refresh, int(rotationLife.Seconds())
	}
	return result, nil
}

// openidUserInfo is openid.connect.userInfo: the person a token with
// openid acts for, as the Web API's claims.
func (w *web) openidUserInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	scopes := []string{}
	if call.Token != nil {
		for _, one := range openidScopes {
			if call.Token.Scopes[one] {
				scopes = append(scopes, one)
			}
		}
	}
	claims, err := w.personClaims(ctx, me, scopes)
	if err != nil {
		return nil, err
	}
	return slackapi.Result(claims), nil
}
