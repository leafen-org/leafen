package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/auth"
	"golang.org/x/oauth2"
)

type authProviderPlatformAdapter struct {
	config   authProviderConfig
	provider auth.Provider
	// ctx and client are how the provider is asked, with its key set at
	// jwksURL (auth_provider_keys.go).
	ctx     context.Context
	client  *http.Client
	jwksURL string
	cancel  context.CancelFunc
}

func newAuthProviderPlatformAdapter(
	ctx context.Context,
	config authProviderConfig,
	metadata authProviderDiscovery,
	redirectURI string,
) (*authProviderPlatformAdapter, error) {
	if len(metadata.TokenEndpointAuthMethods) > 0 &&
		!containsString(metadata.TokenEndpointAuthMethods, "client_secret_basic") &&
		!containsString(metadata.TokenEndpointAuthMethods, "client_secret_post") {
		return nil, errors.New(errorCodeAuthProviderResponseInvalid)
	}
	pkce := true
	client := authProviderClient(config.OnNetwork)
	providerContext, cancel := context.WithTimeout(ctx, authProviderWait)
	provider, err := (core.OAuth2ProviderConfig{
		Name:         auth.NameOIDC,
		ClientId:     config.ClientID,
		ClientSecret: config.ClientSecret,
		AuthURL:      metadata.AuthorizationEndpoint,
		TokenURL:     metadata.TokenEndpoint,
		DisplayName:  config.Name,
		PKCE:         &pkce,
		// The ID token's signature is checked by fetchAuthUser, with keys
		// read as the provider's other answers are, not by the library.
		Extra: map[string]any{
			"issuers": []string{config.Issuer},
		},
	}).InitProvider()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("%s: %w", errorCodeAuthProviderResponseInvalid, err)
	}
	provider.SetContext(context.WithValue(providerContext, oauth2.HTTPClient, client))
	provider.SetRedirectURL(redirectURI)
	provider.SetScopes(config.Scopes)
	return &authProviderPlatformAdapter{
		config: config, provider: provider, ctx: providerContext, client: client, jwksURL: metadata.JWKSURI, cancel: cancel,
	}, nil
}

func (adapter *authProviderPlatformAdapter) close() {
	adapter.cancel()
}

// authorizationURL is the provider's login address for a request; again has
// it ask the person to log in rather than answer from a login it holds.
func (adapter *authProviderPlatformAdapter) authorizationURL(state, nonce, verifier string, again bool) (string, error) {
	options := []oauth2.AuthCodeOption{oauth2.S256ChallengeOption(verifier), oauth2.SetAuthURLParam("nonce", nonce)}
	if again {
		// max_age also has the provider say when the login was made. Google
		// refuses a prompt it doesn't list, "login" among them.
		prompt := "login"
		if adapter.config.Issuer == googleOIDCIssuer {
			prompt = "select_account"
		}
		options = append(options, oauth2.SetAuthURLParam("max_age", "0"), oauth2.SetAuthURLParam("prompt", prompt))
	}
	raw := adapter.provider.BuildAuthURL(state, options...)
	parsed, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("%s: %w", errorCodeAuthProviderResponseInvalid, err)
	}
	if !validOIDCEndpoint(raw) {
		return "", errors.New(errorCodeAuthProviderResponseInvalid)
	}
	query := parsed.Query()
	if query.Get("state") != state || query.Get("nonce") != nonce ||
		query.Get("code_challenge") == "" || query.Get("code_challenge_method") != "S256" {
		return "", errors.New(errorCodeAuthProviderResponseInvalid)
	}
	return raw, nil
}

func (adapter *authProviderPlatformAdapter) fetchToken(code, verifier string) (*oauth2.Token, error) {
	token, err := adapter.provider.FetchToken(code, oauth2.VerifierOption(verifier))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", errorCodeAuthProviderResponseInvalid, err)
	}
	if token == nil {
		return nil, errors.New(errorCodeAuthProviderResponseInvalid)
	}
	idToken, ok := token.Extra("id_token").(string)
	if !ok || strings.TrimSpace(idToken) == "" {
		return nil, errors.New(errorCodeAuthProviderResponseInvalid)
	}
	return token, nil
}

func (adapter *authProviderPlatformAdapter) validateProfile(
	token *oauth2.Token,
	nonceHash string,
) (authProviderClaims, error) {
	user, err := adapter.fetchAuthUser(token)
	if err != nil {
		return authProviderClaims{}, fmt.Errorf("%s: %w", errorCodeAuthProviderClaimsInvalid, err)
	}
	if user == nil {
		return authProviderClaims{}, errors.New(errorCodeAuthProviderClaimsInvalid)
	}
	issuer, _ := user.RawUser["iss"].(string)
	nonce, _ := user.RawUser["nonce"].(string)
	// A connection's login may name its person by the subject alone, with no
	// email or one its provider didn't verify (sso_oidc_people.go); a Google
	// login always proves one.
	said, _ := user.RawUser["email"].(string)
	email, emailOK := normalizeEmailIdentity(said)
	verified, denied := emailVerifiedClaim(user.RawUser["email_verified"])
	emailOK = emailOK && verified || adapter.config.Connection != nil && (emailOK || said == "")
	name := provenAccountName(user.Name, email)
	objectID, _ := user.RawUser["oid"].(string)
	if issuer != adapter.config.Issuer || user.Id == "" || len(user.Id) > 512 ||
		!emailOK || name == "" && email != "" || len(name) > maxAuthNameLength ||
		!authProviderNumericClaimPresent(user.RawUser, "iat") ||
		!authProviderNumericClaimPresent(user.RawUser, "exp") ||
		hashAuthProviderToken(nonce) != nonceHash {
		return authProviderClaims{}, errors.New(errorCodeAuthProviderClaimsInvalid)
	}
	return authProviderClaims{
		Issuer: issuer, Subject: user.Id, Email: email, EmailVerified: verified, EmailDenied: denied, Name: name,
		ObjectID: objectID, Raw: user.RawUser,
		SecondFactor: oidcAMRAssertsMFA(user.RawUser["amr"]),
	}, nil
}

// fetchAuthUser is the person a token signed by the provider names, its
// signature checked first.
func (adapter *authProviderPlatformAdapter) fetchAuthUser(token *oauth2.Token) (*auth.AuthUser, error) {
	idToken, _ := token.Extra("id_token").(string)
	if err := adapter.verifySignature(idToken); err != nil {
		return nil, fmt.Errorf("id_token validation failed: %w", err)
	}
	return adapter.provider.FetchAuthUser(token)
}

func authProviderNumericClaimPresent(claims map[string]any, key string) bool {
	switch value := claims[key].(type) {
	case float64:
		return value > 0
	case float32:
		return value > 0
	case int:
		return value > 0
	case int64:
		return value > 0
	case int32:
		return value > 0
	default:
		return false
	}
}
