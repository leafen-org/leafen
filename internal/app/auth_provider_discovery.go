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
	// Connection is the SSO connection's login this is, nil for the
	// server's Google login.
	Connection *storedOIDCProvider
	// OnNetwork is whether the provider is reached on the server's own
	// computer and network too, not on the internet alone: one the server's
	// administrators gave (auth_provider_reach.go).
	OnNetwork bool
}

type authProviderDiscovery struct {
	Issuer                        string   `json:"issuer"`
	AuthorizationEndpoint         string   `json:"authorization_endpoint"`
	TokenEndpoint                 string   `json:"token_endpoint"`
	JWKSURI                       string   `json:"jwks_uri"`
	UserinfoEndpoint              string   `json:"userinfo_endpoint"`
	ResponseTypesSupported        []string `json:"response_types_supported"`
	IDTokenSigningAlgorithms      []string `json:"id_token_signing_alg_values_supported"`
	TokenEndpointAuthMethods      []string `json:"token_endpoint_auth_methods_supported"`
	CodeChallengeMethodsSupported []string `json:"code_challenge_methods_supported"`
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
	buttons, err := oidcLoginButtons(event.App)
	if err != nil {
		return apiErrorFrom(event, http.StatusServiceUnavailable, errorCodeAuthProviderUnavailable, "Couldn't load the login provider settings.", err)
	}
	providers = append(providers, buttons...)
	return event.JSON(http.StatusOK, authProviderListResponse{Providers: providers})
}

// loadAuthProviderConfig is the sign-in provider a sign-in address names:
// the server's Google login or an SSO connection's OIDC login, on and with
// all it needs. An administrator's trial takes a connection's login that
// isn't on yet (sso_oidc_trial.go).
func loadAuthProviderConfig(app core.App, provider string, trial bool) (authProviderConfig, error) {
	if provider == authProviderGoogle {
		settings, err := loadAdministratorSettings(app)
		if err != nil {
			return authProviderConfig{}, err
		}
		if !settings.GoogleEnabled || settings.GoogleClientID == "" || settings.GoogleSecretCipher == "" {
			return authProviderConfig{}, errAuthProviderNotFound
		}
		config := authProviderConfig{
			ID: provider, Name: "Google", Issuer: googleOIDCIssuer, ClientID: settings.GoogleClientID,
			Scopes: []string{"openid", "email", "profile"}, SettingsRevision: settings.Revision, OnNetwork: true,
		}
		if testIssuer := strings.TrimSpace(os.Getenv("LEAFEN_TEST_GOOGLE_OIDC_ISSUER")); testIssuer != "" {
			if !isLoopbackIssuer(testIssuer) {
				return authProviderConfig{}, errAuthProviderUnavailable
			}
			config.Issuer = testIssuer
		}
		config.ClientSecret, err = decryptAdministratorSetting(app, settings.GoogleSecretCipher)
		return usableAuthProviderConfig(config, err)
	}
	stored, err := oidcProviderByID(app, provider)
	if err != nil {
		return authProviderConfig{}, err
	}
	if !stored.signsIn() && !(trial && stored.ClientID != "" && stored.SecretCipher != "") {
		return authProviderConfig{}, errAuthProviderNotFound
	}
	return usableAuthProviderConfig(stored.config(app))
}

func usableAuthProviderConfig(config authProviderConfig, err error) (authProviderConfig, error) {
	if err != nil || config.ClientSecret == "" || !validOIDCIssuer(config.Issuer) || !config.OnNetwork && oidcAddressInside(config.Issuer) {
		return authProviderConfig{}, failedBecause(errAuthProviderUnavailable, err)
	}
	return config, nil
}

// discoverAuthProvider reads the provider's settings for a sign-in, published
// under exactly the issuer it is saved with.
func discoverAuthProvider(ctx context.Context, config authProviderConfig) (authProviderDiscovery, error) {
	metadata, err := readAuthProviderDiscovery(ctx, config.Issuer, config.OnNetwork)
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
	// oidcIssuerAgainWait those of the one saved already, which a save of the
	// login's other settings doesn't wait on longer.
	oidcIssuerWait      = 10 * time.Second
	oidcIssuerAgainWait = 3 * time.Second
)

// oidcIssuerToSave is the issuer a save of a connection's OIDC login keeps.
// A new one, on or off, or one turned on, is the provider's own spelling of
// it (publishedOIDCIssuer), or the save is refused: an issuer that answers
// with nothing usable can neither be tried nor turned on, and an
// administrator who saved one would learn it only then (2026-12-22: an
// unreachable issuer was saved without a word while the login was off).
// The one saved already is asked again, as a provider that starts or stops
// ending its issuer in "/" lets no one log in until the saved one follows;
// with no answer, or any other difference, it stays as it was and the rest
// is saved. Turning a login off asks nothing, as its provider may be what
// broke. The provider is asked where the save will reach it (onNetwork,
// oidcServerNetworkToSave).
func oidcIssuerToSave(ctx context.Context, current storedOIDCProvider, issuerTyped string, enabled, onNetwork bool) (string, error) {
	if !enabled && current.Enabled == 1 {
		return issuerTyped, nil
	}
	again := current.Issuer != "" && current.Issuer == issuerTyped && (current.Enabled == 1 || !enabled)
	wait := oidcIssuerWait
	if again {
		wait = oidcIssuerAgainWait
	}
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	issuer, err := publishedOIDCIssuer(ctx, issuerTyped, onNetwork)
	if err != nil && again {
		return issuerTyped, nil
	}
	return issuer, err
}

// publishedOIDCIssuer is the issuer to save for the address an administrator
// typed: the one the provider publishes there. Some providers' issuers end in
// "/" and others' don't, and both are read from the same discovery address, so
// a typed one that differs by that one "/" alone is saved as the provider
// writes it, and every sign-in is then held to it exactly. Any other
// difference is another issuer, and is refused.
func publishedOIDCIssuer(ctx context.Context, typed string, onNetwork bool) (string, error) {
	metadata, err := readAuthProviderDiscovery(ctx, typed, onNetwork)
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
// that a sign-in can use them: the places the server goes to among them
// are ones it may reach the provider at (onNetwork). Its callers check the
// issuer they name.
func readAuthProviderDiscovery(ctx context.Context, issuer string, onNetwork bool) (authProviderDiscovery, error) {
	discoveryURL := strings.TrimRight(issuer, "/") + "/.well-known/openid-configuration"
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, discoveryURL, nil)
	if err != nil {
		return authProviderDiscovery{}, err
	}
	request.Header.Set("Accept", "application/json")
	response, err := authProviderClient(onNetwork).Do(request)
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
		!oidcProviderReaches(metadata.TokenEndpoint, onNetwork) || !oidcProviderReaches(metadata.JWKSURI, onNetwork) ||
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
