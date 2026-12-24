package account

import "time"

// SignInPosture is what the server's administrator reads of how the server
// lets people in, for a service's advice on keeping its workspace safe
// (Checks.SignInPosture). It says whether, never which: no connection's name,
// domain or secret, nor who gets in without one.
type SignInPosture struct {
	// SSO says whether a company's login — SAML or OIDC — is on.
	SSO bool
	// SSOAvoidable says whether any of the people named may sign in without
	// it, those it is never asked of — the server's administrators and its
	// connections' — left out.
	SSOAvoidable bool
	// SCIM says whether a directory may send people over SCIM now: its
	// directory on, with a token that still works.
	SCIM bool
	// SCIMLast is when a directory last called by such a token, zero for
	// never.
	SCIMLast time.Time
}
