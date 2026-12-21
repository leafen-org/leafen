package app

// What the organization module uses of an SSO connection's OIDC login
// (sso_oidc_providers.go): the module keeps its settings and what it requires
// of people, beside SAML's, and the core signs people in through it.

type (
	StoredOIDCProvider     = storedOIDCProvider
	OIDCConfigurationInput = oidcConfigurationInput
	OIDCProviderResponse   = oidcProviderResponse
	SSOFindResponse        = ssoFindResponse
)

const (
	CipherOIDCProvider                    = cipherOIDCProvider
	OIDCPeopleAnyone                      = oidcPeopleAnyone
	OIDCPeopleDomains                     = oidcPeopleDomains
	SSOMethodSAML                         = ssoMethodSAML
	SSOMethodOIDC                         = ssoMethodOIDC
	SSOSignInMethodOIDC                   = samlAuthenticationMethodOAuth
	MaxOIDCScopes                         = maxAdministratorOIDCScopes
	MaxOIDCScopeLength                    = maxAdministratorOIDCScopeLength
	MaxOIDCSettingsTextLength             = maxAdministratorSettingsTextLength
	MaxOIDCSecretLength                   = maxAdministratorSecretLength
	ErrorCodeOIDCConfigurationInvalid     = errorCodeOIDCConfigurationInvalid
	ErrorCodeOIDCAnyoneAdministratorsOnly = errorCodeOIDCAnyoneAdministratorsOnly
	ErrorCodeOIDCIssuerAdministratorsOnly = errorCodeOIDCIssuerAdministratorsOnly
	ErrorCodeOIDCNotSetUp                 = errorCodeOIDCNotSetUp
	ErrorCodeOIDCTrialNotFound            = errorCodeOIDCTrialNotFound
	ErrorCodeOIDCIssuerInvalid            = errorCodeAdministratorOIDCIssuerInvalid
	ErrorCodeOIDCClientIDRequired         = errorCodeAdministratorOIDCClientIDRequired
	ErrorCodeOIDCSecretRequired           = errorCodeAdministratorOIDCSecretRequired
	ErrorCodeOIDCScopesInvalid            = errorCodeAdministratorOIDCScopesInvalid
	ErrorCodeAuthProviderUnavailable      = errorCodeAuthProviderUnavailable
	ErrorCodeAuthProviderResponseInvalid  = errorCodeAuthProviderResponseInvalid
)

var (
	ErrAuthProviderNotFound        = errAuthProviderNotFound
	ErrAuthProviderUnavailable     = errAuthProviderUnavailable
	ErrAuthProviderResponseInvalid = errAuthProviderResponseInvalid
	OIDCProviderOfConnection       = oidcProviderOfConnection
	OIDCProviderIDFor              = oidcProviderIDFor
	OIDCIssuerToSave               = oidcIssuerToSave
	OIDCServerNetworkToSave        = oidcServerNetworkToSave
	OIDCAddressInside              = oidcAddressInside
	ValidOIDCIssuer                = validOIDCIssuer
	AuthProviderRedirectURI        = authProviderRedirectURI
	AuthProviderReturnOrigin       = authProviderReturnOrigin
	SSOConnectionHoldsAnyDomain    = ssoConnectionHoldsAnyDomain
	BodyRefusalReason              = bodyRefusalReason
)

// SignsIn says whether the login is on with all it needs.
func (provider storedOIDCProvider) SignsIn() bool { return provider.signsIn() }
