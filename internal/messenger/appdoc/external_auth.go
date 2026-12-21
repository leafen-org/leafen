package appdoc

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// ExternalAuth are the services outside an app signs people in to
// (external_auth_providers), each by the key the app names it by.
type ExternalAuth struct {
	OAuth2 map[string]AuthProvider `json:"oauth2,omitempty"`
}

// AuthProvider is one of them, an OAuth 2.0 service as the app describes it.
type AuthProvider struct {
	Type    string      `json:"provider_type"`
	Options AuthOptions `json:"options"`
}

// AuthOptions are where a service asks and gives its tokens, and for what.
type AuthOptions struct {
	Name      string   `json:"provider_name,omitempty"`
	ClientID  string   `json:"client_id"`
	Authorize string   `json:"authorization_url,omitempty"`
	Token     string   `json:"token_url,omitempty"`
	Scope     []string `json:"scope"`
	// Extras go with the address someone is sent to.
	Extras map[string]string `json:"authorization_url_extras,omitempty"`
	PKCE   bool              `json:"use_pkce,omitempty"`
	// TokenConfig says the app proves itself by HTTP Basic, not in the body.
	TokenConfig *struct {
		Basic bool `json:"use_basic_auth_scheme,omitempty"`
	} `json:"token_url_config,omitempty"`
	Identity *AuthIdentity `json:"identity_config,omitempty"`
}

// AuthIdentity is where a token's account is read: the field (Account, as a
// path of names, with or without its $.) of what URL answers.
type AuthIdentity struct {
	URL     string            `json:"url"`
	Account string            `json:"account_identifier"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    map[string]string `json:"body,omitempty"`
	Method  string            `json:"http_method_type,omitempty"`
}

// CustomProvider is the kind of a service an app describes itself.
const CustomProvider = "CUSTOM"

// Credential is the type of what a function is given a token's ID as.
const Credential = "credential/oauth2"

// mostProviders is the most an app has.
const mostProviders = 20

var providerKey = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)

func (manifest Manifest) checkExternalAuth(wrong func(pointer, format string, args ...any)) {
	if len(manifest.External.OAuth2) > mostProviders {
		wrong("/external_auth_providers/oauth2", "At most %d", mostProviders)
	}
	for key, provider := range manifest.External.OAuth2 {
		place := "/external_auth_providers/oauth2/" + key
		if !providerKey.MatchString(key) {
			wrong(place, "Must be named by letters, numbers, - and _, at most 100")
		}
		if provider.Type != CustomProvider {
			wrong(place+"/provider_type", "Must be `CUSTOM`")
			continue
		}
		options := provider.Options
		if options.ClientID == "" || len(options.ClientID) > 1024 {
			wrong(place+"/options/client_id", "Must be 1 to 1024 characters")
		}
		if length := utf8.RuneCountInString(options.Name); length < 2 || length > 255 {
			wrong(place+"/options/provider_name", "Must be 2 to 255 characters")
		}
		secure := func(name, address string) {
			if !strings.HasPrefix(address, "https://") || len(address) > 255 {
				wrong(place+"/options/"+name, "Must begin with https:// and be at most 255 characters")
			}
		}
		secure("authorization_url", options.Authorize)
		secure("token_url", options.Token)
		if options.Identity == nil {
			wrong(place+"/options/identity_config", "Missing required field `identity_config`")
			continue
		}
		secure("identity_config/url", options.Identity.URL)
		if options.Identity.Account == "" || len(options.Identity.Account) > 255 {
			wrong(place+"/options/identity_config/account_identifier", "Must be 1 to 255 characters")
		}
		if method := options.Identity.Method; method != "" && method != "GET" && method != "POST" {
			wrong(place+"/options/identity_config/http_method_type", "Must be GET or POST")
		}
	}
	for callback, function := range manifest.Functions {
		for _, one := range function.Inputs {
			if _, ok := manifest.External.OAuth2[one.Provider]; one.Kind() == Credential && !ok {
				wrong("/functions/"+callback+"/input_parameters/"+one.Name+"/oauth2_provider_key", "Unknown provider `%s`", one.Provider)
			}
		}
	}
}

// AccountIn is whose token it is, from what its service answered of them.
func (identity AuthIdentity) AccountIn(answer any) string {
	return Written(Within(answer, strings.Split(strings.TrimPrefix(identity.Account, "$."), ".")))
}
