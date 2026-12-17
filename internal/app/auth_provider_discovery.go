package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const googleOIDCIssuer = "https://accounts.google.com"

type authProviderConfig struct {
	ID   string
	Name string
	// Issuer is what the provider names itself, character for character: its
	// discovery, its answer to a sign-in and its ID tokens are held to it,
	// and a person's link is made from it.
	Issuer           string
	ClientID         string
	ClientSecret     string
	Scopes           []string
	SettingsRevision int
}

type authProviderDiscovery struct {
	Issuer                        string   `json:"issuer"`
	AuthorizationEndpoint         string   `json:"authorization_endpoint"`
	TokenEndpoint                 string   `json:"token_endpoint"`
	JWKSURI                       string   `json:"jwks_uri"`
	ResponseTypesSupported        []string `json:"response_types_supported"`
	IDTokenSigningAlgorithms      []string `json:"id_token_signing_alg_values_supported"`
	TokenEndpointAuthMethods      []string `json:"token_endpoint_auth_methods_supported"`
	CodeChallengeMethodsSupported []string `json:"code_challenge_methods_supported"`
}

var authProviderHTTPClient = &http.Client{
	Timeout: 10 * time.Second,
	CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

var (
	errAuthProviderNotFound    = errors.New(errorCodeAuthProviderNotFound)
	errAuthProviderUnavailable = errors.New(errorCodeAuthProviderUnavailable)
)

func listConfiguredAuthProviders(event *core.RequestEvent) error {
	settings, err := loadAdministratorSettings(event.App)
	if err != nil {
		return apiErrorFrom(event, http.StatusServiceUnavailable, errorCodeAuthProviderUnavailable, "Couldn't load the login provider settings.", err)
	}
	providers := make([]authProviderSummary, 0, 2)
	if settings.GoogleEnabled && settings.GoogleClientID != "" && settings.GoogleSecretCipher != "" {
		providers = append(providers, authProviderSummary{ID: authProviderGoogle, Name: "Google"})
	}
	if settings.OIDCEnabled && settings.OIDCClientID != "" && settings.OIDCSecretCipher != "" {
		providers = append(providers, authProviderSummary{ID: authProviderOIDC, Name: settings.OIDCName})
	}
	return event.JSON(http.StatusOK, authProviderListResponse{Providers: providers})
}

func loadAuthProviderConfig(app core.App, provider string) (authProviderConfig, error) {
	settings, err := loadAdministratorSettings(app)
	if err != nil {
		return authProviderConfig{}, err
	}
	config := authProviderConfig{ID: provider, SettingsRevision: settings.Revision}
	switch provider {
	case authProviderGoogle:
		if !settings.GoogleEnabled || settings.GoogleClientID == "" || settings.GoogleSecretCipher == "" {
			return authProviderConfig{}, errAuthProviderNotFound
		}
		config.Name = "Google"
		config.Issuer = googleOIDCIssuer
		if testIssuer := strings.TrimSpace(os.Getenv("LEAFEN_TEST_GOOGLE_OIDC_ISSUER")); testIssuer != "" {
			if !isLoopbackIssuer(testIssuer) {
				return authProviderConfig{}, errAuthProviderUnavailable
			}
			config.Issuer = testIssuer
		}
		config.ClientID = settings.GoogleClientID
		config.ClientSecret, err = decryptAdministratorSetting(app, settings.GoogleSecretCipher)
		config.Scopes = []string{"openid", "email", "profile"}
	case authProviderOIDC:
		if !settings.OIDCEnabled || settings.OIDCClientID == "" || settings.OIDCSecretCipher == "" {
			return authProviderConfig{}, errAuthProviderNotFound
		}
		config.Name = settings.OIDCName
		config.Issuer = settings.OIDCIssuer
		config.ClientID = settings.OIDCClientID
		config.ClientSecret, err = decryptAdministratorSetting(app, settings.OIDCSecretCipher)
		config.Scopes = strings.Fields(settings.OIDCScopes)
	default:
		return authProviderConfig{}, errAuthProviderNotFound
	}
	if err != nil || config.ClientSecret == "" || !validOIDCIssuer(config.Issuer) {
		return authProviderConfig{}, failedBecause(errAuthProviderUnavailable, err)
	}
	return config, nil
}

// discoverAuthProvider reads the provider's settings for a sign-in, published
// under exactly the issuer it is saved with.
func discoverAuthProvider(ctx context.Context, config authProviderConfig) (authProviderDiscovery, error) {
	metadata, err := readAuthProviderDiscovery(ctx, config.Issuer)
	if err != nil {
		return authProviderDiscovery{}, err
	}
	if metadata.Issuer != config.Issuer {
		return authProviderDiscovery{}, errors.New(errorCodeAuthProviderResponseInvalid)
	}
	return metadata, nil
}

const (
	// oidcIssuerWait is how long a new issuer's settings are waited for, and
	// oidcIssuerAgainWait those of the one saved already, which the save of
	// the other settings doesn't wait on longer.
	oidcIssuerWait      = 10 * time.Second
	oidcIssuerAgainWait = 3 * time.Second
)

// oidcIssuerToSave is the issuer a save of the server's settings keeps. A
// new one, or one turned on, is the provider's own spelling of it
// (publishedOIDCIssuer), or the save is refused. One already on is asked
// again, as a provider that starts or stops ending its issuer in "/" lets
// no one log in until the saved one follows; with no answer, or any other
// difference, it stays as it was and the rest is saved.
func oidcIssuerToSave(ctx context.Context, current storedAdministratorSettings, oidc administratorOIDCSettingsInput) (string, error) {
	if !oidc.Enabled {
		return oidc.Issuer, nil
	}
	again, wait := current.OIDCEnabled && current.OIDCIssuer == oidc.Issuer, oidcIssuerWait
	if again {
		wait = oidcIssuerAgainWait
	}
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	issuer, err := publishedOIDCIssuer(ctx, oidc.Issuer)
	if err != nil && again {
		return oidc.Issuer, nil
	}
	return issuer, err
}

// publishedOIDCIssuer is the issuer to save for the address an administrator
// typed: the one the provider publishes there. Some providers' issuers end in
// "/" and others' don't, and both are read from the same discovery address, so
// a typed one that differs by that one "/" alone is saved as the provider
// writes it, and every sign-in is then held to it exactly. Any other
// difference is another issuer, and is refused.
func publishedOIDCIssuer(ctx context.Context, typed string) (string, error) {
	metadata, err := readAuthProviderDiscovery(ctx, typed)
	if err != nil {
		return "", err
	}
	if metadata.Issuer != typed && metadata.Issuer != typed+"/" && metadata.Issuer+"/" != typed {
		return "", errors.New(errorCodeAuthProviderResponseInvalid)
	}
	return metadata.Issuer, nil
}

// readAuthProviderDiscovery reads the settings published at an issuer's
// discovery address, which leaves out the issuer's closing "/", and checks
// that a sign-in can use them. Its callers check the issuer they name.
func readAuthProviderDiscovery(ctx context.Context, issuer string) (authProviderDiscovery, error) {
	discoveryURL := strings.TrimRight(issuer, "/") + "/.well-known/openid-configuration"
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, discoveryURL, nil)
	if err != nil {
		return authProviderDiscovery{}, err
	}
	request.Header.Set("Accept", "application/json")
	response, err := authProviderHTTPClient.Do(request)
	if err != nil {
		return authProviderDiscovery{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return authProviderDiscovery{}, errors.New(errorCodeAuthProviderUnavailable)
	}
	var metadata authProviderDiscovery
	decoder := json.NewDecoder(io.LimitReader(response.Body, maxAuthProviderResponseBytes+1))
	if err := decoder.Decode(&metadata); err != nil {
		return authProviderDiscovery{}, err
	}
	if !validOIDCEndpoint(metadata.AuthorizationEndpoint) ||
		!validOIDCEndpoint(metadata.TokenEndpoint) || !validOIDCEndpoint(metadata.JWKSURI) ||
		!containsString(metadata.ResponseTypesSupported, "code") ||
		!containsString(metadata.IDTokenSigningAlgorithms, "RS256") ||
		!containsString(metadata.CodeChallengeMethodsSupported, "S256") {
		return authProviderDiscovery{}, errors.New(errorCodeAuthProviderResponseInvalid)
	}
	return metadata, nil
}

func validOIDCIssuer(raw string) bool {
	parsed, err := url.Parse(raw)
	return err == nil && parsed.Host != "" && parsed.User == nil && parsed.RawQuery == "" &&
		parsed.Fragment == "" && (parsed.Scheme == "https" || isLoopbackURL(parsed))
}

func validOIDCEndpoint(raw string) bool {
	parsed, err := url.Parse(raw)
	return err == nil && parsed.Host != "" && parsed.User == nil && parsed.Fragment == "" &&
		(parsed.Scheme == "https" || isLoopbackURL(parsed))
}

func isLoopbackIssuer(raw string) bool {
	parsed, err := url.Parse(strings.TrimRight(raw, "/"))
	return err == nil && parsed.RawQuery == "" && parsed.Fragment == "" && isLoopbackURL(parsed)
}

func isLoopbackURL(parsed *url.URL) bool {
	if parsed.Scheme != "http" || parsed.User != nil {
		return false
	}
	host := parsed.Hostname()
	return strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()
}

func containsString(values []string, expected string) bool {
	for _, value := range values {
		if value == expected {
			return true
		}
	}
	return false
}
