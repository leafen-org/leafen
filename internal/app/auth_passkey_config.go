package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

var (
	errPasskeyUnavailable = errors.New(errorCodePasskeyUnavailable)
	errPasskeyInvalid     = errors.New(errorCodePasskeyInvalid)
	errPasskeyConflict    = errors.New(errorCodePasskeyConflict)
	errPasskeyLimit       = errors.New(errorCodePasskeyLimit)
)

// A revoked/shortened native session still consumes its WebAuthn challenge.
// Cleanup must retain that receipt through the ticket lifetime; other sessions
// retain their ordinary expiry. The expression index and cleanup share this.
var passkeySessionCleanupTimeSQL = fmt.Sprintf(
	"CASE WHEN [[request_id]] GLOB '"+passkeyLoginRequests+"*' "+
		"THEN max([[expires_at]], [[created_at]] + %d) ELSE [[expires_at]] END",
	passkeyCeremonyTTLSeconds*1000,
)

// Why passkeys are unavailable, as the capability says it: the server has
// no address of its own, only a quick tunnel's that changes when it restarts
// (a passkey is kept for one address and wouldn't sign in at the next), a
// number (an IP address can't hold a passkey), or one neither https nor
// localhost.
const (
	passkeyReasonNoAddress        = "no-address"
	passkeyReasonTemporaryAddress = "temporary-address"
	passkeyReasonIPAddress        = "ip-address"
	passkeyReasonNotHTTPS         = "not-https"
)

// The request Host is never a passkey authority. An operator declares the
// public origin; the signed client data must name precisely that origin.
func configuredPasskeyRP() (*webauthn.WebAuthn, passkeyCapability, error) {
	capability := passkeyCapability{}
	raw := strings.TrimSpace(os.Getenv("LEAFEN_PUBLIC_URL"))
	// The address an administrator chose in the settings declares it as well,
	// so a server with an address of its own offers passkeys; a quick tunnel's
	// lasts only until it restarts.
	chosen := serverTunnelChosen.Load()
	if raw == "" && chosen != nil && chosen.Mode != serverTunnelQuick {
		raw = chosenServerOrigin()
	}
	if raw == "" {
		capability.Reason = passkeyReasonNoAddress
		// Only while a quick tunnel has its address is that the reason: one
		// chosen that never opened leaves the server with no address
		// (2026-12-02: a server at 127.0.0.1 whose quick tunnel couldn't
		// start said its address changed at each restart).
		if chosen != nil && chosen.Mode == serverTunnelQuick && runningTunnelOrigin() != "" {
			capability.Reason = passkeyReasonTemporaryAddress
		}
		return nil, capability, errPasskeyUnavailable
	}
	origin, err := url.Parse(raw)
	if err != nil || origin.Host == "" || origin.User != nil || origin.Opaque != "" ||
		(origin.Path != "" && origin.Path != "/") || origin.RawQuery != "" || origin.Fragment != "" ||
		strings.ContainsAny(raw, "\\\x00\r\n\t ") {
		return nil, passkeyCapability{Reason: passkeyReasonNoAddress}, errPasskeyUnavailable
	}
	host := strings.ToLower(origin.Hostname())
	if net.ParseIP(host) != nil {
		return nil, passkeyCapability{Reason: passkeyReasonIPAddress}, errPasskeyUnavailable
	}
	if origin.Scheme != "https" && !(origin.Scheme == "http" && host == "localhost") {
		return nil, passkeyCapability{Reason: passkeyReasonNotHTTPS}, errPasskeyUnavailable
	}
	origin.Host = strings.ToLower(origin.Host)
	origin.Path = ""
	origin.RawPath = ""
	capability = passkeyCapability{Available: true, Origin: origin.String(), RPID: host}
	timeout := webauthn.TimeoutConfig{Enforce: true, Timeout: passkeyCeremonyTTLSeconds * time.Second}
	rp, err := webauthn.New(&webauthn.Config{
		RPID: host, RPDisplayName: "Leafen", RPOrigins: []string{capability.Origin},
		AttestationPreference: protocol.PreferNoAttestation,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey: protocol.ResidentKeyRequirementRequired, UserVerification: protocol.VerificationRequired,
		},
		Timeouts: webauthn.TimeoutsConfig{Login: timeout, Registration: timeout},
	})
	if err != nil {
		return nil, passkeyCapability{}, errPasskeyUnavailable
	}
	return rp, capability, nil
}

type passkeyUser struct {
	record      *core.Record
	credentials []webauthn.Credential
}

func (u passkeyUser) WebAuthnID() []byte { return []byte(u.record.Id) }

// The name a passkey is kept under in the person's password manager: the
// email, or the account's name where it has none.
func (u passkeyUser) WebAuthnName() string {
	if email := u.record.Email(); email != "" {
		return email
	}
	return accountLabel(u.record)
}
func (u passkeyUser) WebAuthnDisplayName() string                { return accountLabel(u.record) }
func (u passkeyUser) WebAuthnCredentials() []webauthn.Credential { return u.credentials }

func passkeyOptions(value any) (map[string]any, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	options := map[string]any{}
	err = json.Unmarshal(raw, &options)
	return options, err
}
